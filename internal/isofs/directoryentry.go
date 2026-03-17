package isofs

import (
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/lhsazevedo/gdworkbench/internal/logger"
)

const (
	directoryEntryMinSize uint8 = 34  // min size is all the required fields (33 bytes) plus 1 byte for the filename
	directoryEntryMaxSize int   = 254 // max size allowed
)

// directoryEntry is a single directory entry
// also fulfills os.FileInfo
//
//	Name() string       // base name of the file
//	Size() int64        // length in bytes for regular files; system-dependent for others
//	Mode() FileMode     // file mode bits
//	ModTime() time.Time // modification time
//	IsDir() bool        // abbreviation for Mode().IsDir()
//	Sys() interface{}   // underlying data source (can return nil)
type directoryEntry struct {
	ExtAttrSize              uint8
	Location                 uint32
	Size                     uint32
	Creation                 time.Time
	IsHidden                 bool
	IsSubdirectory           bool
	IsAssociated             bool
	HasExtendedAttrs         bool
	HasOwnerGroupPermissions bool
	HasMoreEntries           bool
	IsSelf                   bool
	IsParent                 bool
	VolumeSequence           uint16
	// filesystem               *FileSystem
	Filename string
	// extensions               []directoryEntrySystemUseExtension
}

func (de *directoryEntry) countNamelenBytes() int {
	// size includes the ";1" at the end as two bytes if a filename
	var namelen int
	switch {
	case de.IsSelf:
		namelen = 1
	case de.IsParent:
		namelen = 1
	default:
		namelen = len(de.Filename)
	}

	return namelen
}

func (de *directoryEntry) countBaseBytes() int {
	namelen := de.countNamelenBytes()
	// if even, we add one byte of padding to always end on an even byte
	if namelen%2 == 0 {
		namelen++
	}

	return 33 + namelen
}

func (de *directoryEntry) toBytes(skipExt bool, ceBlocks []uint32) ([][]byte, error) {
	baseRecordSize := de.countBaseBytes()
	namelen := de.countNamelenBytes()

	b := make([]byte, baseRecordSize)

	b[1] = de.ExtAttrSize
	binary.LittleEndian.PutUint32(b[2:6], de.Location)
	binary.BigEndian.PutUint32(b[6:10], de.Location)
	binary.LittleEndian.PutUint32(b[10:14], de.Size)
	binary.BigEndian.PutUint32(b[14:18], de.Size)
	copy(b[18:25], timeToBytes(de.Creation))

	// set the flags
	var flagByte byte = 0x00
	if de.IsHidden {
		flagByte |= 0x01
	}
	if de.IsSubdirectory {
		flagByte |= 0x02
	}
	if de.IsAssociated {
		flagByte |= 0x04
	}
	if de.HasExtendedAttrs {
		flagByte |= 0x08
	}
	if de.HasOwnerGroupPermissions {
		flagByte |= 0x10
	}
	if de.HasMoreEntries {
		flagByte |= 0x80
	}
	b[25] = flagByte
	// volume sequence number - uint16 in both endian
	binary.LittleEndian.PutUint16(b[28:30], de.VolumeSequence)
	binary.BigEndian.PutUint16(b[30:32], de.VolumeSequence)

	b[32] = uint8(namelen)

	// save the filename
	var filenameBytes []byte
	var err error
	switch {
	case de.IsSelf:
		filenameBytes = []byte{0x00}
	case de.IsParent:
		filenameBytes = []byte{0x01}
	default:
		// first validate the filename
		logger.LogDebug("GD-ROM: Forcing SUSP extensions to false when validating filename")
		// SUSP extensions are not used by GD-ROM
		err = validateFilename(de.Filename, de.IsSubdirectory, false)
		if err != nil {
			nametype := "filename"
			if de.IsSubdirectory {
				nametype = "directory"
			}
			return nil, fmt.Errorf("invalid %s %s: %v", nametype, de.Filename, err)
		}
		filenameBytes, err = stringToASCIIBytes(de.Filename)
		if err != nil {
			return nil, fmt.Errorf("error converting filename to bytes: %v", err)
		}
	}

	// copy it over
	copy(b[33:], filenameBytes)

	// GD-ROM does not use directory entry extensions (SUSP/Rock Ridge)
	logger.LogDebug("GD-ROM: Forcing directory entry extensions to be empty")
	var extBytes [][]byte
	// if !skipExt {
	// 	extBytes, err = dirEntryExtensionsToBytes(de.extensions, directoryEntryMaxSize-len(b), de.filesystem.blocksize, ceBlocks)
	// 	if err != nil {
	// 		return nil, fmt.Errorf("enable to convert directory entry SUSP extensions to bytes: %v", err)
	// 	}
	// 	b = append(b, extBytes[0]...)
	// }
	// always end on an even
	if len(b)%2 != 0 {
		b = append(b, 0x00)
	}
	// update the record size
	b[0] = uint8(len(b))

	recWithCE := [][]byte{b}
	if len(extBytes) > 1 {
		recWithCE = append(recWithCE, extBytes[1:]...)
	}
	return recWithCE, nil
}

// parseDirEntry takes the bytes of a single directory entry
// and parses it, including pulling in continuation entry bytes
// func parseDirEntry(b []byte, f *FileSystem) (*directoryEntry, error) {
func parseDirEntry(b []byte) (*directoryEntry, error) {
	// empty entry means nothing more to read - this might not actually be accurate, but work with it for now
	if len(b) < 1 {
		return nil, errors.New("cannot parse zero length directory entry")
	}
	entryLen := int(b[0])
	if entryLen == 0 {
		return nil, nil
	}
	// get the bytes
	de, err := dirEntryFromBytes(b[:entryLen], nil)
	// de, err := dirEntryFromBytes(b[:entryLen], f.suspExtensions)
	if err != nil {
		return nil, fmt.Errorf("invalid directory entry : %v", err)
	}
	// de.filesystem = f

	// if f.suspEnabled && len(de.extensions) > 0 {
	// 	// if the last entry is a continuation SUSP entry and SUSP is enabled, we need to follow and parse them
	// 	// because the extensions can be a linked list directory -> CE area -> CE area ...
	// 	//   we need to loop until it is no more
	// 	for {
	// 		if ce, ok := de.extensions[len(de.extensions)-1].(directoryEntrySystemUseContinuation); ok {
	// 			location := int64(ce.Location())
	// 			size := int(ce.ContinuationLength())
	// 			offset := int64(ce.Offset())
	// 			// read it from disk
	// 			continuationBytes := make([]byte, size)
	// 			read, err := f.backend.ReadAt(continuationBytes, location*f.blocksize+offset)
	// 			if err != nil {
	// 				return nil, fmt.Errorf("error reading continuation entry data at %d: %v", location, err)
	// 			}
	// 			if read != size {
	// 				return nil, fmt.Errorf("read continuation entry data %d bytes instead of expected %d", read, size)
	// 			}
	// 			// parse and append
	// 			entries, err := parseDirectoryEntryExtensions(continuationBytes, f.suspExtensions)
	// 			if err != nil {
	// 				return nil, fmt.Errorf("error parsing continuation entry data at %d: %v", location, err)
	// 			}
	// 			// remove the CE one from the extensions array and append our new ones
	// 			de.extensions = append(de.extensions[:len(de.extensions)-1], entries...)
	// 		} else {
	// 			break
	// 		}
	// 	}
	// }
	return de, nil
}

// parseDirEntries takes all of the bytes in a special file (i.e. a directory)
// and gets all of the DirectoryEntry for that directory
// this is, essentially, the equivalent of `ls -l` or if you prefer `dir`
func parseDirEntries(b []byte) ([]*directoryEntry, error) {
	dirEntries := make([]*directoryEntry, 0, 20)
	count := 0
	for i := 0; i < len(b); count++ {
		// empty entry means nothing more to read - this might not actually be accurate, but work with it for now
		entryLen := int(b[i+0])
		if entryLen == 0 {
			i += (int(2048) - i%int(2048))
			continue
		}
		de, err := parseDirEntry(b[i+0 : i+entryLen])
		if err != nil {
			return nil, fmt.Errorf("invalid directory entry %d at byte %d: %v", count, i, err)
		}
		// // some extensions to directory relocation, so check if we should ignore it
		// if f.suspEnabled {
		// 	for _, e := range f.suspExtensions {
		// 		if e.Relocated(de) {
		// 			de = nil
		// 			break
		// 		}
		// 	}
		// }

		if de != nil {
			dirEntries = append(dirEntries, de)
		}
		i += entryLen
	}
	return dirEntries, nil
}

func dirEntryFromBytes(b []byte, ext []suspExtension) (*directoryEntry, error) {
	// has to be at least 34 bytes
	if len(b) < int(directoryEntryMinSize) {
		return nil, fmt.Errorf("cannot read directoryEntry from %d bytes, fewer than minimum of %d bytes", len(b), directoryEntryMinSize)
	}
	recordSize := b[0]
	// what if it is not the right size?
	if len(b) != int(recordSize) {
		return nil, fmt.Errorf("directoryEntry should be size %d bytes according to first byte, but have %d bytes", recordSize, len(b))
	}
	extAttrSize := b[1]
	location := binary.LittleEndian.Uint32(b[2:6])
	size := binary.LittleEndian.Uint32(b[10:14])
	creation := bytesToTime(b[18:25])

	// get the flags
	flagByte := b[25]
	isHidden := flagByte&0x01 == 0x01
	isSubdirectory := flagByte&0x02 == 0x02
	isAssociated := flagByte&0x04 == 0x04
	hasExtendedAttrs := flagByte&0x08 == 0x08
	hasOwnerGroupPermissions := flagByte&0x10 == 0x10
	hasMoreEntries := flagByte&0x80 == 0x80

	volumeSequence := binary.LittleEndian.Uint16(b[28:30])

	// size includes the ";1" at the end as two bytes and any padding
	namelen := b[32]
	nameLenWithPadding := namelen

	// get the filename itself
	nameBytes := b[33 : 33+namelen]
	if namelen > 1 && namelen%2 == 0 {
		nameLenWithPadding++
	}
	var filename string
	var isSelf, isParent bool
	switch {
	case namelen == 1 && nameBytes[0] == 0x00:
		filename = ""
		isSelf = true
	case namelen == 1 && nameBytes[0] == 0x01:
		filename = ""
		isParent = true
	default:
		filename = string(nameBytes)
	}

	// and now for extensions in the system use area
	// GD-ROM does not use SUSP/Rock Ridge extensions, so we skip parsing them
	if len(b) > 33+int(nameLenWithPadding) {
		logger.LogDebug("GD-ROM: Ignoring found directory system use extensions")
		// System use area exists but is ignored for GD-ROM
	}

	return &directoryEntry{
		ExtAttrSize:              extAttrSize,
		Location:                 location,
		Size:                     size,
		Creation:                 creation,
		IsHidden:                 isHidden,
		IsSubdirectory:           isSubdirectory,
		IsAssociated:             isAssociated,
		HasExtendedAttrs:         hasExtendedAttrs,
		HasOwnerGroupPermissions: hasOwnerGroupPermissions,
		HasMoreEntries:           hasMoreEntries,
		IsSelf:                   isSelf,
		IsParent:                 isParent,
		VolumeSequence:           volumeSequence,
		Filename:                 filename,
		// Extensions:               suspFields,
	}, nil
}

// utilities

func bytesToTime(b []byte) time.Time {
	year := int(b[0])
	month := time.Month(b[1])
	date := int(b[2])
	hour := int(b[3])
	minute := int(b[4])
	second := int(b[5])
	offset := int(int8(b[6]))
	location := time.FixedZone("iso", offset*15*60)
	return time.Date(year+1900, month, date, hour, minute, second, 0, location)
}

func timeToBytes(t time.Time) []byte {
	year := t.Year()
	month := t.Month()
	date := t.Day()
	second := t.Second()
	minute := t.Minute()
	hour := t.Hour()
	_, offset := t.Zone()
	b := make([]byte, 7)
	b[0] = byte(year - 1900)
	b[1] = byte(month)
	b[2] = byte(date)
	b[3] = byte(hour)
	b[4] = byte(minute)
	b[5] = byte(second)
	b[6] = byte(int8(offset / 60 / 15))
	return b
}

// convert a string to ascii bytes, but only accept valid d-characters
func validateFilename(s string, isDir, suspExtension bool) error {
	var err error
	if suspExtension {
		return fmt.Errorf("SUSP extensions not supported")
		// err = validateSUSPFilename(s, isDir)
	} else {
		err = validateISOFilename(s, isDir)
	}
	return err
}

// validateISOFilename validates a filename that is plain ISO9660-compliant (levels 2 & 3)
func validateISOFilename(s string, isDir bool) error {
	var err error
	// all allowed up to 30 characters, of A-Z,0-9,_
	if isDir {
		re := regexp.MustCompile("^[A-Z0-9_]{1,30}$")
		if !re.MatchString(s) {
			err = fmt.Errorf("directory name must be of up to 30 characters from A-Z0-9_")
		}
	} else {
		// filename also allowed an optional '.' plus up to 3 characters of A-Z,0-9,_, plus must have ";1"
		re := regexp.MustCompile("^[A-Z0-9_]+(.[A-Z0-9_]*)?;1$")
		switch {
		case !re.MatchString(s):
			err = fmt.Errorf("file name must be of characters from A-Z0-9_, followed by an optional '.' and an extension of the same characters")
		case len(strings.ReplaceAll(s, ".", "")) > 30:
			err = fmt.Errorf("file name must be at most 30 characters, not including the separator '.'")
		}
	}
	return err
}

// convert a string to a byte array, if all characters are valid ascii
func stringToASCIIBytes(s string) ([]byte, error) {
	length := len(s)
	b := make([]byte, length)
	// convert the name into 11 bytes
	r := []rune(s)
	// take the first 8 characters
	for i := 0; i < length; i++ {
		val := int(r[i])
		// we only can handle values less than max byte = 255
		if val > 255 {
			return nil, fmt.Errorf("non-ASCII character in name: %s", s)
		}
		b[i] = byte(val)
	}
	return b, nil
}

// GD-ROM: Dummy susp extension type
type suspExtension interface {
}
