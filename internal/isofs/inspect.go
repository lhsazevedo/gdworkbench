package isofs

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"

	"github.com/lhsazevedo/gdworkbench/internal/cdrom"
	"github.com/lhsazevedo/gdworkbench/internal/gdrom"
)

// TrackReport holds the complete inspection output for a data track.
type TrackReport struct {
	PVD         ObservedPVD               `json:"pvd"`
	PathTableL  []ObservedPathTableRecord `json:"pathTableL"`
	PathTableM  []ObservedPathTableRecord `json:"pathTableM"`
	Directories []ObservedDirectory       `json:"directories"`
}

// ObservedPVD is the parsed Primary Volume Descriptor enriched with positional
// and raw-byte context for debugging.
type ObservedPVD struct {
	SystemIdentifier           string                  `json:"systemIdentifier"`
	VolumeIdentifier           string                  `json:"volumeIdentifier"`
	VolumeSize                 uint32                  `json:"volumeSize"`
	SetSize                    uint16                  `json:"setSize"`
	SequenceNumber             uint16                  `json:"sequenceNumber"`
	Blocksize                  uint16                  `json:"blocksize"`
	PathTableSize              uint32                  `json:"pathTableSize"`
	PathTableLLocation         uint32                  `json:"pathTableLLocation"`
	PathTableLOptionalLocation uint32                  `json:"pathTableLOptionalLocation"`
	PathTableMLocation         uint32                  `json:"pathTableMLocation"`
	PathTableMOptionalLocation uint32                  `json:"pathTableMOptionalLocation"`
	RootDirectoryEntry         ObservedDirectoryRecord `json:"rootDirectoryEntry"`
	VolumeSetIdentifier        string                  `json:"volumeSetIdentifier"`
	PublisherIdentifier        string                  `json:"publisherIdentifier"`
	PreparerIdentifier         string                  `json:"preparerIdentifier"`
	ApplicationIdentifier      string                  `json:"applicationIdentifier"`
	CopyrightFile              string                  `json:"copyrightFile"`
	AbstractFile               string                  `json:"abstractFile"`
	BibliographicFile          string                  `json:"bibliographicFile"`
	Creation                   string                  `json:"creation"`
	CreationRaw                string                  `json:"creationRaw"`
	Modification               string                  `json:"modification"`
	ModificationRaw            string                  `json:"modificationRaw"`
	Expiration                 string                  `json:"expiration"`
	ExpirationRaw              string                  `json:"expirationRaw"`
	Effective                  string                  `json:"effective"`
	EffectiveRaw               string                  `json:"effectiveRaw"`

	// Positional context
	LBA uint32 `json:"lba"`
	FAD int32  `json:"fad"`
}

// ObservedPathTableRecord is a single path table entry enriched with
// positional context (byte offset in the path table and record byte size).
type ObservedPathTableRecord struct {
	ExtAttrLength       uint8  `json:"extAttrLength"`
	Location            uint32 `json:"location"`
	ParentDirNumber     uint16 `json:"parentDirNumber"`
	DirectoryIdentifier string `json:"directoryIdentifier"`

	// Positional context
	Offset     int `json:"offset"`
	RecordSize int `json:"recordSize"`
}

// ObservedDirectory is the inspection view of one directory extent on disc.
type ObservedDirectory struct {
	Path         string                    `json:"path"`
	LocationLBA  uint32                    `json:"locationLBA"`
	LocationFAD  int32                     `json:"locationFAD"`
	DeclaredSize uint32                    `json:"declaredSize"`
	RoundedSize  uint32                    `json:"roundedSize"`
	Records      []ObservedDirectoryRecord `json:"records"`
}

// ObservedDirectoryRecord is a single directory entry record parsed directly
// from raw bytes, with no normalization. Used both for directory extent records
// and for the root directory entry embedded in the PVD.
type ObservedDirectoryRecord struct {
	// Display name: "." for self, ".." for parent, bare name (no ";1") for files.
	Name string `json:"name"`
	// Filename is the ISO 9660 filename as stored on disc (includes ";1" for files).
	// Empty for self and parent entries.
	Filename string `json:"filename,omitempty"`
	// RawNameBytes is the hex-encoded name bytes exactly as stored in the record,
	// including the special 0x00 (self) and 0x01 (parent) single bytes.
	RawNameBytes string `json:"rawNameBytes"`
	// RawBytes is the hex-encoded full record as stored on disc.
	RawBytes string `json:"rawBytes"`

	// Semantic fields decoded from the raw record.
	Location                 uint32 `json:"location"`
	Size                     uint32 `json:"size"`
	IsSubdirectory           bool   `json:"isSubdirectory,omitempty"`
	IsSelf                   bool   `json:"isSelf,omitempty"`
	IsParent                 bool   `json:"isParent,omitempty"`
	IsHidden                 bool   `json:"isHidden,omitempty"`
	IsAssociated             bool   `json:"isAssociated,omitempty"`
	HasExtendedAttrs         bool   `json:"hasExtendedAttrs,omitempty"`
	HasOwnerGroupPermissions bool   `json:"hasOwnerGroupPermissions,omitempty"`
	HasMoreEntries           bool   `json:"hasMoreEntries,omitempty"`
	VolumeSequence           uint16 `json:"volumeSequence"`
	Creation                 string `json:"creation"`
	CreationRaw              string `json:"creationRaw"`

	// Byte-layout context within the directory extent.
	// All three are 0 for the root entry embedded in the PVD.
	RecordOffset  int `json:"recordOffset"`
	RecordLength  int `json:"recordLength"`
	BlockIndex    int `json:"blockIndex"`
	OffsetInBlock int `json:"offsetInBlock"`
}

// observeDirEntryBytes parses one directory entry record directly from its
// raw bytes for inspection purposes, preserving all raw fields.
// b must contain exactly the bytes of the record (b[0] == record length).
// recordOffset is the byte offset of this record within its directory extent
// (pass 0 for the PVD-embedded root directory entry).
func observeDirEntryBytes(b []byte, recordOffset int) (ObservedDirectoryRecord, error) {
	if len(b) < int(directoryEntryMinSize) {
		return ObservedDirectoryRecord{}, fmt.Errorf(
			"record too short: %d bytes (minimum %d)", len(b), directoryEntryMinSize)
	}

	namelen := int(b[32])
	if 33+namelen > len(b) {
		return ObservedDirectoryRecord{}, fmt.Errorf(
			"name length %d extends beyond record length %d", namelen, len(b))
	}
	rawNameBytes := b[33 : 33+namelen]

	var name, filename string
	var isSelf, isParent bool
	switch {
	case namelen == 1 && rawNameBytes[0] == 0x00:
		name, isSelf = ".", true
	case namelen == 1 && rawNameBytes[0] == 0x01:
		name, isParent = "..", true
	default:
		filename = string(rawNameBytes)
		parts := splitVersion(filename)
		name = parts[0]
	}

	flagByte := b[25]
	creation := bytesToTime(b[18:25])

	return ObservedDirectoryRecord{
		Name:                     name,
		Filename:                 filename,
		RawNameBytes:             hex.EncodeToString(rawNameBytes),
		RawBytes:                 hex.EncodeToString(b),
		Location:                 binary.LittleEndian.Uint32(b[2:6]),
		Size:                     binary.LittleEndian.Uint32(b[10:14]),
		IsSubdirectory:           flagByte&0x02 != 0,
		IsSelf:                   isSelf,
		IsParent:                 isParent,
		IsHidden:                 flagByte&0x01 != 0,
		IsAssociated:             flagByte&0x04 != 0,
		HasExtendedAttrs:         flagByte&0x08 != 0,
		HasOwnerGroupPermissions: flagByte&0x10 != 0,
		HasMoreEntries:           flagByte&0x80 != 0,
		VolumeSequence:           binary.LittleEndian.Uint16(b[28:30]),
		Creation:                 creation.Format("2006-01-02T15:04:05Z07:00"),
		CreationRaw:              hex.EncodeToString(b[18:25]),
		RecordOffset:             recordOffset,
		RecordLength:             int(b[0]),
		BlockIndex:               recordOffset / 2048,
		OffsetInBlock:            recordOffset % 2048,
	}, nil
}

// Inspect reads all ISO 9660 structures from the track and returns a TrackReport.
// baseFAD is the FAD of the first sector of the ISO 9660 filesystem (system area sector 0).
func Inspect(reader cdrom.BlockReader, baseFAD int32) (*TrackReport, error) {
	// ── Primary Volume Descriptor ──────────────────────────────────────────
	pvd, pvdRaw, err := readPVD(reader, baseFAD)
	if err != nil {
		return nil, fmt.Errorf("inspect: %w", err)
	}

	pvdLBA := uint32(baseFAD - gdrom.LeadInSectors + 16) // ISO LBA of the PVD sector
	pvdFAD := baseFAD + 16

	// Raw 17-byte timestamp fields at fixed offsets in the PVD sector.
	creationRaw := hex.EncodeToString(pvdRaw[813 : 813+17])
	modRaw := hex.EncodeToString(pvdRaw[830 : 830+17])
	expRaw := hex.EncodeToString(pvdRaw[847 : 847+17])
	effRaw := hex.EncodeToString(pvdRaw[864 : 864+17])

	var creationStr, modStr, expStr, effStr string
	if !pvd.Creation.IsZero() {
		creationStr = pvd.Creation.Format("2006-01-02T15:04:05Z07:00")
	}
	if !pvd.Modification.IsZero() {
		modStr = pvd.Modification.Format("2006-01-02T15:04:05Z07:00")
	}
	if !pvd.Expiration.IsZero() {
		expStr = pvd.Expiration.Format("2006-01-02T15:04:05Z07:00")
	}
	if !pvd.Effective.IsZero() {
		effStr = pvd.Effective.Format("2006-01-02T15:04:05Z07:00")
	}

	// Parse the root directory entry directly from the PVD raw bytes.
	// The root directory record is always at offset 156 in the PVD sector.
	rootRecordLen := int(pvdRaw[156])
	rootDirEntry, err := observeDirEntryBytes(pvdRaw[156:156+rootRecordLen], 0)
	if err != nil {
		return nil, fmt.Errorf("inspect: root directory entry: %w", err)
	}

	obsPVD := ObservedPVD{
		SystemIdentifier:           pvd.SystemIdentifier,
		VolumeIdentifier:           pvd.VolumeIdentifier,
		VolumeSize:                 pvd.VolumeSize,
		SetSize:                    pvd.SetSize,
		SequenceNumber:             pvd.SequenceNumber,
		Blocksize:                  pvd.Blocksize,
		PathTableSize:              pvd.PathTableSize,
		PathTableLLocation:         pvd.PathTableLLocation,
		PathTableLOptionalLocation: pvd.PathTableLOptionalLocation,
		PathTableMLocation:         pvd.PathTableMLocation,
		PathTableMOptionalLocation: pvd.PathTableMOptionalLocation,
		RootDirectoryEntry:         rootDirEntry,
		VolumeSetIdentifier:        pvd.VolumeSetIdentifier,
		PublisherIdentifier:        pvd.PublisherIdentifier,
		PreparerIdentifier:         pvd.PreparerIdentifier,
		ApplicationIdentifier:      pvd.ApplicationIdentifier,
		CopyrightFile:              pvd.CopyrightFile,
		AbstractFile:               pvd.AbstractFile,
		BibliographicFile:          pvd.BibliographicFile,
		Creation:                   creationStr,
		CreationRaw:                creationRaw,
		Modification:               modStr,
		ModificationRaw:            modRaw,
		Expiration:                 expStr,
		ExpirationRaw:              expRaw,
		Effective:                  effStr,
		EffectiveRaw:               effRaw,
		LBA:                        pvdLBA,
		FAD:                        pvdFAD,
	}

	// ── Path Table L ───────────────────────────────────────────────────────
	ptLRecords, ptLRaw, err := readPathTable(reader, pvd.PathTableLLocation, pvd.PathTableSize)
	if err != nil {
		return nil, fmt.Errorf("inspect path table L: %w", err)
	}
	obsPathTableL := annotatePathTable(ptLRecords, ptLRaw)

	// ── Path Table M ───────────────────────────────────────────────────────
	ptMRecords, ptMRaw, err := readPathTable(reader, pvd.PathTableMLocation, pvd.PathTableSize)
	if err != nil {
		return nil, fmt.Errorf("inspect path table M: %w", err)
	}
	obsPathTableM := annotatePathTable(ptMRecords, ptMRaw)

	// ── Directory tree walk ────────────────────────────────────────────────
	rootLBA := int32(pvd.RootDirectoryEntry.Location)
	rootSize := pvd.RootDirectoryEntry.Size

	var dirs []ObservedDirectory
	err = walkDirectories(reader, rootLBA, rootSize, "/", &dirs)
	if err != nil {
		return nil, fmt.Errorf("inspect directory walk: %w", err)
	}

	return &TrackReport{
		PVD:         obsPVD,
		PathTableL:  obsPathTableL,
		PathTableM:  obsPathTableM,
		Directories: dirs,
	}, nil
}

// annotatePathTable walks path table records and attaches byte-offset and
// record-size context to each entry.
func annotatePathTable(records []pathTableRecord, raw []byte) []ObservedPathTableRecord {
	_ = raw // kept for future use (e.g. big-endian location verification)
	obs := make([]ObservedPathTableRecord, 0, len(records))
	offset := 0
	for _, r := range records {
		nameLen := len(r.DirectoryIdentifier)
		// The root identifier is stored as a single 0x00 byte in the raw table.
		if r.DirectoryIdentifier == "" {
			nameLen = 1
		}
		recordSize := 8 + nameLen
		if nameLen%2 != 0 {
			recordSize++ // padding byte for odd-length names
		}
		obs = append(obs, ObservedPathTableRecord{
			ExtAttrLength:       r.ExtAttrLength,
			Location:            r.Location,
			ParentDirNumber:     r.ParentDirNumber,
			DirectoryIdentifier: r.DirectoryIdentifier,
			Offset:              offset,
			RecordSize:          recordSize,
		})
		offset += recordSize
	}
	return obs
}

// walkDirectories recursively visits every directory starting at lba/size,
// parsing records directly from raw bytes via observeDirEntryBytes, and
// appends an ObservedDirectory to dirs for each directory encountered.
func walkDirectories(reader cdrom.BlockReader, lba int32, size uint32, path string, dirs *[]ObservedDirectory) error {
	const blockSize = 2048

	raw, err := readDirectoryRaw(reader, lba, size)
	if err != nil {
		return fmt.Errorf("walkDirectories at LBA %d (%s): %w", lba, path, err)
	}

	roundedSize := uint32((int(size) + blockSize - 1) / blockSize * blockSize)

	var records []ObservedDirectoryRecord

	rawOffset := 0
	for rawOffset < len(raw) {
		entryLen := int(raw[rawOffset])
		if entryLen == 0 {
			// Zero-fill at end of a block — skip to the next block boundary.
			rawOffset = ((rawOffset / blockSize) + 1) * blockSize
			continue
		}
		if rawOffset+entryLen > len(raw) {
			return fmt.Errorf("walkDirectories at LBA %d (%s): record at offset %d extends beyond directory size", lba, path, rawOffset)
		}

		rec, err := observeDirEntryBytes(raw[rawOffset:rawOffset+entryLen], rawOffset)
		if err != nil {
			return fmt.Errorf("walkDirectories at LBA %d (%s) offset %d: %w", lba, path, rawOffset, err)
		}
		records = append(records, rec)
		rawOffset += entryLen
	}

	*dirs = append(*dirs, ObservedDirectory{
		Path:         path,
		LocationLBA:  uint32(lba),
		LocationFAD:  lba + gdrom.LeadInSectors,
		DeclaredSize: size,
		RoundedSize:  roundedSize,
		Records:      records,
	})

	// Recurse into subdirectories (skip self and parent entries).
	for _, rec := range records {
		if !rec.IsSubdirectory || rec.IsSelf || rec.IsParent {
			continue
		}
		childPath := path
		if path == "/" {
			childPath = "/" + rec.Name
		} else {
			childPath = path + "/" + rec.Name
		}
		err = walkDirectories(reader, int32(rec.Location), rec.Size, childPath, dirs)
		if err != nil {
			return err
		}
	}

	return nil
}

// splitVersion splits an ISO 9660 filename at the ";" version separator.
// If no separator is found it returns a 1-element slice containing the original string.
func splitVersion(name string) []string {
	for i := len(name) - 1; i >= 0; i-- {
		if name[i] == ';' {
			return []string{name[:i], name[i+1:]}
		}
	}
	return []string{name}
}
