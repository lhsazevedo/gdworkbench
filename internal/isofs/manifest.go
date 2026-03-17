package isofs

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

const pvdTimeLayout = "2006-01-02T15:04:05Z07:00"

// ManifestPVD holds the Primary Volume Descriptor fields that are needed to
// reconstruct the PVD during a build. All string fields are stored trimmed
// (no space-padding); Build will re-pad them to the correct fixed widths.
// Timestamp fields are ISO 8601 with UTC offset, e.g. "1999-11-24T22:54:20+09:00".
// An empty string means the date is unset (zero on disc).
type ManifestPVD struct {
	SystemIdentifier      string `json:"systemIdentifier"`
	VolumeIdentifier      string `json:"volumeIdentifier"`
	VolumeSetIdentifier   string `json:"volumeSetIdentifier"`
	PublisherIdentifier   string `json:"publisherIdentifier"`
	PreparerIdentifier    string `json:"preparerIdentifier"`
	ApplicationIdentifier string `json:"applicationIdentifier"`
	CopyrightFile         string `json:"copyrightFile"`
	AbstractFile          string `json:"abstractFile"`
	BibliographicFile     string `json:"bibliographicFile"`

	// Recording date used for all directory entry creation timestamps.
	// On real GD-ROMs every entry shares the same mastering timestamp.
	Creation     string `json:"creation"`
	Modification string `json:"modification"`
	Expiration   string `json:"expiration"`
	Effective    string `json:"effective"`
}

// Manifest is the top-level structure written to manifest.json alongside
// IP.BIN and the root/ directory during extraction.
// Additional sections (e.g. file placement hints) may be added in the future.
type Manifest struct {
	PVD ManifestPVD `json:"pvd"`
}

// NewManifest returns an empty, initialised Manifest.
func NewManifest() *Manifest {
	return &Manifest{}
}

// WriteManifest serialises m to a pretty-printed JSON file at path.
func WriteManifest(path string, m *Manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("manifest: marshal: %w", err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("manifest: write %s: %w", path, err)
	}
	return nil
}

// ReadManifest deserialises a manifest from the JSON file at path.
// Returns (nil, nil) when the file does not exist so callers can treat a
// missing manifest as "no metadata" without failing.
func ReadManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("manifest: read %s: %w", path, err)
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("manifest: parse %s: %w", path, err)
	}
	return &m, nil
}

// FormatPVDTime formats a time.Time into a manifest timestamp string.
// Returns "" for a zero time.
func FormatPVDTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(pvdTimeLayout)
}

// ParsePVDTime parses a manifest timestamp string into a time.Time.
// Returns a zero time if s is empty.
func ParsePVDTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, nil
	}
	return time.Parse(pvdTimeLayout, s)
}
