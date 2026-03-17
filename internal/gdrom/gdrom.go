package gdrom

// GD-ROM Layout Constants
//
// Track 3 (the high-density data track) geometry:
//
//	|-- lead-in (150) --|--------- data (504000) ---------|-- lead-out (150) --|
//	FAD 45000         45150                             549150              549300
//	LBA               45000
//
// Standard GD-ROM dumps skip the lead-in but include the lead-out, so a
// typical track 3 dump file is 504150 sectors (= HighDensityDataSectors +
// LeadOutSectors). The dump file therefore begins at FAD 45150
// (HighDensityDataStartFAD) and ends at FAD 549299 (inclusive).
//
// The ISO 9660 filesystem uses LBA addresses that start at 45000 (the data
// area start). FAD = LBA + LeadInSectors.
const (
	LeadInSectors = 150

	LeadOutSectors = 150

	HighDensityAreaStartFAD = 45000

	HighDensityTrackTotalSectors = 504300

	HighDensityDataTrackStartLBA = 45000

	HighDensityDataSectors = HighDensityTrackTotalSectors - LeadInSectors - LeadOutSectors

	HighDensityDataStartFAD = HighDensityAreaStartFAD + LeadInSectors

	HighDensityDataEndFAD = HighDensityDataStartFAD + HighDensityDataSectors
)

type TrackType uint8

const (
	TrackTypeData TrackType = iota
	TrackTypeAudio
	TrackTypeVideo
	TrackTypeOther
)

type TrackFlags uint8
