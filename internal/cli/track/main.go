package track

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:  "track",
		Usage: "Low-level operations on individual track binary files",
		Commands: []*cli.Command{
			ExtractCommand(),
			InspectCommand(),
			BuildCommand(),
		},
	}
}
