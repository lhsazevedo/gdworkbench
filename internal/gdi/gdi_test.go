package gdi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseGDI_ValidFile(t *testing.T) {
	// Create a temporary directory with test files
	tmpDir := t.TempDir()

	// Create test track files
	track1 := filepath.Join(tmpDir, "track1.bin")
	track2 := filepath.Join(tmpDir, "track2.bin")
	track3 := filepath.Join(tmpDir, "track3.bin")

	createTestFile(t, track1)
	createTestFile(t, track2)
	createTestFile(t, track3)

	// Create GDI file
	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `3
1     0 4 2352 track1.bin 0
2   450 0 2352 track2.bin 0
3 45000 4 2352 track3.bin 0
`
	writeTestFile(t, gdiPath, gdiContent)

	// Parse GDI
	metadata, err := ParseGDI(gdiPath)
	if err != nil {
		t.Fatalf("ParseGDI failed: %v", err)
	}

	// Validate metadata
	if metadata.TrackCount != 3 {
		t.Errorf("expected track count 3, got %d", metadata.TrackCount)
	}

	if len(metadata.Tracks) != 3 {
		t.Fatalf("expected 3 tracks, got %d", len(metadata.Tracks))
	}

	// Validate first track
	track1Data := metadata.Tracks[0]
	if track1Data.Number != 1 {
		t.Errorf("track 1: expected number 1, got %d", track1Data.Number)
	}
	if track1Data.StartLBA != 0 {
		t.Errorf("track 1: expected start LBA 0, got %d", track1Data.StartLBA)
	}
	if track1Data.Type != 4 {
		t.Errorf("track 1: expected type 4, got %d", track1Data.Type)
	}
	if track1Data.BytesPerSector != 2352 {
		t.Errorf("track 1: expected bytes per sector 2352, got %d", track1Data.BytesPerSector)
	}
	if track1Data.Filename != "track1.bin" {
		t.Errorf("track 1: expected filename 'track1.bin', got '%s'", track1Data.Filename)
	}
	if track1Data.Flags != 0 {
		t.Errorf("track 1: expected flags 0, got %d", track1Data.Flags)
	}

	// Validate second track (audio)
	track2Data := metadata.Tracks[1]
	if track2Data.Number != 2 {
		t.Errorf("track 2: expected number 2, got %d", track2Data.Number)
	}
	if track2Data.Type != 0 {
		t.Errorf("track 2: expected type 0 (audio), got %d", track2Data.Type)
	}

	// Validate third track
	track3Data := metadata.Tracks[2]
	if track3Data.Number != 3 {
		t.Errorf("track 3: expected number 3, got %d", track3Data.Number)
	}
	if track3Data.StartLBA != 45000 {
		t.Errorf("track 3: expected start LBA 45000, got %d", track3Data.StartLBA)
	}
}

func TestParseGDI_FilenameWithSpaces_Quoted(t *testing.T) {
	// Create a temporary directory with test files
	tmpDir := t.TempDir()

	// Create test track file with spaces in name
	trackFile := filepath.Join(tmpDir, "track with spaces.bin")
	createTestFile(t, trackFile)

	// Create GDI file with quoted filename
	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `1
1 0 4 2352 "track with spaces.bin" 0
`
	writeTestFile(t, gdiPath, gdiContent)

	// Parse GDI
	metadata, err := ParseGDI(gdiPath)
	if err != nil {
		t.Fatalf("ParseGDI failed: %v", err)
	}

	// Validate metadata
	if metadata.TrackCount != 1 {
		t.Errorf("expected track count 1, got %d", metadata.TrackCount)
	}

	if len(metadata.Tracks) != 1 {
		t.Fatalf("expected 1 track, got %d", len(metadata.Tracks))
	}

	// Validate filename with spaces
	track := metadata.Tracks[0]
	if track.Filename != "track with spaces.bin" {
		t.Errorf("expected filename 'track with spaces.bin', got '%s'", track.Filename)
	}
}

func TestParseGDI_FilenameWithSpaces_MultipleQuotedFields(t *testing.T) {
	// Create a temporary directory with test files
	tmpDir := t.TempDir()

	// Create test track file with spaces in name
	trackFile := filepath.Join(tmpDir, "my game track 01.bin")
	createTestFile(t, trackFile)

	// Create GDI file with quoted filename containing multiple words
	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `1
1 0 4 2352 "my game track 01.bin" 0
`
	writeTestFile(t, gdiPath, gdiContent)

	// Parse GDI
	metadata, err := ParseGDI(gdiPath)
	if err != nil {
		t.Fatalf("ParseGDI failed: %v", err)
	}

	// Validate filename
	track := metadata.Tracks[0]
	if track.Filename != "my game track 01.bin" {
		t.Errorf("expected filename 'my game track 01.bin', got '%s'", track.Filename)
	}
}

func TestParseGDI_FilenameWithSpaces_Unquoted(t *testing.T) {
	// Create a temporary directory with test files
	tmpDir := t.TempDir()

	// Create test track file with spaces in name
	trackFile := filepath.Join(tmpDir, "track with spaces.bin")
	createTestFile(t, trackFile)

	// Create GDI file with unquoted filename (should fail or be parsed incorrectly)
	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `1
1 0 4 2352 track with spaces.bin 0
`
	writeTestFile(t, gdiPath, gdiContent)

	// Parse GDI - this should fail because unquoted spaces create too many fields
	_, err := ParseGDI(gdiPath)
	if err == nil {
		t.Error("expected error for unquoted filename with spaces, got nil")
	}
}

func TestParseGDI_EmptyFile(t *testing.T) {
	tmpDir := t.TempDir()
	gdiPath := filepath.Join(tmpDir, "test.gdi")
	writeTestFile(t, gdiPath, "")

	_, err := ParseGDI(gdiPath)
	if err == nil {
		t.Error("expected error for empty file, got nil")
	}
	if err != nil && err.Error() != "GDI file is empty" && !contains(err.Error(), "empty") {
		t.Errorf("expected 'empty' error, got: %v", err)
	}
}

func TestParseGDI_MissingTrackCount(t *testing.T) {
	tmpDir := t.TempDir()
	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `1 0 4 2352 track.bin 0
`
	writeTestFile(t, gdiPath, gdiContent)

	_, err := ParseGDI(gdiPath)
	if err == nil {
		t.Error("expected error for missing track count, got nil")
	}
}

func TestParseGDI_InvalidTrackCount(t *testing.T) {
	tmpDir := t.TempDir()
	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `invalid
1 0 4 2352 track.bin 0
`
	writeTestFile(t, gdiPath, gdiContent)

	_, err := ParseGDI(gdiPath)
	if err == nil {
		t.Error("expected error for invalid track count, got nil")
	}
	if err != nil && !contains(err.Error(), "track count") {
		t.Errorf("expected 'track count' error, got: %v", err)
	}
}

func TestParseGDI_TrackCountMismatch(t *testing.T) {
	tmpDir := t.TempDir()

	track1 := filepath.Join(tmpDir, "track1.bin")
	track2 := filepath.Join(tmpDir, "track2.bin")
	createTestFile(t, track1)
	createTestFile(t, track2)

	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `3
1 0 4 2352 track1.bin 0
2 450 0 2352 track2.bin 0
`
	writeTestFile(t, gdiPath, gdiContent)

	_, err := ParseGDI(gdiPath)
	if err == nil {
		t.Error("expected error for track count mismatch, got nil")
	}
	if err != nil && !contains(err.Error(), "track count mismatch") {
		t.Errorf("expected 'track count mismatch' error, got: %v", err)
	}
}

func TestParseGDI_InvalidTrackLine_TooFewFields(t *testing.T) {
	tmpDir := t.TempDir()

	track1 := filepath.Join(tmpDir, "track1.bin")
	createTestFile(t, track1)

	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `1
1 0 4 2352
`
	writeTestFile(t, gdiPath, gdiContent)

	_, err := ParseGDI(gdiPath)
	if err == nil {
		t.Error("expected error for invalid track line, got nil")
	}
	if err != nil && !contains(err.Error(), "6 fields") {
		t.Errorf("expected '6 fields' error, got: %v", err)
	}
}

func TestParseGDI_InvalidTrackLine_TooManyFields(t *testing.T) {
	tmpDir := t.TempDir()

	track1 := filepath.Join(tmpDir, "track1.bin")
	createTestFile(t, track1)

	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `1
1 0 4 2352 track1.bin 0 extra
`
	writeTestFile(t, gdiPath, gdiContent)

	_, err := ParseGDI(gdiPath)
	if err == nil {
		t.Error("expected error for too many fields, got nil")
	}
	if err != nil && !contains(err.Error(), "6 fields") {
		t.Errorf("expected '6 fields' error, got: %v", err)
	}
}

func TestParseGDI_MissingTrackFile(t *testing.T) {
	tmpDir := t.TempDir()

	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `1
1 0 4 2352 nonexistent.bin 0
`
	writeTestFile(t, gdiPath, gdiContent)

	_, err := ParseGDI(gdiPath)
	if err == nil {
		t.Error("expected error for missing track file, got nil")
	}
	if err != nil && !contains(err.Error(), "not found") {
		t.Errorf("expected 'not found' error, got: %v", err)
	}
}

func TestParseGDI_InvalidTrackNumber(t *testing.T) {
	tmpDir := t.TempDir()

	track1 := filepath.Join(tmpDir, "track1.bin")
	createTestFile(t, track1)

	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `1
invalid 0 4 2352 track1.bin 0
`
	writeTestFile(t, gdiPath, gdiContent)

	_, err := ParseGDI(gdiPath)
	if err == nil {
		t.Error("expected error for invalid track number, got nil")
	}
	if err != nil && !contains(err.Error(), "track number") {
		t.Errorf("expected 'track number' error, got: %v", err)
	}
}

func TestParseGDI_InvalidStartLBA(t *testing.T) {
	tmpDir := t.TempDir()

	track1 := filepath.Join(tmpDir, "track1.bin")
	createTestFile(t, track1)

	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `1
1 invalid 4 2352 track1.bin 0
`
	writeTestFile(t, gdiPath, gdiContent)

	_, err := ParseGDI(gdiPath)
	if err == nil {
		t.Error("expected error for invalid start LBA, got nil")
	}
	if err != nil && !contains(err.Error(), "start LBA") {
		t.Errorf("expected 'start LBA' error, got: %v", err)
	}
}

func TestParseGDI_InvalidType(t *testing.T) {
	tmpDir := t.TempDir()

	track1 := filepath.Join(tmpDir, "track1.bin")
	createTestFile(t, track1)

	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `1
1 0 invalid 2352 track1.bin 0
`
	writeTestFile(t, gdiPath, gdiContent)

	_, err := ParseGDI(gdiPath)
	if err == nil {
		t.Error("expected error for invalid type, got nil")
	}
	if err != nil && !contains(err.Error(), "type") {
		t.Errorf("expected 'type' error, got: %v", err)
	}
}

func TestParseGDI_InvalidBytesPerSector(t *testing.T) {
	tmpDir := t.TempDir()

	track1 := filepath.Join(tmpDir, "track1.bin")
	createTestFile(t, track1)

	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `1
1 0 4 invalid track1.bin 0
`
	writeTestFile(t, gdiPath, gdiContent)

	_, err := ParseGDI(gdiPath)
	if err == nil {
		t.Error("expected error for invalid bytes per sector, got nil")
	}
	if err != nil && !contains(err.Error(), "bytes per sector") {
		t.Errorf("expected 'bytes per sector' error, got: %v", err)
	}
}

func TestParseGDI_InvalidFlags(t *testing.T) {
	tmpDir := t.TempDir()

	track1 := filepath.Join(tmpDir, "track1.bin")
	createTestFile(t, track1)

	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `1
1 0 4 2352 track1.bin invalid
`
	writeTestFile(t, gdiPath, gdiContent)

	_, err := ParseGDI(gdiPath)
	if err == nil {
		t.Error("expected error for invalid flags, got nil")
	}
	if err != nil && !contains(err.Error(), "flags") {
		t.Errorf("expected 'flags' error, got: %v", err)
	}
}

func TestParseGDI_EmptyLines(t *testing.T) {
	tmpDir := t.TempDir()

	track1 := filepath.Join(tmpDir, "track1.bin")
	track2 := filepath.Join(tmpDir, "track2.bin")
	createTestFile(t, track1)
	createTestFile(t, track2)

	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `2

1 0 4 2352 track1.bin 0

2 450 0 2352 track2.bin 0

`
	writeTestFile(t, gdiPath, gdiContent)

	metadata, err := ParseGDI(gdiPath)
	if err != nil {
		t.Fatalf("ParseGDI failed: %v", err)
	}

	if len(metadata.Tracks) != 2 {
		t.Errorf("expected 2 tracks, got %d", len(metadata.Tracks))
	}
}

func TestParseGDI_WhitespaceOnlyLines(t *testing.T) {
	tmpDir := t.TempDir()

	track1 := filepath.Join(tmpDir, "track1.bin")
	track2 := filepath.Join(tmpDir, "track2.bin")
	createTestFile(t, track1)
	createTestFile(t, track2)

	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `2
   
1 0 4 2352 track1.bin 0
   
2 450 0 2352 track2.bin 0
   
`
	writeTestFile(t, gdiPath, gdiContent)

	metadata, err := ParseGDI(gdiPath)
	if err != nil {
		t.Fatalf("ParseGDI failed: %v", err)
	}

	if len(metadata.Tracks) != 2 {
		t.Errorf("expected 2 tracks, got %d", len(metadata.Tracks))
	}
}

func TestParseGDI_MultipleSpacesBetweenFields(t *testing.T) {
	tmpDir := t.TempDir()

	track1 := filepath.Join(tmpDir, "track1.bin")
	createTestFile(t, track1)

	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `1
1     0    4    2352    track1.bin    0
`
	writeTestFile(t, gdiPath, gdiContent)

	metadata, err := ParseGDI(gdiPath)
	if err != nil {
		t.Fatalf("ParseGDI failed: %v", err)
	}

	if len(metadata.Tracks) != 1 {
		t.Fatalf("expected 1 track, got %d", len(metadata.Tracks))
	}

	track := metadata.Tracks[0]
	if track.Number != 1 || track.StartLBA != 0 || track.Type != 4 {
		t.Errorf("track parsing failed with multiple spaces")
	}
}

func TestParseGDI_TabsBetweenFields(t *testing.T) {
	tmpDir := t.TempDir()

	track1 := filepath.Join(tmpDir, "track1.bin")
	createTestFile(t, track1)

	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := "1\n1\t0\t4\t2352\ttrack1.bin\t0\n"
	writeTestFile(t, gdiPath, gdiContent)

	metadata, err := ParseGDI(gdiPath)
	if err != nil {
		t.Fatalf("ParseGDI failed: %v", err)
	}

	if len(metadata.Tracks) != 1 {
		t.Fatalf("expected 1 track, got %d", len(metadata.Tracks))
	}

	track := metadata.Tracks[0]
	if track.Number != 1 || track.StartLBA != 0 || track.Type != 4 {
		t.Errorf("track parsing failed with tabs")
	}
}

func TestParseGDI_QuotedFilenameWithTabs(t *testing.T) {
	tmpDir := t.TempDir()

	trackFile := filepath.Join(tmpDir, "track\twith\ttabs.bin")
	createTestFile(t, trackFile)

	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := "1\n1 0 4 2352 \"track\twith\ttabs.bin\" 0\n"
	writeTestFile(t, gdiPath, gdiContent)

	metadata, err := ParseGDI(gdiPath)
	if err != nil {
		t.Fatalf("ParseGDI failed: %v", err)
	}

	track := metadata.Tracks[0]
	expectedFilename := "track\twith\ttabs.bin"
	if track.Filename != expectedFilename {
		t.Errorf("expected filename '%s', got '%s'", expectedFilename, track.Filename)
	}
}

func TestParseGDI_SingleTrack(t *testing.T) {
	tmpDir := t.TempDir()

	track1 := filepath.Join(tmpDir, "track1.bin")
	createTestFile(t, track1)

	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `1
1 0 4 2352 track1.bin 0
`
	writeTestFile(t, gdiPath, gdiContent)

	metadata, err := ParseGDI(gdiPath)
	if err != nil {
		t.Fatalf("ParseGDI failed: %v", err)
	}

	if metadata.TrackCount != 1 {
		t.Errorf("expected track count 1, got %d", metadata.TrackCount)
	}

	if len(metadata.Tracks) != 1 {
		t.Fatalf("expected 1 track, got %d", len(metadata.Tracks))
	}
}

func TestParseGDI_CookedSectors(t *testing.T) {
	tmpDir := t.TempDir()

	track1 := filepath.Join(tmpDir, "track1.bin")
	createTestFile(t, track1)

	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `1
1 0 4 2048 track1.bin 0
`
	writeTestFile(t, gdiPath, gdiContent)

	metadata, err := ParseGDI(gdiPath)
	if err != nil {
		t.Fatalf("ParseGDI failed: %v", err)
	}

	track := metadata.Tracks[0]
	if track.BytesPerSector != 2048 {
		t.Errorf("expected bytes per sector 2048 (cooked), got %d", track.BytesPerSector)
	}
}

func TestParseGDI_QuotedFilenameAtEnd(t *testing.T) {
	tmpDir := t.TempDir()

	trackFile := filepath.Join(tmpDir, "filename with spaces.bin")
	createTestFile(t, trackFile)

	gdiPath := filepath.Join(tmpDir, "test.gdi")
	gdiContent := `1
1 0 4 2352 "filename with spaces.bin" 0
`
	writeTestFile(t, gdiPath, gdiContent)

	metadata, err := ParseGDI(gdiPath)
	if err != nil {
		t.Fatalf("ParseGDI failed: %v", err)
	}

	track := metadata.Tracks[0]
	if track.Filename != "filename with spaces.bin" {
		t.Errorf("expected filename 'filename with spaces.bin', got '%s'", track.Filename)
	}
}

// Helper functions

func createTestFile(t *testing.T, path string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("failed to create test file %s: %v", path, err)
	}
	file.Close()
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	err := os.WriteFile(path, []byte(content), 0644)
	if err != nil {
		t.Fatalf("failed to write test file %s: %v", path, err)
	}
}

func contains(s, substr string) bool {
	return strings.Contains(s, substr)
}
