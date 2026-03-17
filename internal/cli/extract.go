package cli

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
)

func ExtractCommand() *cli.Command {
	return &cli.Command{
		Name:        "extract",
		Usage:       "Show GD-ROM disc layout from a .gdi descriptor",
		Description: "Full extraction is not yet implemented. Use 'gdworkbench track extract <track.bin>' to extract files from the HD data track.",
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:      "gd",
				UsageText: "GD-ROM disc descriptor file (.gdi or .cue)",
			},
		},
		Action: extractAction,
	}
}

func extractAction(ctx context.Context, cmd *cli.Command) error {
	fmt.Println()
	fmt.Println("NOTE: Only High Density Pattern I is currently supported.")
	fmt.Println("      Use 'gdworkbench track extract <track.bin>' to extract files from the HD data track.")

	return nil
}
