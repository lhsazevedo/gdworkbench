package track

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/lhsazevedo/gdworkbench/internal/isofs"
	"github.com/lhsazevedo/gdworkbench/internal/logger"
	"github.com/urfave/cli/v3"
)

// BuildCommand creates the build command
func BuildCommand() *cli.Command {
	return &cli.Command{
		Name:  "build",
		Usage: "Build an high-density data track from a directory and an optional manifest",
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:      "dir",
				UsageText: "Input directory path",
			},
		},
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "output",
				Aliases: []string{"o"},
				Usage:   "Output high-density data track file path",
				Value:   "output.bin",
			},
			&cli.StringFlag{
				Name:    "manifest",
				Aliases: []string{"m"},
				Usage:   "Manifest file path (default: <input-directory>/manifest.json)",
			},
			&cli.BoolFlag{
				Name:    "verbose",
				Aliases: []string{"v"},
				Usage:   "Show detailed build progress",
			},
			&cli.StringFlag{
				Name:   "log-level",
				Usage:  "Set log level for developer logs (off, error, warn, info, debug, trace)",
				Value:  "off",
				Hidden: true,
			},
		},
		Action: buildAction,
	}
}

func buildAction(ctx context.Context, cmd *cli.Command) error {
	inputDir := cmd.StringArg("dir")
	if inputDir == "" {
		cli.ShowSubcommandHelpAndExit(cmd, 1)
	}

	logLevel := parseLogLevel(cmd.String("log-level"))
	logger.Set(logger.New(cmd.Bool("verbose"), logLevel))

	output := cmd.String("output")

	// Determine manifest path: explicit flag, or default alongside IP.BIN.
	manifestPath := cmd.String("manifest")
	if manifestPath == "" {
		manifestPath = filepath.Join(inputDir, "manifest.json")
	}

	manifest, err := isofs.ReadManifest(manifestPath)
	if err != nil {
		return fmt.Errorf("failed to read manifest: %w", err)
	}
	if manifest != nil {
		logger.Info("Loaded manifest from %s", manifestPath)
	} else {
		logger.Info("No manifest found — recording date will be set to current time")
	}

	logger.Info("Building high-density data track from %s to %s", inputDir, output)

	return isofs.Build(inputDir, output, manifest)
}
