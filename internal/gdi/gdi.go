package gdi

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// GDI represents the complete metadata of a GD-ROM image
type GDI struct {
	TrackCount int
	Tracks     []Track
}

// Track represents a single track in a GD-ROM image
type Track struct {
	Number         int
	StartLBA       int
	Type           int
	BytesPerSector int
	Filename       string
	Flags          int
}

// ParseGDI parses a GDI file and returns metadata about its tracks
func ParseGDI(gdiPath string) (*GDI, error) {
	file, err := os.Open(gdiPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open GDI file: %w", err)
	}
	defer file.Close()

	gdiDir := filepath.Dir(gdiPath)
	scanner := bufio.NewScanner(file)

	// Read first line: track count
	if !scanner.Scan() {
		return nil, fmt.Errorf("GDI file is empty")
	}

	trackCount, err := strconv.Atoi(strings.TrimSpace(scanner.Text()))
	if err != nil {
		return nil, fmt.Errorf("invalid track count: %w", err)
	}

	tracks := make([]Track, 0, trackCount)

	// Parse each track line
	lineNum := 1
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		track, err := parseTrackLine(line)
		if err != nil {
			return nil, fmt.Errorf("error parsing line %d: %w", lineNum, err)
		}

		// Check if track file exists
		trackPath := filepath.Join(gdiDir, track.Filename)
		if _, err := os.Stat(trackPath); os.IsNotExist(err) {
			return nil, fmt.Errorf("track file not found: %s", track.Filename)
		}

		tracks = append(tracks, track)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading GDI file: %w", err)
	}

	// Validate track count
	if len(tracks) != trackCount {
		return nil, fmt.Errorf("track count mismatch: expected %d, got %d", trackCount, len(tracks))
	}

	return &GDI{
		TrackCount: trackCount,
		Tracks:     tracks,
	}, nil
}

// parseTrackLine parses a single track line from a GDI file
// Format: track_no start_lba type bytes_per_sector filename flags
func parseTrackLine(line string) (Track, error) {
	var track Track

	fields := make([]string, 0, 6)
	var currentField strings.Builder
	inQuotes := false

	for i := 0; i < len(line); i++ {
		ch := line[i]

		switch ch {
		case '"':
			// Quotes are only allowed around the filename (5th field).
			if !inQuotes {
				if len(fields) != 4 || currentField.Len() != 0 {
					return track, fmt.Errorf("quotes are only allowed around the filename field")
				}
				inQuotes = true
				continue
			}
			// closing quote for filename
			inQuotes = false
			fields = append(fields, currentField.String())
			currentField.Reset()
		case ' ', '\t':
			if inQuotes {
				currentField.WriteByte(ch)
			} else if currentField.Len() > 0 {
				fields = append(fields, currentField.String())
				currentField.Reset()
			}
		default:
			currentField.WriteByte(ch)
		}
	}

	if inQuotes {
		return track, fmt.Errorf("unterminated quoted filename")
	}

	if currentField.Len() > 0 {
		fields = append(fields, currentField.String())
	}

	// Validate field count
	if len(fields) != 6 {
		return track, fmt.Errorf("invalid track line format: expected 6 fields, got %d", len(fields))
	}

	// Parse fields
	var err error

	track.Number, err = strconv.Atoi(fields[0])
	if err != nil {
		return track, fmt.Errorf("invalid track number: %w", err)
	}

	track.StartLBA, err = strconv.Atoi(fields[1])
	if err != nil {
		return track, fmt.Errorf("invalid start LBA: %w", err)
	}

	track.Type, err = strconv.Atoi(fields[2])
	if err != nil {
		return track, fmt.Errorf("invalid type: %w", err)
	}

	track.BytesPerSector, err = strconv.Atoi(fields[3])
	if err != nil {
		return track, fmt.Errorf("invalid bytes per sector: %w", err)
	}

	track.Filename = fields[4]

	track.Flags, err = strconv.Atoi(fields[5])
	if err != nil {
		return track, fmt.Errorf("invalid flags: %w", err)
	}

	return track, nil
}
