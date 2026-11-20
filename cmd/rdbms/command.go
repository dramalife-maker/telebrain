package rdbmscmd

import (
	"context"
	"fmt"
	"time"

	"pkg/rdbms"

	"github.com/spf13/cobra"
)

const migrateTimeout = time.Minute

// Command groups the database maintenance subcommands.
var Command = &cobra.Command{
	Use:   "rdbms",
	Short: "database maintenance",
}

func init() {
	Command.AddCommand(&cobra.Command{
		Use:   "migrate <db>",
		Short: "create or upgrade the SQLite schema of <db>",
		Args:  cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, arguments []string) error {
			ctx, cancel := context.WithTimeout(command.Context(), migrateTimeout)
			defer cancel()
			db, err := rdbms.Open(ctx, arguments[0])
			if err != nil {
				return err
			}
			defer func() { _ = rdbms.Close(db) }()
			if err := Migrate(ctx, db); err != nil {
				return fmt.Errorf("migrate %s: %w", arguments[0], err)
			}
			return nil
		},
	})
}
