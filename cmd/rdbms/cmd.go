// Package rdbmscmd groups the database maintenance commands.
package rdbmscmd

import (
	makecmd "telebrain/cmd/rdbms/make"
	"telebrain/cmd/rdbms/migrate"

	"github.com/spf13/cobra"
)

// Command is the `rdbms` command; without a subcommand it prints its help.
var Command = &cobra.Command{
	Use:   "rdbms",
	Short: "database maintenance",
	RunE: func(command *cobra.Command, _ []string) error {
		return command.Help()
	},
}

func init() {
	Command.AddCommand(makecmd.Command)
	Command.AddCommand(migrate.Command)
}
