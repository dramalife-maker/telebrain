// Command telebrain is the Go implementation of the telebrain assistant.
package main

import (
	"context"
	_ "embed" // the CHANGELOG file is embedded as a string
	"fmt"
	"os"
	_ "time/tzdata" // IANA zone data for hosts without a system zone database

	rdbmscmd "telebrain/cmd/rdbms"
	releasecmd "telebrain/cmd/release"
	servercmd "telebrain/cmd/server"
	"telebrain/environment"

	"github.com/spf13/cobra"
	"github.com/wailsapp/wails/v3/pkg/updater"
)

// compileVersion is injected with -ldflags "-X main.compileVersion=...".
var compileVersion string

//go:embed CHANGELOG.md
var changelog string

var root = &cobra.Command{
	Use:           "telebrain [--console] [db]",
	Short:         "telebrain assistant; without a subcommand it runs the server in the foreground",
	Version:       compileVersion,
	Args:          cobra.MaximumNArgs(1),
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRunE: func(*cobra.Command, []string) error {
		environment.SetCompileVersion(compileVersion)
		environment.SetChangelog(changelog)
		return nil
	},
	RunE: servercmd.Run,
}

func init() {
	// An empty MousetrapHelpText turns off cobra's notice-and-exit for a process that Explorer started; the tray build
	// must start from a double-click.
	cobra.MousetrapHelpText = ""
	root.PersistentFlags().Bool("console", false, "run in the foreground (always the case in this implementation)")
	root.PersistentFlags().Bool("tray", false, "run as a Windows system tray resident app")
	root.AddCommand(servercmd.Command)
	root.AddCommand(rdbmscmd.Command)
	root.AddCommand(releasecmd.Command)
}

// execute runs the command line and hands report the error it ends with.
func execute(arguments []string, report func(arguments []string, err error)) error {
	root.SetArgs(arguments)
	err := root.ExecuteContext(context.Background())
	if err != nil {
		report(arguments, err)
	}
	return err
}

func main() {
	// The updater starts this executable again as the helper that replaces it; the helper never returns from here. It
	// must come before the command line, the logs, the database, the port and the single instance.
	updater.HandleHelperMode()
	if err := execute(os.Args[1:], servercmd.ReportExit); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
