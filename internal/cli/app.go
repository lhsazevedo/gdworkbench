package cli

import (
	"github.com/lhsazevedo/gdworkbench/internal/cli/track"
	"github.com/urfave/cli/v3"
)

// NewApp creates and configures the CLI application
func NewApp() *cli.Command {

	cli.RootCommandHelpTemplate = `{{template "helpNameTemplate" .}}

Usage: {{if .UsageText}}{{wrap .UsageText 3}}{{else}}{{.FullName}} {{if .VisibleFlags}}[global options]{{end}}{{if .VisibleCommands}} [command [command options]]{{end}}{{if .ArgsUsage}} {{.ArgsUsage}}{{else}}{{if .Arguments}} [arguments...]{{end}}{{end}}{{end}}{{if .Description}}

Description:
   {{template "descriptionTemplate" .}}{{end}}{{if .VisibleCommands}}

Commands:{{template "visibleCommandCategoryTemplate" .}}{{end}}{{if .VisibleFlagCategories}}

Global Options:{{template "visibleFlagCategoryTemplate" .}}{{else if .VisibleFlags}}

Global Options:{{template "visibleFlagTemplate" .}}{{end}}{{if .Copyright}}

Copyright:
   {{template "copyrightTemplate" .}}{{end}}
`

	cli.SubcommandHelpTemplate = `Usage: {{if .UsageText}}{{wrap .UsageText 3}}{{else}}{{.FullName}}{{if .VisibleCommands}} [command [command options]]{{end}}{{if .ArgsUsage}} {{.ArgsUsage}}{{else}}{{if .Arguments}} {{range .Arguments}}<{{.Name}}> {{end}}{{end}}{{end}}{{end}}{{if .Category}}

Category:
	{{.Category}}{{end}}{{if .Description}}

{{template "descriptionTemplate" .}}{{end}}{{if .VisibleCommands}}

Commands:{{template "visibleCommandTemplate" .}}{{end}}{{if .Arguments}}

Arguments:{{range .Arguments}}
	{{.Name}}	{{.Usage}}{{end}}{{end}}{{if .VisibleFlagCategories}}

Options:{{template "visibleFlagCategoryTemplate" .}}{{else if .VisibleFlags}}

Options:{{template "visibleFlagTemplate" .}}{{end}}
`

	cli.CommandHelpTemplate = cli.SubcommandHelpTemplate

	app := &cli.Command{
		Name:  "gdworkbench",
		Usage: "Explore, extract, and rebuild Dreamcast GD-ROM images",
		Authors: []any{
			"lhsazevedo",
		},
		Version: Version,
		Commands: []*cli.Command{
			track.Command(),
			//ExtractCommand(),
			// ListCommand(),
			// ParseCommand(),
			// PatchCommand(),
			// DiffCommand(),
		},
	}

	return app
}
