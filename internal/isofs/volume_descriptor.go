package isofs

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strconv"
	"time"
)

type volumeDescriptorType uint8

const (
	volumeDescriptorBoot          volumeDescriptorType = 0x00
	volumeDescriptorPrimary       volumeDescriptorType = 0x01
	volumeDescriptorSupplementary volumeDescriptorType = 0x02
	volumeDescriptorPartition     volumeDescriptorType = 0x03
	volumeDescriptorTerminator    volumeDescriptorType = 0xff
)

const (
	isoIdentifier uint64 = 0x4344303031 // string "CD001"
	isoVersion    uint8  = 0x01
	// bootSystemIdentifier        = "EL TORITO SPECIFICATION"
)

// volumeDescriptor interface for any given type of volume descriptor
type volumeDescriptor interface {
	Type() volumeDescriptorType
	toBytes() []byte
	equal(volumeDescriptor) bool
}

type primaryVolumeDescriptor struct {
	SystemIdentifier           string // length 32 bytes
	VolumeIdentifier           string // length 32 bytes
	VolumeSize                 uint32 // in blocks
	SetSize                    uint16
	SequenceNumber             uint16
	Blocksize                  uint16
	PathTableSize              uint32
	PathTableLLocation         uint32
	PathTableLOptionalLocation uint32
	PathTableMLocation         uint32
	PathTableMOptionalLocation uint32
	RootDirectoryEntry         *directoryEntry
	VolumeSetIdentifier        string // 128 bytes
	PublisherIdentifier        string // 128 bytes
	PreparerIdentifier         string // 128 bytes
	ApplicationIdentifier      string // 128 bytes
	CopyrightFile              string // 37 bytes
	AbstractFile               string // 37 bytes
	BibliographicFile          string // 37 bytes
	Creation                   time.Time
	Modification               time.Time
	Expiration                 time.Time
	Effective                  time.Time
}

type terminatorVolumeDescriptor struct {
}

// primaryVolumeDescriptor
func (v *primaryVolumeDescriptor) Type() volumeDescriptorType {
	return volumeDescriptorPrimary
}
func (v *primaryVolumeDescriptor) equal(a volumeDescriptor) bool {
	return bytes.Equal(v.toBytes(), a.toBytes())
}
func (v *primaryVolumeDescriptor) toBytes() []byte {
	b := volumeDescriptorFirstBytes(volumeDescriptorPrimary)

	copy(b[8:40], v.SystemIdentifier)
	copy(b[40:72], v.VolumeIdentifier)
	binary.LittleEndian.PutUint32(b[80:84], v.VolumeSize)
	binary.BigEndian.PutUint32(b[84:88], v.VolumeSize)
	binary.LittleEndian.PutUint16(b[120:122], v.SetSize)
	binary.BigEndian.PutUint16(b[122:124], v.SetSize)
	binary.LittleEndian.PutUint16(b[124:126], v.SequenceNumber)
	binary.BigEndian.PutUint16(b[126:128], v.SequenceNumber)
	binary.LittleEndian.PutUint16(b[128:130], v.Blocksize)
	binary.BigEndian.PutUint16(b[130:132], v.Blocksize)
	binary.LittleEndian.PutUint32(b[132:136], v.PathTableSize)
	binary.BigEndian.PutUint32(b[136:140], v.PathTableSize)
	binary.LittleEndian.PutUint32(b[140:144], v.PathTableLLocation)
	binary.LittleEndian.PutUint32(b[144:148], v.PathTableLOptionalLocation)
	binary.BigEndian.PutUint32(b[148:152], v.PathTableMLocation)
	binary.BigEndian.PutUint32(b[152:156], v.PathTableMOptionalLocation)

	rootDirEntry := make([]byte, 34)

	if v.RootDirectoryEntry != nil {
		// we will skip the extensions anyways, so the CE blocks do not matter
		rootDirEntrySlice, _ := v.RootDirectoryEntry.toBytes(true, []uint32{})
		rootDirEntry = rootDirEntrySlice[0]
	}
	copy(b[156:156+34], rootDirEntry)

	copy(b[190:190+128], v.VolumeSetIdentifier)
	copy(b[318:318+128], v.PublisherIdentifier)
	copy(b[446:446+128], v.PreparerIdentifier)
	copy(b[574:574+128], v.ApplicationIdentifier)
	copy(b[702:702+37], v.CopyrightFile)
	copy(b[739:739+37], v.AbstractFile)
	copy(b[776:776+37], v.BibliographicFile)
	copy(b[813:813+17], timeToDecBytes(v.Creation))
	copy(b[830:830+17], timeToDecBytes(v.Modification))
	copy(b[847:847+17], timeToDecBytesOrZero(v.Expiration))
	copy(b[864:864+17], timeToDecBytesOrZero(v.Effective))

	// these two are set by the standard
	b[881] = 1
	b[882] = 0

	return b
}

// volumeDescriptorFromBytes create a volumeDescriptor struct from bytes
func volumeDescriptorFromBytes(b []byte) (volumeDescriptor, error) {
	if len(b) != int(volumeDescriptorSize) {
		return nil, fmt.Errorf("cannot read volume descriptor from bytes of length %d, must be %d", len(b), volumeDescriptorSize)
	}
	// validate the signature
	tmpb := make([]byte, 8)
	copy(tmpb[3:8], b[1:6])
	signature := binary.BigEndian.Uint64(tmpb)
	if signature != isoIdentifier {
		return nil, fmt.Errorf("mismatched ISO identifier in Volume Descriptor. Found %x expected %x", signature, isoIdentifier)
	}
	// validate the version
	version := b[6]
	if volumeDescriptorType(b[0]) == volumeDescriptorPrimary && version != isoVersion {
		return nil, fmt.Errorf("mismatched ISO version in Primary Volume Descriptor. Found %x expected %x", version, isoVersion)
	}
	// get the type and data - later we will be more intelligent about this and read actual primary volume info
	vdType := volumeDescriptorType(b[0])
	var vd volumeDescriptor
	var err error

	switch vdType {
	case volumeDescriptorPrimary:
		vd, err = parsePrimaryVolumeDescriptor(b)
		if err != nil {
			return nil, fmt.Errorf("unable to parse primary volume descriptor bytes: %v", err)
		}
	case volumeDescriptorBoot:
		return nil, fmt.Errorf("boot volume descriptor not supported")
		// vd, err = parseBootVolumeDescriptor(b)
		// if err != nil {
		// 	return nil, fmt.Errorf("unable to parse primary volume descriptor bytes: %v", err)
		// }
	case volumeDescriptorTerminator:
		vd = &terminatorVolumeDescriptor{}
	case volumeDescriptorPartition:
		return nil, fmt.Errorf("partition volume descriptor not supported")
		// vd = &partitionVolumeDescriptor{
		// 	data: b[8:volumeDescriptorSize],
		// }
	case volumeDescriptorSupplementary:
		return nil, fmt.Errorf("supplementary volume descriptor not supported")
		// vd, err = parseSupplementaryVolumeDescriptor(b)
		// if err != nil {
		// 	return nil, fmt.Errorf("unable to parse primary volume descriptor bytes: %v", err)
		// }
	default:
		return nil, fmt.Errorf("unknown volume descriptor type %d", vdType)
	}
	return vd, nil
}

func parsePrimaryVolumeDescriptor(b []byte) (*primaryVolumeDescriptor, error) {
	blocksize := binary.LittleEndian.Uint16(b[128:130])

	creation, err := decBytesToTime(b[813 : 813+17])
	if err != nil {
		return nil, fmt.Errorf("unable to convert creation date/time from bytes: %v", err)
	}
	modification, err := decBytesToTime(b[830 : 830+17])
	if err != nil {
		return nil, fmt.Errorf("unable to convert modification date/time from bytes: %v", err)
	}
	// expiration can be never
	nullBytes := []byte{48, 48, 48, 48, 48, 48, 48, 48, 48, 48, 48, 48, 48, 48, 48, 48, 0}
	var expiration, effective time.Time
	expirationBytes := b[847 : 847+17]
	effectiveBytes := b[864 : 864+17]
	if !bytes.Equal(expirationBytes, nullBytes) {
		expiration, err = decBytesToTime(expirationBytes)
		if err != nil {
			return nil, fmt.Errorf("unable to convert expiration date/time from bytes: %v", err)
		}
	}
	if !bytes.Equal(effectiveBytes, nullBytes) {
		effective, err = decBytesToTime(effectiveBytes)
		if err != nil {
			return nil, fmt.Errorf("unable to convert effective date/time from bytes: %v", err)
		}
	}

	rootDirEntry, err := dirEntryFromBytes(b[156:156+34], nil)
	if err != nil {
		return nil, fmt.Errorf("unable to read root directory entry: %v", err)
	}

	return &primaryVolumeDescriptor{
		SystemIdentifier:           string(b[8:40]),
		VolumeIdentifier:           string(b[40:72]),
		VolumeSize:                 binary.LittleEndian.Uint32(b[80:84]),
		SetSize:                    binary.LittleEndian.Uint16(b[120:122]),
		SequenceNumber:             binary.LittleEndian.Uint16(b[124:126]),
		Blocksize:                  blocksize,
		PathTableSize:              binary.LittleEndian.Uint32(b[132:136]),
		PathTableLLocation:         binary.LittleEndian.Uint32(b[140:144]),
		PathTableLOptionalLocation: binary.LittleEndian.Uint32(b[144:148]),
		PathTableMLocation:         binary.BigEndian.Uint32(b[148:152]),
		PathTableMOptionalLocation: binary.BigEndian.Uint32(b[152:156]),
		VolumeSetIdentifier:        string(b[190 : 190+128]),
		PublisherIdentifier:        string(b[318 : 318+128]),
		PreparerIdentifier:         string(b[446 : 446+128]),
		ApplicationIdentifier:      string(b[574 : 574+128]),
		CopyrightFile:              string(b[702 : 702+37]),
		AbstractFile:               string(b[739 : 739+37]),
		BibliographicFile:          string(b[776 : 776+37]),
		Creation:                   creation,
		Modification:               modification,
		Expiration:                 expiration,
		Effective:                  effective,
		RootDirectoryEntry:         rootDirEntry,
	}, nil
}

// terminatorVolumeDescriptor
func (v *terminatorVolumeDescriptor) Type() volumeDescriptorType {
	return volumeDescriptorTerminator
}
func (v *terminatorVolumeDescriptor) equal(a volumeDescriptor) bool {
	return bytes.Equal(v.toBytes(), a.toBytes())
}
func (v *terminatorVolumeDescriptor) toBytes() []byte {
	b := volumeDescriptorFirstBytes(volumeDescriptorTerminator)
	return b
}

// utilities
func volumeDescriptorFirstBytes(t volumeDescriptorType) []byte {
	b := make([]byte, volumeDescriptorSize)

	b[0] = byte(t)
	tmpb := make([]byte, 8)
	binary.BigEndian.PutUint64(tmpb, isoIdentifier)
	copy(b[1:6], tmpb[3:8])
	b[6] = isoVersion
	return b
}

func decBytesToTime(b []byte) (time.Time, error) {
	year := string(b[0:4])
	month := string(b[4:6])
	date := string(b[6:8])
	hour := string(b[8:10])
	minute := string(b[10:12])
	second := string(b[12:14])
	csec := string(b[14:16])
	offset := int(int8(b[16]))
	location := offset * 15
	format := "2006-01-02T15:04:05-07:00"
	offsetHr := location / 60
	offsetMin := location % 60
	offsetString := ""
	// if negative offset, show it just on the hour part, not twice, so we end up with "-06:30" and not "-06:-30"
	switch {
	case offset == 0:
		offsetString = "+00:00"
	case offset < 0:
		offsetString = fmt.Sprintf("-%02d:%02d", -offsetHr, -offsetMin)
	case offset > 0:
		offsetString = fmt.Sprintf("+%02d:%02d", offsetHr, offsetMin)
	}
	return time.Parse(format, fmt.Sprintf("%s-%s-%sT%s:%s:%s.%s%s", year, month, date, hour, minute, second, csec, offsetString))
}

// pvdZeroDate is the 17-byte ISO 9660 representation of an unset date/time:
// sixteen ASCII '0' characters (0x30) followed by a zero offset byte (0x00).
var pvdZeroDate = []byte{
	0x30, 0x30, 0x30, 0x30, 0x30, 0x30, 0x30, 0x30,
	0x30, 0x30, 0x30, 0x30, 0x30, 0x30, 0x30, 0x30, 0x00,
}

// timeToDecBytesOrZero returns the 17-byte PVD decimal timestamp for t, or the
// standard zero pattern when t is the zero value (meaning "not set").
func timeToDecBytesOrZero(t time.Time) []byte {
	if t.IsZero() {
		return pvdZeroDate
	}
	return timeToDecBytes(t)
}

func timeToDecBytes(t time.Time) []byte {
	year := strconv.Itoa(t.Year())
	month := strconv.Itoa(int(t.Month()))
	date := strconv.Itoa(t.Day())
	hour := strconv.Itoa(t.Hour())
	minute := strconv.Itoa(t.Minute())
	second := strconv.Itoa(t.Second())
	csec := strconv.Itoa(t.Nanosecond() / 1e+7)
	_, offset := t.Zone()
	b := make([]byte, 17)
	copy(b[0:4], fmt.Sprintf("%04s", year))
	copy(b[4:6], fmt.Sprintf("%02s", month))
	copy(b[6:8], fmt.Sprintf("%02s", date))
	copy(b[8:10], fmt.Sprintf("%02s", hour))
	copy(b[10:12], fmt.Sprintf("%02s", minute))
	copy(b[12:14], fmt.Sprintf("%02s", second))
	copy(b[14:16], fmt.Sprintf("%02s", csec))
	b[16] = byte(offset / 60 / 15)
	return b
}
