package migrate

import (
	"context"
	"fmt"
	"time"

	"pkg/rdbms"

	"github.com/spf13/cobra"
)

const commandTimeout = time.Minute

// Command migrates the database at the given path.
var Command = &cobra.Command{
	Use:   "migrate <db>",
	Short: "migrate the database",
	Args:  cobra.ExactArgs(1),
	RunE: func(command *cobra.Command, arguments []string) error {
		parent := command.Context()
		if parent == nil {
			parent = context.Background()
		}
		ctx, cancel := context.WithTimeout(parent, commandTimeout)
		defer cancel()

		db, err := rdbms.Open(ctx, arguments[0])
		if err != nil {
			return err
		}
		defer func() { _ = rdbms.Close(db) }()
		if err := Run(ctx, db, command.OutOrStdout()); err != nil {
			return fmt.Errorf("migrate %s: %w", arguments[0], err)
		}
		return nil
	},
}
