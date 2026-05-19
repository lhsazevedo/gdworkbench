package track

import (
	"context"
	"fmt"
	"os"

	"github.com/lhsazevedo/gdworkbench/internal/cdrom"
	"github.com/lhsazevedo/gdworkbench/internal/gdrom"
	"github.com/lhsazevedo/gdworkbench/internal/isofs"
	"github.com/lhsazevedo/gdworkbench/internal/logger"
	"github.com/urfave/cli/v3"
)

func ExtractCommand() *cli.Command {
	return &cli.Command{
		Name:      "extract",
		Usage:     "Extract ISO 9660 filesystem from a raw HD data track (.bin, 2352 bytes/sector)",
		ArgsUsage: "<track.bin>",
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:      "track",
				UsageText: "Raw binary track file (.bin)",
			},
		},
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "output",
				Aliases: []string{"o"},
				Usage:   "Output directory path",
				Value:   "extracted",
			},
			&cli.BoolFlag{
				Name:    "verbose",
				Aliases: []string{"v"},
				Usage:   "Show detailed extraction progress",
			},
			&cli.StringFlag{
				Name:   "log-level",
				Usage:  "Set log level for developer logs (off, error, warn, info, debug, trace)",
				Value:  "off",
				Hidden: true,
			},
			&cli.IntFlag{
				Name:  "base-fad",
				Usage: "FAD where ISO system area sector 0 is located in this track file",
				Value: gdrom.HighDensityDataStartFAD,
			},
			&cli.IntFlag{
				Name:  "lba-to-fad-offset",
				Usage: "LBA to FAD conversion offset used when resolving ISO extents (default 150)",
				Value: gdrom.LeadInSectors,
			},
		},
		Action: extractAction,
	}
}

func extractAction(ctx context.Context, cmd *cli.Command) error {
	track := cmd.StringArg("track")
	if track == "" {
		cli.ShowSubcommandHelpAndExit(cmd, 1)
	}

	if _, err := os.Stat(cmd.String("output")); err == nil {
		return cli.Exit("output directory already exists", 1)
	}

	err := os.MkdirAll(cmd.String("output"), 0755)
	if err != nil {
		return cli.Exit(fmt.Sprintf("failed to create output directory: %v", err), 1)
	}

	// TODO: This assumes pattern 1 (only one track)
	trackFile, err := os.Open(track)
	if err != nil {
		return cli.Exit(fmt.Sprintf("failed to open track file: %v", err), 1)
	}
	defer trackFile.Close()

	baseFAD := int32(cmd.Int("base-fad"))
	lbaToFadOffset := int32(cmd.Int("lba-to-fad-offset"))

	// Create a Mode 1 view with a configurable LBA->FAD mapping.
	// This allows extracting non-standard dumps where ISO LBAs are still GD-like
	// but sectors were written at a different absolute FAD.
	// TODO: This assumes mode 1
	mode1View, err := cdrom.CreateMode1ViewWithLBAToFADOffset(trackFile, uint32(baseFAD), lbaToFadOffset)
	if err != nil {
		return cli.Exit(fmt.Sprintf("failed to create mode 1 view: %v", err), 1)
	}

	// Parse log level
	logLevel := parseLogLevel(cmd.String("log-level"))

	// Configure the package logger
	logger.Set(logger.New(cmd.Bool("verbose"), logLevel))

	// Extract the ISO9660 filesystem starting at the requested system-area FAD.
	err = isofs.Extract(mode1View, cmd.String("output"), baseFAD)
	if err != nil {
		return cli.Exit(fmt.Sprintf("failed to extract ISOFS: %v", err), 1)
	}

	fmt.Println("Track extracted successfully")

	return nil
}

// parseLogLevel converts a string log level to logger.LogLevel
func parseLogLevel(level string) logger.LogLevel {
	switch level {
	case "error":
		return logger.LogLevelError
	case "warn":
		return logger.LogLevelWarn
	case "info":
		return logger.LogLevelInfo
	case "debug":
		return logger.LogLevelDebug
	case "trace":
		return logger.LogLevelTrace
	default:
		return logger.LogLevelOff
	}
}
