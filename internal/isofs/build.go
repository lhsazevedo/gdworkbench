package isofs

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lhsazevedo/gdworkbench/internal/gdrom"
)

const (
	FramesPerSecond  = 75
	SecondsPerMinute = 60
	FramesPerMinute  = FramesPerSecond * SecondsPerMinute
)

// buildTree is the fully-laid-out source tree, ready for the write step.
// dirBlocks and fileBlocks tell the write step how large each section is
// so it can place them anywhere on disc without re-traversing the tree.
type buildTree struct {
	root       *buildNode
	dirBlocks  int32 // total 2048-byte blocks occupied by all directory extents
	fileBlocks int32 // total 2048-byte blocks occupied by all file extents
}

// buildNode represents a file or directory in the source tree.
type buildNode struct {
	name     string
	path     string // relative path from root
	isDir    bool
	lba      int32 // section-relative LBA: dirs count from start of dir section, files from start of file section
	size     int32 // file: raw byte size. dir: calculated directory extent size (without final block rounding)
	children []*buildNode
}

// roundToBlock rounds n up to the nearest 2048-byte block boundary.
func roundToBlock(n int32) int32 {
	const blockSize = int32(2048)
	return (n + blockSize - 1) / blockSize * blockSize
}

// padRight returns s padded with spaces on the right to exactly n characters.
// If s is longer than n it is truncated.
func padRight(s string, n int) string {
	if len(s) >= n {
		return s[:n]
	}
	return s + strings.Repeat(" ", n-len(s))
}

// toBCD encodes n using two BCD digits (tens in high nibble, units in low nibble).
// For n >= 100 (GD-ROM minutes can exceed 99), the tens nibble continues in hex
// — 0xA0 for 100, 0xB0 for 110, etc. — which is the standard Sega MSF extension.
func toBCD(n int) byte {
	return byte((n/10)<<4 | (n % 10))
}

func writeAtFad(file *os.File, fad int32, data []byte) (int, error) {
	blockSize := 2048

	// This is different from readAtFad because it supports
	// writing data that is not a multiple of the block size
	blocksNeeded := (len(data) + blockSize - 1) / blockSize
	for i := 0; i < blocksNeeded; i++ {
		curFad := fad + int32(i)

		sector := make([]byte, 2352)
		// Write sector header
		mode1SyncBytes := []byte{0x00, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x00}
		copy(sector[0:12], mode1SyncBytes)
		// MSF timestamp — BCD encoded, with Sega's hex extension for minutes ≥ 100.
		sector[12] = toBCD(int(curFad / FramesPerMinute))
		sector[13] = toBCD(int(curFad % FramesPerMinute / FramesPerSecond))
		sector[14] = toBCD(int(curFad % FramesPerSecond))
		// mode
		sector[15] = 1

		// Write data (the last block may be smaller than blockSize)
		start := i * blockSize
		end := start + blockSize
		if end > len(data) {
			end = len(data)
		}
		copy(sector[16:], data[start:end])

		_, err := file.WriteAt(sector, int64((curFad-gdrom.HighDensityDataStartFAD)*2352))
		if err != nil {
			return 0, fmt.Errorf("failed to write sector %d at FAD %d: %w", i, curFad, err)
		}
	}
	return blocksNeeded, nil
}

func writeAtLba(file *os.File, lba int32, data []byte) (int, error) {
	blocksNeeded, err := writeAtFad(file, lba+gdrom.LeadInSectors, data)
	if err != nil {
		return 0, fmt.Errorf("failed to write at LBA %d: %w", lba, err)
	}
	return blocksNeeded, nil
}

func Build(sourceDir string, outputFilePath string, manifest *Manifest) error {
	const blockSize = int32(2048)

	// Create the output file
	outputFile, err := os.Create(outputFilePath)
	if err != nil {
		return fmt.Errorf("failed to create output file: %w", err)
	}
	defer outputFile.Close()

	// Write System Area (IP.BIN) at the start of the data track (LBA 45000).
	systemAreaFile := filepath.Join(sourceDir, "IP.BIN")
	systemArea, err := os.ReadFile(systemAreaFile)
	if err != nil {
		return fmt.Errorf("failed to read system area: %w", err)
	}
	_, err = writeAtLba(outputFile, gdrom.HighDensityDataTrackStartLBA, systemArea)
	if err != nil {
		return fmt.Errorf("failed to write system area: %w", err)
	}

	// Build the source file tree
	tree, err := buildFiletree(filepath.Join(sourceDir, "root"))
	if err != nil {
		return fmt.Errorf("failed to build filetree: %w", err)
	}

	fmt.Printf("Dir section:  %d blocks\n", tree.dirBlocks)
	fmt.Printf("File section: %d blocks\n", tree.fileBlocks)
	fmt.Println("Filetree:")
	printBuildTree(tree.root, 0)

	// Build in-memory path table
	pathTable := buildPathTable(tree.root)
	fmt.Println("Path table:")
	for i, entry := range pathTable {
		fmt.Printf("  [%d] name=%q lba=%d parent=%d\n", i+1, entry.name, entry.lba, entry.parentIndex)
	}

	// Compute section layout──────────────────────────────────────────────
	//
	//   LBA 45000-45015     System Area (IP.BIN)
	//   LBA 45016           PVD
	//   LBA 45017           VD Terminator
	//   LBA 45018           Path Table L
	//   LBA 45018+ptBlocks  Path Table M
	//   LBA dirBase         Directory extents
	//   <zero-padded gap>
	//   LBA fileBase        File extents (outer edge of the data area)
	//   LBA 549000          End of data area (exclusive); lead-out follows
	//
	// Standard dumps skip the 150-sector lead-in but include the 150-sector
	// lead-out, so the output file is HighDensityDataSectors + LeadOutSectors
	// = 504150 sectors.
	const dataTrackLBA = int32(gdrom.HighDensityDataTrackStartLBA)
	ptByteLen := int32(pathTableByteSize(pathTable))
	ptBlocks := (ptByteLen + blockSize - 1) / blockSize
	ptLLBA := dataTrackLBA + 18
	ptMLBA := dataTrackLBA + 18 + ptBlocks
	dirBase := dataTrackLBA + 18 + 2*ptBlocks
	// Files sit at the outer edge of the data area.
	// dataEndLBA is the LBA one past the last data sector (= HighDensityDataEndFAD - LeadInSectors).
	dataEndLBA := int32(gdrom.HighDensityDataEndFAD - gdrom.LeadInSectors)
	fileBase := dataEndLBA - tree.fileBlocks
	// The ISO volume space covers the data area plus lead-out, matching real GD-ROMs.
	volumeSize := int32(gdrom.HighDensityDataSectors + gdrom.LeadOutSectors)

	fmt.Printf("ptByteLen=%d ptBlocks=%d dirBase=%d fileBase=%d volumeSize=%d\n",
		ptByteLen, ptBlocks, dirBase, fileBase, volumeSize)

	now := time.Now()

	// ── Resolve PVD fields and recording date ────────────────────────────────
	// When a manifest is available its PVD section overrides the defaults.
	// recordingDate is written into every directory entry creation timestamp;
	// on real GD-ROMs all entries share the same mastering date.
	systemIdentifier := "SEGA SEGAKATANA"
	volumeIdentifier := ""
	volumeSetIdentifier := ""
	publisherIdentifier := ""
	preparerIdentifier := ""
	applicationIdentifier := ""
	copyrightFile := ""
	abstractFile := ""
	bibliographicFile := ""
	recordingDate := now
	modificationDate := now
	// Default to zero (unset): the serializer writes the on-disc zero pattern.
	var expirationDate time.Time
	var effectiveDate time.Time

	if manifest != nil {
		p := manifest.PVD
		if p.SystemIdentifier != "" {
			systemIdentifier = p.SystemIdentifier
		}
		volumeIdentifier = p.VolumeIdentifier
		volumeSetIdentifier = p.VolumeSetIdentifier
		publisherIdentifier = p.PublisherIdentifier
		preparerIdentifier = p.PreparerIdentifier
		applicationIdentifier = p.ApplicationIdentifier
		copyrightFile = p.CopyrightFile
		abstractFile = p.AbstractFile
		bibliographicFile = p.BibliographicFile
		if t, err := ParsePVDTime(p.Creation); err == nil && !t.IsZero() {
			recordingDate = t
		}
		if t, err := ParsePVDTime(p.Modification); err == nil && !t.IsZero() {
			modificationDate = t
		}
		// Accept zero times: empty string → zero time.Time → zero date on disc.
		if t, err := ParsePVDTime(p.Expiration); err == nil {
			expirationDate = t
		}
		if t, err := ParsePVDTime(p.Effective); err == nil {
			effectiveDate = t
		}
	}

	// Write PVD at LBA 45016
	rootAbsLBA := uint32(dirBase + tree.root.lba) // root.lba == 0
	pvd := &primaryVolumeDescriptor{
		SystemIdentifier:   padRight(systemIdentifier, 32),
		VolumeIdentifier:   padRight(volumeIdentifier, 32),
		VolumeSize:         uint32(volumeSize),
		SetSize:            1,
		SequenceNumber:     1,
		Blocksize:          uint16(blockSize),
		PathTableSize:      uint32(ptByteLen),
		PathTableLLocation: uint32(ptLLBA),
		PathTableMLocation: uint32(ptMLBA),
		RootDirectoryEntry: &directoryEntry{
			Location:       rootAbsLBA,
			Size:           uint32(roundToBlock(tree.root.size)),
			IsSubdirectory: true,
			IsSelf:         true,
			VolumeSequence: 1,
			Creation:       recordingDate,
		},
		VolumeSetIdentifier:   padRight(volumeSetIdentifier, 128),
		PublisherIdentifier:   padRight(publisherIdentifier, 128),
		PreparerIdentifier:    padRight(preparerIdentifier, 128),
		ApplicationIdentifier: padRight(applicationIdentifier, 128),
		CopyrightFile:         padRight(copyrightFile, 37),
		AbstractFile:          padRight(abstractFile, 37),
		BibliographicFile:     padRight(bibliographicFile, 37),
		Creation:              recordingDate,
		Modification:          modificationDate,
		Expiration:            expirationDate,
		Effective:             effectiveDate,
	}
	pvdBytes := pvd.toBytes()
	if _, err = writeAtLba(outputFile, dataTrackLBA+16, pvdBytes); err != nil {
		return fmt.Errorf("failed to write PVD: %w", err)
	}

	// Write VD Terminator at LBA 45017
	termBytes := (&terminatorVolumeDescriptor{}).toBytes()
	if _, err = writeAtLba(outputFile, dataTrackLBA+17, termBytes); err != nil {
		return fmt.Errorf("failed to write VD terminator: %w", err)
	}

	// Write Path Table L at LBA 45018
	ptLBytes := pathTableToBytes(pathTable, dirBase, binary.LittleEndian)
	if _, err = writeAtLba(outputFile, ptLLBA, ptLBytes); err != nil {
		return fmt.Errorf("failed to write path table L: %w", err)
	}

	// Write Path Table M at LBA 45018+ptBlocks
	ptMBytes := pathTableToBytes(pathTable, dirBase, binary.BigEndian)
	if _, err = writeAtLba(outputFile, ptMLBA, ptMBytes); err != nil {
		return fmt.Errorf("failed to write path table M: %w", err)
	}

	// Write directory extents (BFS)
	type dirWriteItem struct {
		node         *buildNode
		parentAbsLBA uint32
		parentSize   uint32
	}
	rootAbsLBAu := uint32(dirBase + tree.root.lba)
	dirQueue := []dirWriteItem{{
		node:         tree.root,
		parentAbsLBA: rootAbsLBAu,
		parentSize:   uint32(roundToBlock(tree.root.size)),
	}}
	for len(dirQueue) > 0 {
		item := dirQueue[0]
		dirQueue = dirQueue[1:]

		nodeAbsLBA := uint32(dirBase + item.node.lba)
		extentBytes, err := buildDirExtent(item.node, item.parentAbsLBA, item.parentSize, recordingDate, dirBase, fileBase)
		if err != nil {
			return fmt.Errorf("failed to build dir extent for %s: %w", item.node.path, err)
		}
		if _, err = writeAtLba(outputFile, dirBase+item.node.lba, extentBytes); err != nil {
			return fmt.Errorf("failed to write dir extent for %s: %w", item.node.path, err)
		}

		for _, child := range item.node.children {
			if child.isDir {
				dirQueue = append(dirQueue, dirWriteItem{
					node:         child,
					parentAbsLBA: nodeAbsLBA,
					parentSize:   uint32(roundToBlock(item.node.size)),
				})
			}
		}
	}

	// Write file extents (DFS)
	rootDir := filepath.Join(sourceDir, "root")
	var writeFiles func(node *buildNode) error
	writeFiles = func(node *buildNode) error {
		for _, child := range node.children {
			if !child.isDir {
				filePath := filepath.Join(rootDir, child.path)
				fileData, err := os.ReadFile(filePath)
				if err != nil {
					return fmt.Errorf("failed to read file %s: %w", child.path, err)
				}
				if _, err = writeAtLba(outputFile, fileBase+child.lba, fileData); err != nil {
					return fmt.Errorf("failed to write file %s: %w", child.path, err)
				}
			}
		}
		for _, child := range node.children {
			if child.isDir {
				if err := writeFiles(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err = writeFiles(tree.root); err != nil {
		return fmt.Errorf("failed to write file extents: %w", err)
	}

	// Extend the output file
	dumpSectors := int64(gdrom.HighDensityDataSectors + gdrom.LeadOutSectors)
	if err = outputFile.Truncate(dumpSectors * 2352); err != nil {
		return fmt.Errorf("failed to set track file size: %w", err)
	}

	return nil
}

func printBuildTree(node *buildNode, depth int) {
	indent := strings.Repeat("  ", depth)
	kind := "file"
	if node.isDir {
		kind = "dir"
	}
	fmt.Printf("%s%s [%s, lba=%d, size=%d]\n", indent, node.name, kind, node.lba, node.size)
	for _, child := range node.children {
		printBuildTree(child, depth+1)
	}
}

func newDirNode(name, path string) *buildNode {
	offset := advanceDirOffset(0, ".")
	offset = advanceDirOffset(offset, "..")
	return &buildNode{name: name, path: path, isDir: true, size: int32(offset)}
}

func buildFiletree(sourceDir string) (*buildTree, error) {
	root := newDirNode(".", ".")
	nodes := map[string]*buildNode{".": root}

	err := filepath.WalkDir(sourceDir, func(path string, info os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		relPath := strings.TrimPrefix(path, sourceDir)
		relPath = strings.TrimPrefix(relPath, "/")
		if relPath == "" {
			// root already initialised
			return nil
		}

		name := filepath.Base(relPath)
		parentPath := filepath.Dir(relPath)

		var node *buildNode
		if info.IsDir() {
			node = newDirNode(name, relPath)
		} else {
			fi, err := info.Info()
			if err != nil {
				return err
			}
			node = &buildNode{name: name, path: relPath, size: int32(fi.Size())}
		}

		// Accumulate this entry's record size into the parent directory.
		// File identifiers include the ISO 9660 version suffix ";1".
		isoName := name
		if !info.IsDir() {
			isoName = name + ";1"
		}
		parent := nodes[parentPath]
		parent.size = int32(advanceDirOffset(int(parent.size), isoName))

		nodes[relPath] = node
		parent.children = append(parent.children, node)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to walk filetree: %w", err)
	}

	dirBlocks := assignDirLBAs(root)
	fileBlocks := assignFileLBAs(root)

	return &buildTree{root: root, dirBlocks: dirBlocks, fileBlocks: fileBlocks}, nil
}

// assignDirLBAs assigns section-relative LBAs to all directories in BFS order,
// which matches the order path tables enumerate them.
// It returns the total number of blocks occupied by the directory section.
func assignDirLBAs(root *buildNode) int32 {
	const blockSize = int32(2048)
	nextDirLBA := int32(0)
	queue := []*buildNode{root}
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]

		node.lba = nextDirLBA
		nextDirLBA += (int32(node.size) + blockSize - 1) / blockSize

		for _, child := range node.children {
			if child.isDir {
				queue = append(queue, child)
			}
		}
	}
	return nextDirLBA
}

// assignFileLBAs assigns section-relative LBAs to all files in DFS order,
// with files within each directory assigned before descending into subdirectories.
//
// Two special root-level files are placed at the outermost (highest) LBA
// positions on disc, matching real GD-ROM layout:
//   - 0GDTEX.PVR  is placed second-to-last
//   - 1ST_READ.BIN is placed last (outermost edge)
//
// It returns the total number of blocks occupied by the file section.
func assignFileLBAs(root *buildNode) int32 {
	const blockSize = int32(2048)
	nextFileLBA := int32(0)

	// Collect the two special root-level files (if present) so they can be
	// placed at the outermost positions after all other files are assigned.
	var gdtex, firstRead *buildNode

	var walk func(node *buildNode, isRoot bool)
	walk = func(node *buildNode, isRoot bool) {
		for _, child := range node.children {
			if !child.isDir {
				if isRoot && child.name == "0GDTEX.PVR" {
					gdtex = child
					continue
				}
				if isRoot && child.name == "1ST_READ.BIN" {
					firstRead = child
					continue
				}
				child.lba = nextFileLBA
				nextFileLBA += (int32(child.size) + blockSize - 1) / blockSize
			}
		}
		for _, child := range node.children {
			if child.isDir {
				walk(child, false)
			}
		}
	}
	walk(root, true)

	// Place special files at the outermost positions: 0GDTEX.PVR then 1ST_READ.BIN.
	if gdtex != nil {
		gdtex.lba = nextFileLBA
		nextFileLBA += (int32(gdtex.size) + blockSize - 1) / blockSize
	}
	if firstRead != nil {
		firstRead.lba = nextFileLBA
		nextFileLBA += (int32(firstRead.size) + blockSize - 1) / blockSize
	}

	return nextFileLBA
}

// pathTableEntry holds one record of the ISO 9660 path table.
// lba is section-relative; toBytes (not yet implemented) will resolve it to
// an absolute address given the directory section base LBA.
type pathTableEntry struct {
	name        string // directory name; "." for the root
	lba         int32  // section-relative directory LBA
	parentIndex uint16 // 1-based index of the parent entry in the path table
}

// buildPathTable returns the path table for the tree rooted at root.
// Entries are in BFS order as required by the ISO 9660 spec.
// The root entry is its own parent (parentIndex 1).
func buildPathTable(root *buildNode) []pathTableEntry {
	type queueItem struct {
		node        *buildNode
		parentIndex uint16
	}

	var table []pathTableEntry
	queue := []queueItem{{root, 1}}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]

		index := uint16(len(table) + 1)
		table = append(table, pathTableEntry{
			name:        cur.node.name,
			lba:         cur.node.lba,
			parentIndex: cur.parentIndex,
		})

		for _, child := range cur.node.children {
			if child.isDir {
				queue = append(queue, queueItem{child, index})
			}
		}
	}

	return table
}

// pathTableByteSize returns the total byte size of the serialized path table.
// Each record is: 1 (nameLen) + 1 (extAttrLen) + 4 (location) + 2 (parentIndex)
// + nameLen bytes + 1 padding byte when nameLen is odd.
// The root entry name "." is stored as a single 0x00 byte (nameLen = 1).
func pathTableByteSize(table []pathTableEntry) int {
	total := 0
	for _, e := range table {
		nameLen := len(e.name)
		if e.name == "." {
			nameLen = 1 // root stored as 0x00
		}
		total += 8 + nameLen
		if nameLen%2 != 0 {
			total++ // padding byte for odd-length names
		}
	}
	return total
}

// pathTableToBytes serializes the path table, resolving each entry's LBA to
// dirBaseLBA + entry.lba. Use binary.LittleEndian for Type L, binary.BigEndian
// for Type M.
func pathTableToBytes(table []pathTableEntry, dirBaseLBA int32, order binary.ByteOrder) []byte {
	b := make([]byte, pathTableByteSize(table))
	offset := 0
	for _, e := range table {
		var nameBytes []byte
		if e.name == "." {
			nameBytes = []byte{0x00}
		} else {
			nameBytes = []byte(e.name)
		}
		nameLen := len(nameBytes)
		absLBA := uint32(dirBaseLBA + e.lba)

		b[offset] = byte(nameLen)
		b[offset+1] = 0 // extended attribute record length
		order.PutUint32(b[offset+2:offset+6], absLBA)
		order.PutUint16(b[offset+6:offset+8], e.parentIndex)
		copy(b[offset+8:offset+8+nameLen], nameBytes)
		offset += 8 + nameLen
		if nameLen%2 != 0 {
			b[offset] = 0x00 // padding byte
			offset++
		}
	}
	return b
}

// buildDirExtent serializes one directory node to a block-aligned byte slice.
// parentAbsLBA and parentSize describe the parent directory (..) entry.
// recordingDate is written into every directory entry creation timestamp;
// on real GD-ROMs all entries share the same mastering date.
// For the root directory, parentAbsLBA and parentSize should describe the root itself.
func buildDirExtent(node *buildNode, parentAbsLBA, parentSize uint32, recordingDate time.Time, dirBaseLBA, fileBaseLBA int32) ([]byte, error) {
	const blockSize = 2048

	// Allocate a block-aligned buffer
	bufSize := (int(node.size) + blockSize - 1) / blockSize * blockSize
	buf := make([]byte, bufSize)

	nodeAbsLBA := uint32(dirBaseLBA + node.lba)

	// Self (.) entry
	selfEntry := &directoryEntry{
		Location:       nodeAbsLBA,
		Size:           uint32(roundToBlock(node.size)),
		IsSubdirectory: true,
		IsSelf:         true,
		VolumeSequence: 1,
		Creation:       recordingDate,
	}
	offset, err := writeEntryToBuf(buf, 0, selfEntry)
	if err != nil {
		return nil, fmt.Errorf("failed to write self entry: %w", err)
	}

	// Parent (..) entry
	parentEntry := &directoryEntry{
		Location:       parentAbsLBA,
		Size:           parentSize,
		IsSubdirectory: true,
		IsParent:       true,
		VolumeSequence: 1,
		Creation:       recordingDate,
	}
	offset, err = writeEntryToBuf(buf, offset, parentEntry)
	if err != nil {
		return nil, fmt.Errorf("failed to write parent entry: %w", err)
	}

	// Child entries — all share the same recording date.
	for _, child := range node.children {
		var childEntry *directoryEntry
		if child.isDir {
			childEntry = &directoryEntry{
				Location:       uint32(dirBaseLBA + child.lba),
				Size:           uint32(roundToBlock(child.size)),
				IsSubdirectory: true,
				Filename:       child.name,
				VolumeSequence: 1,
				Creation:       recordingDate,
			}
		} else {
			childEntry = &directoryEntry{
				Location:       uint32(fileBaseLBA + child.lba),
				Size:           uint32(child.size),
				Filename:       child.name + ";1",
				VolumeSequence: 1,
				Creation:       recordingDate,
			}
		}
		offset, err = writeEntryToBuf(buf, offset, childEntry)
		if err != nil {
			return nil, fmt.Errorf("failed to write entry for %s: %w", child.name, err)
		}
	}

	return buf, nil
}

// writeEntryToBuf writes a directory entry into buf at the given offset,
// advancing to the next 2048-byte block boundary first if the entry would
// otherwise straddle a block boundary. Returns the new offset after the entry.
func writeEntryToBuf(buf []byte, offset int, de *directoryEntry) (int, error) {
	const blockSize = 2048

	entrySlice, err := de.toBytes(true, nil)
	if err != nil {
		return offset, err
	}
	entryBytes := entrySlice[0]

	// Advance to next block if this entry would cross a block boundary
	if (offset+len(entryBytes))/blockSize > offset/blockSize {
		offset = ((offset / blockSize) + 1) * blockSize
	}

	copy(buf[offset:], entryBytes)
	return offset + len(entryBytes), nil
}

func advanceDirOffset(offset int, name string) int {
	const blockSize = 2048
	size := dirEntryRecordSize(name)
	if (offset+size)/blockSize > offset/blockSize {
		offset = ((offset / blockSize) + 1) * blockSize
	}
	return offset + size
}

func dirEntryRecordSize(name string) int {
	var namelen int
	if name == "." || name == ".." {
		namelen = 1 // stored as a single byte (0x00 or 0x01)
	} else {
		namelen = len(name)
	}
	// ISO 9660: pad filename field to an even total record length
	if namelen%2 == 0 {
		namelen++
	}
	return 33 + namelen
}
