package cdrom

import (
	"bytes"
	"fmt"
	"os"

	"github.com/lhsazevedo/gdworkbench/internal/logger"
)

// Mode 1 sector sync pattern (12 bytes)
var mode1SyncBytes = []byte{0x00, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x00}

// BlockReader provides block-level access to CD-ROM data using FAD addressing.
// FAD (Frame Address) is the absolute sector address on the disc.
type BlockReader interface {
	// ReadAt reads blocks at the specified FAD (Frame Address).
	// The buffer p must be a multiple of 2048 bytes (the ISO9660 block size).
	ReadAt(p []byte, fad int32) (int, error)
	// ReadAtLba reads blocks at an ISO9660 LBA (Logical Block Address).
	// Internally converts LBA to FAD by adding the standard 150-sector pre-gap.
	ReadAtLba(p []byte, lba int32) (int, error)
}

type Mode1View struct {
	file           *os.File
	startFAD       uint32
	size           int64
	lbaToFadOffset int32
}

func CreateMode1View(file *os.File, startFAD uint32) (*Mode1View, error) {
	return CreateMode1ViewWithLBAToFADOffset(file, startFAD, 150)
}

func CreateMode1ViewWithLBAToFADOffset(file *os.File, startFAD uint32, lbaToFadOffset int32) (*Mode1View, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("failed to get file size: %w", err)
	}

	return &Mode1View{
		file:           file,
		startFAD:       startFAD,
		size:           info.Size(),
		lbaToFadOffset: lbaToFadOffset,
	}, nil
}

// ReadAt reads data at the specified FAD (Frame Address).
// Extracts the 2048-byte user data from raw Mode 1 sectors (2352 bytes each).
func (v *Mode1View) ReadAt(p []byte, fad int32) (int, error) {
	if len(p)%2048 != 0 {
		return 0, fmt.Errorf("buffer size must be a multiple of 2048, got %d", len(p))
	}

	blocksNeeded := len(p) / 2048
	for i := 0; i < blocksNeeded; i++ {
		curFad := fad + int32(i)
		//fmt.Printf("Reading block %d at FAD %d\n", i, fad+int32(i)*2352)
		block := make([]byte, 2352)
		location := int64((curFad - int32(v.startFAD)) * 2352)
		n, err := v.file.ReadAt(block, location)
		if err != nil {
			return 0, err
		}

		if n != 2352 {
			return 0, fmt.Errorf("expected 2352 bytes, got %d", n)
		}

		// Parse the sector header (first 16 bytes)
		header := block[:16]
		// The sector header in Mode 1 is:
		// 0-11: Sync bytes (should be 00 FF FF FF FF FF FF FF FF FF FF 00)
		// 12-13: Minute and Second (BCD)
		// 14: Frame (BCD)
		// 15: Mode (should be 1)
		sync := header[0:12]
		min := header[12]
		sec := header[13]
		frame := header[14]
		mode := header[15]
		logger.LogTrace("Read sector %d at location %08X: MSF: %02X:%02X:%02X, Mode: %d", curFad, location, min, sec, frame, mode)

		if !bytes.Equal(sync, mode1SyncBytes) {
			return 0, fmt.Errorf("invalid sync bytes at sector %d: % X", curFad, sync)
		}
		if mode != 1 && mode != 2 {
			return 0, fmt.Errorf("unsupported sector mode %d at sector %d", mode, curFad)
		}
		// // hexdump sector
		// for j := 0; j < len(block)/16; j++ {
		// 	for k := 0; k < 16; k++ {
		// 		if j*16+k >= len(block) {
		// 			break
		// 		}
		// 		fmt.Printf("%02X ", block[j*16+k])
		// 	}
		// 	fmt.Print("  ")
		// 	// ascii dump
		// 	for k := 0; k < 16; k++ {
		// 		if j*16+k >= len(block) {
		// 			break
		// 		}
		// 		if block[j*16+k] >= 32 && block[j*16+k] <= 126 {
		// 			fmt.Printf("%c", block[j*16+k])
		// 		} else {
		// 			fmt.Print(".")
		// 		}
		// 	}
		// 	fmt.Println()
		// }

		switch mode {
		case 1:
			// Mode 1 user data starts at byte 16.
			copy(p[i*2048:], block[16:2064])
		case 2:
			// Mode 2 XA Form 1 user data starts at byte 24:
			// [16..23]=subheader (duplicated), [24..2071]=2048-byte payload.
			subMode := block[18]
			if subMode&0x20 != 0 {
				return 0, fmt.Errorf("unsupported mode 2 form 2 sector at sector %d", curFad)
			}
			copy(p[i*2048:], block[24:2072])
		}
	}

	return blocksNeeded * 2048, nil
}

// ReadAtLba reads data at an ISO9660 LBA (Logical Block Address).
func (v *Mode1View) ReadAtLba(p []byte, lba int32) (int, error) {
	return v.ReadAt(p, lba+v.lbaToFadOffset)
}
