package isofs

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lhsazevedo/gdworkbench/internal/cdrom"
	"github.com/lhsazevedo/gdworkbench/internal/logger"
)

// pathTableRecord represents a single record in the ISO-9660 path table.
type pathTableRecord struct {
	ExtAttrLength       uint8
	Location            uint32
	ParentDirNumber     uint16
	DirectoryIdentifier string
}

// parsePathTable parses the L (little-endian) path table bytes into a slice of records.
func parsePathTable(b []byte) ([]pathTableRecord, error) {
	var records []pathTableRecord
	i := 0
	for i < len(b) {
		if i+8 > len(b) {
			return nil, fmt.Errorf("path table truncated at offset %d", i)
		}
		lenDI := int(b[i])
		if lenDI == 0 {
			break
		}
		extAttr := b[i+1]
		location := binary.LittleEndian.Uint32(b[i+2 : i+6])
		parentDir := binary.LittleEndian.Uint16(b[i+6 : i+8])
		if i+8+lenDI > len(b) {
			return nil, fmt.Errorf("path table record identifier truncated at offset %d", i)
		}
		identifier := string(b[i+8 : i+8+lenDI])
		records = append(records, pathTableRecord{
			ExtAttrLength:       extAttr,
			Location:            location,
			ParentDirNumber:     parentDir,
			DirectoryIdentifier: identifier,
		})
		// Advance past fixed fields + identifier, plus padding byte if lenDI is odd
		advance := 8 + lenDI
		if lenDI%2 != 0 {
			advance++
		}
		i += advance
	}
	return records, nil
}

const (
	volumeDescriptorSize int64 = 2 * KB  // each volume descriptor is 2KB
	systemAreaSize       int64 = 32 * KB // 32KB system area size
	defaultSectorSize    int64 = 2 * KB
	// MaxBlocks maximum number of blocks allowed in an iso9660 filesystem
	MaxBlocks int64 = 4.294967296e+09 // 2^32
)

// readPVD reads and parses the Primary Volume Descriptor at LBA baseFAD+16.
// Returns the parsed PVD and the raw 2048-byte sector bytes.
func readPVD(reader cdrom.BlockReader, baseFAD int32) (*primaryVolumeDescriptor, []byte, error) {
	blockSize := 2048
	pvdBuf := make([]byte, blockSize)
	_, err := reader.ReadAt(pvdBuf, baseFAD+16)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to read primary volume descriptor: %w", err)
	}
	if pvdBuf[0] != 1 {
		return nil, nil, fmt.Errorf("primary volume descriptor must be type 1")
	}
	pvd, err := parsePrimaryVolumeDescriptor(pvdBuf)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse primary volume descriptor: %w", err)
	}
	return pvd, pvdBuf, nil
}

// readPathTable reads and parses the path table at the given LBA.
// size is the number of bytes declared in the PVD PathTableSize field.
// Returns the parsed records and the raw bytes (rounded up to block boundary).
func readPathTable(reader cdrom.BlockReader, location uint32, size uint32) ([]pathTableRecord, []byte, error) {
	roundedSize := (size + 2047) / 2048 * 2048
	buf := make([]byte, roundedSize)
	_, err := reader.ReadAtLba(buf, int32(location))
	if err != nil {
		return nil, nil, fmt.Errorf("failed to read path table at LBA %d: %w", location, err)
	}
	records, err := parsePathTable(buf[:size])
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse path table: %w", err)
	}
	return records, buf[:size], nil
}

// readDirectoryRaw reads the raw bytes of a directory extent at the given LBA.
// size is the declared size in bytes from the parent directory entry.
// Returns the raw bytes trimmed to the declared size (no block-padding).
func readDirectoryRaw(reader cdrom.BlockReader, lba int32, size uint32) ([]byte, error) {
	roundedSize := (size + 2047) / 2048 * 2048
	buf := make([]byte, roundedSize)
	read, err := reader.ReadAtLba(buf, lba)
	if err != nil {
		return nil, fmt.Errorf("unable to read directory at LBA %d: %w", lba, err)
	}
	if read != len(buf) {
		return nil, fmt.Errorf("directory at LBA %d: read %d bytes instead of expected %d", lba, read, len(buf))
	}
	return buf[:size], nil
}

// readDirectory reads and parses a directory extent at the given LBA.
// size is the declared size in bytes from the parent directory entry.
// Returns the parsed directory entries and the raw extent bytes (trimmed to declaredSize).
func readDirectory(reader cdrom.BlockReader, lba int32, size uint32) ([]*directoryEntry, []byte, error) {
	raw, err := readDirectoryRaw(reader, lba, size)
	if err != nil {
		return nil, nil, err
	}
	entries, err := parseDirEntries(raw)
	if err != nil {
		return nil, nil, fmt.Errorf("error parsing directory entries at LBA %d: %w", lba, err)
	}
	return entries, raw, nil
}

// Extract extracts an ISO9660 filesystem from a reader starting at the given base FAD.
// The system area (IP.BIN) and all filesystem files are extracted to outputDir.
// A manifest.json is written alongside IP.BIN capturing PVD metadata.
// baseFAD should point to the start of the ISO9660 filesystem (system area sector 0).
// Use logger.Set() to configure logging before calling this function.
func Extract(reader cdrom.BlockReader, outputDir string, baseFAD int32) error {
	blockSize := 2048

	// Extract System Area (first 16 blocks of the ISO9660 filesystem)
	systemArea := make([]byte, 16*blockSize)
	_, err := reader.ReadAt(systemArea, baseFAD)
	if err != nil {
		return fmt.Errorf("failed to read system area: %w", err)
	}

	// Write System Area to file
	systemAreaFile := filepath.Join(outputDir, "IP.BIN")
	err = os.WriteFile(systemAreaFile, systemArea, 0644)
	if err != nil {
		return fmt.Errorf("failed to write system area: %w", err)
	}

	pvd, _, err := readPVD(reader, baseFAD)
	if err != nil {
		return err
	}

	if logger.IsVerbose() {
		// Print PVD details
		pvdJson, err := json.MarshalIndent(pvd, "", "  ")
		if err != nil {
			return fmt.Errorf("failed to marshal primary volume descriptor: %w", err)
		}
		logger.Progress("Primary Volume Descriptor:")
		logger.Progress("%s", string(pvdJson))

		// Read and print the path table
		pathTable, _, err := readPathTable(reader, pvd.PathTableLLocation, pvd.PathTableSize)
		if err != nil {
			return fmt.Errorf("failed to read path table: %w", err)
		}
		pathTableJson, err := json.MarshalIndent(pathTable, "", "  ")
		if err != nil {
			return fmt.Errorf("failed to marshal path table: %w", err)
		}
		logger.Progress("Path Table:")
		logger.Progress("%s", string(pathTableJson))
	}

	location := int32(pvd.RootDirectoryEntry.Location)
	rootDirSize := pvd.RootDirectoryEntry.Size

	// Build manifest from PVD metadata.
	manifest := NewManifest()
	manifest.PVD = ManifestPVD{
		SystemIdentifier:      strings.TrimRight(pvd.SystemIdentifier, " "),
		VolumeIdentifier:      strings.TrimRight(pvd.VolumeIdentifier, " "),
		VolumeSetIdentifier:   strings.TrimRight(pvd.VolumeSetIdentifier, " "),
		PublisherIdentifier:   strings.TrimRight(pvd.PublisherIdentifier, " "),
		PreparerIdentifier:    strings.TrimRight(pvd.PreparerIdentifier, " "),
		ApplicationIdentifier: strings.TrimRight(pvd.ApplicationIdentifier, " "),
		CopyrightFile:         strings.TrimRight(pvd.CopyrightFile, " "),
		AbstractFile:          strings.TrimRight(pvd.AbstractFile, " "),
		BibliographicFile:     strings.TrimRight(pvd.BibliographicFile, " "),
		Creation:              FormatPVDTime(pvd.Creation),
		Modification:          FormatPVDTime(pvd.Modification),
		Expiration:            FormatPVDTime(pvd.Expiration),
		Effective:             FormatPVDTime(pvd.Effective),
	}

	// Extract filesystem files to a nested "root" directory
	rootDir := filepath.Join(outputDir, "root")
	err = extractAll(reader, location, rootDirSize, rootDir, "")
	if err != nil {
		return fmt.Errorf("unable to extract all files: %v", err)
	}

	// Write manifest alongside IP.BIN
	manifestFile := filepath.Join(outputDir, "manifest.json")
	if err := WriteManifest(manifestFile, manifest); err != nil {
		return fmt.Errorf("failed to write manifest: %w", err)
	}

	return nil
}

// extractAll extracts all files and subdirectories from a directory.
// lba: the LBA where the directory starts
// dirSize: the size of the directory in bytes (from the directory entry)
// outputDir: the output directory path
// relativePath: the relative path from root for display (e.g., "SUBDIR/NESTED")
func extractAll(reader cdrom.BlockReader, lba int32, dirSize uint32, outputDir string, relativePath string) error {
	// Ensure the output directory exists
	err := os.MkdirAll(outputDir, 0755)
	if err != nil {
		return fmt.Errorf("unable to create output directory: %v", err)
	}

	de, _, err := readDirectory(reader, lba, dirSize)
	if err != nil {
		return fmt.Errorf("error reading directory at LBA %d: %v", lba, err)
	}

	// find all the files in the directory
	for _, entry := range de {
		if entry.IsSelf || entry.IsParent {
			continue
		}

		// Build display path for logging
		displayPath := entry.Filename
		if relativePath != "" {
			displayPath = filepath.Join(relativePath, entry.Filename)
		}

		if !entry.IsSubdirectory {
			logger.LogInfo("Extracting file: %s", displayPath)
			// read the file
			extentSize := entry.Size
			roundedExtentSize := (extentSize + 2047) / 2048 * 2048
			extentBytes := make([]byte, roundedExtentSize)
			read, err := reader.ReadAtLba(extentBytes, int32(entry.Location))
			if err != nil {
				return fmt.Errorf("unable to read extent at location %d: %v", entry.Location, err)
			}
			if read != int(roundedExtentSize) {
				return fmt.Errorf("extent, read %d bytes instead of expected %d", read, roundedExtentSize)
			}
			fixedExtentBytes := extentBytes[:extentSize]
			// Get the trailing version number
			parts := strings.Split(entry.Filename, ";")
			if len(parts) != 2 {
				return fmt.Errorf("unexpected filename version format: %s", entry.Filename)
			}
			if parts[1] != "1" {
				logger.Warning("unexpected version number: %s", entry.Filename)
			}
			// remove the version number from the filename
			fileName := parts[0]
			// write the extent to a file
			extentFile := filepath.Join(outputDir, fileName)

			err = os.WriteFile(extentFile, fixedExtentBytes, 0644)
			if err != nil {
				return fmt.Errorf("failed to write extent to file: %w", err)
			}
		} else {
			logger.LogInfo("Extracting directory: %s", displayPath)
			// read the subdirectory, passing its size from the directory entry
			err = extractAll(reader, int32(entry.Location), entry.Size, filepath.Join(outputDir, entry.Filename), displayPath)
			if err != nil {
				return fmt.Errorf("unable to read subdirectory at location %d: %v", entry.Location, err)
			}
		}
	}
	return nil
}
