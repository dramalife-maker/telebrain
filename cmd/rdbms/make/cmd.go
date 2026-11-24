// Package makecmd implements `rdbms make`, which scaffolds migration and seeder files.
package makecmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"pkg/migration"

	"github.com/spf13/cobra"
)

const (
	defaultFolder      = "./cmd/rdbms/migrate/files"
	defaultVersionFile = "./cmd/rdbms/migrate/version.go"
	defaultPackage     = "files"

	actionFlag = "action"
	dependFlag = "depends"
)

var (
	prefixes = [...]string{"create_", "update_"}
	suffixes = [...]string{"_table", "_event", "_index", "_procedure", "_partition", "_mview", "_view"}
)

// Command creates new migration files and registers them in the version list.
var Command = &cobra.Command{
	Use:     "make [-a migrate|seeder] [-d depends] [name...]",
	Short:   "create a new migration file",
	Example: "make -a migrate create_{table_name}_table\nmake -a seeder update_{table_name}_table",
	RunE: func(command *cobra.Command, names []string) error {
		action, err := command.Flags().GetString(actionFlag)
		if err != nil {
			return fmt.Errorf("read --%s: %w", actionFlag, err)
		}
		depends, err := command.Flags().GetInt64Slice(dependFlag)
		if err != nil {
			return fmt.Errorf("read --%s: %w", dependFlag, err)
		}
		generator := Generator{Folder: defaultFolder, VersionFile: defaultVersionFile, Package: defaultPackage, Now: time.Now}
		return generator.Generate(action, depends, names)
	},
}

func init() {
	Command.Flags().StringP(actionFlag, "a", migration.MigrateTemplate, "what action to perform. Available actions: migrate, seeder")
	Command.Flags().Int64SliceP(dependFlag, "d", nil, "what the migration depends on")
}

// Generator creates migration files in Folder and appends them to VersionFile.
type Generator struct {
	Folder      string
	VersionFile string
	// Package is the package name of the generated files.
	Package string
	Now     func() time.Time
}

// Generate creates one file per name with a unique timestamp and registers it, collecting every failure.
func (generator Generator) Generate(action string, depends []int64, names []string) error {
	var failures []error
	for _, name := range names {
		stamp, err := generator.nextTimestamp()
		if err != nil {
			failures = append(failures, fmt.Errorf("create '%s' timestamp: %w", name, err))
			continue
		}

		data := migration.TemplateData{
			Package:     generator.Package,
			Timestamp:   strconv.FormatInt(stamp, 10),
			Description: name,
			TableName:   getTableName(name),
		}
		template, err := migration.NewTemplate(action, data)
		if err != nil {
			failures = append(failures, fmt.Errorf("create '%s' template: %w", name, err))
			continue
		}
		if err := template.CreateFile(generator.Folder); err != nil {
			failures = append(failures, fmt.Errorf("create '%s' file: %w", name, err))
			continue
		}
		if err := generator.registerVersion(*template, depends); err != nil {
			failures = append(failures, fmt.Errorf("register '%s' version: %w", name, err))
		}
	}
	return errors.Join(failures...)
}

// getTableName strips the create_/update_ prefix and the _table-like suffix from a migration name.
func getTableName(name string) string {
	for _, prefix := range prefixes {
		name = strings.TrimPrefix(name, prefix)
	}
	for _, suffix := range suffixes {
		name = strings.TrimSuffix(name, suffix)
	}
	return name
}
