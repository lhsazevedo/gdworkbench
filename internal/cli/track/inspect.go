package track

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/lhsazevedo/gdworkbench/internal/cdrom"
	"github.com/lhsazevedo/gdworkbench/internal/gdrom"
	"github.com/lhsazevedo/gdworkbench/internal/isofs"
	"github.com/lhsazevedo/gdworkbench/internal/logger"
	"github.com/urfave/cli/v3"
)

func InspectCommand() *cli.Command {
	return &cli.Command{
		Name:      "inspect",
		Usage:     "Dump ISO 9660 structures of a data track as a JSON report",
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
				Usage:   "Output file path (default: stdout)",
			},
			&cli.StringFlag{
				Name:  "log-level",
				Usage: "Set log level for developer logs (off, error, warn, info, debug, trace)",
				Value: "off",
			},
		},
		Action: inspectAction,
	}
}

func inspectAction(ctx context.Context, cmd *cli.Command) error {
	track := cmd.StringArg("track")
	if track == "" {
		cli.ShowSubcommandHelpAndExit(cmd, 1)
	}

	trackFile, err := os.Open(track)
	if err != nil {
		return cli.Exit(fmt.Sprintf("failed to open track file: %v", err), 1)
	}
	defer trackFile.Close()

	// Configure logging.
	logLevel := parseLogLevel(cmd.String("log-level"))
	logger.Set(logger.New(false, logLevel))

	// Create a Mode 1 view starting at the first data sector of the
	// high-density track (FAD 45150, after the 150-sector lead-in).
	mode1View, err := cdrom.CreateMode1View(trackFile, uint32(gdrom.HighDensityDataStartFAD))
	if err != nil {
		return cli.Exit(fmt.Sprintf("failed to create mode 1 view: %v", err), 1)
	}

	report, err := isofs.Inspect(mode1View, gdrom.HighDensityDataStartFAD)
	if err != nil {
		return cli.Exit(fmt.Sprintf("failed to inspect track: %v", err), 1)
	}

	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return cli.Exit(fmt.Sprintf("failed to marshal report: %v", err), 1)
	}

	outputPath := cmd.String("output")
	if outputPath == "" || outputPath == "-" {
		fmt.Println(string(data))
	} else {
		if err := os.WriteFile(outputPath, data, 0644); err != nil {
			return cli.Exit(fmt.Sprintf("failed to write output file: %v", err), 1)
		}
		fmt.Printf("Report written to %s\n", outputPath)
	}

	return nil
}
