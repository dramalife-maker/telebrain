// Command telebrain is the Go implementation of the telebrain assistant.
package main

import (
	"context"
	_ "embed" // the CHANGELOG file is embedded as a string
	"fmt"
	"os"
	_ "time/tzdata" // IANA zone data for hosts without a system zone database

	rdbmscmd "telebrain/cmd/rdbms"
	servercmd "telebrain/cmd/server"
	"telebrain/environment"

	"github.com/spf13/cobra"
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
	root.PersistentFlags().Bool("console", false, "run in the foreground (always the case in this implementation)")
	root.PersistentFlags().Bool("tray", false, "run as a Windows system tray resident app")
	root.AddCommand(servercmd.Command)
	root.AddCommand(rdbmscmd.Command)
}

func main() {
	if err := root.ExecuteContext(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
