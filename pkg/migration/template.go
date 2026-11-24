// Package migration renders the migration and seeder source files created by `rdbms make`.
package migration

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"
)

//go:embed tmpl/*.tmpl
var templateFS embed.FS

// TemplateType selects the kind of file to render.
type TemplateType = string

// Template types.
const (
	MigrateTemplate TemplateType = "migrate"
	SeederTemplate  TemplateType = "seeder"
)

// TemplateData is what the templates are rendered with.
type TemplateData struct {
	Package     string
	TableName   string
	Timestamp   string
	Description string
}

// Template is a rendered-on-demand migration or seeder file.
type Template struct {
	structName string
	data       TemplateData
	parsed     *template.Template
}

// NewTemplate prepares the template of kind for data.
func NewTemplate(kind TemplateType, data TemplateData) (*Template, error) {
	var path string
	switch kind {
	case MigrateTemplate:
		path = "tmpl/migrate.tmpl"
	case SeederTemplate:
		path = "tmpl/seeder.tmpl"
	default:
		return nil, fmt.Errorf("unknown template type: %s", kind)
	}
	parsed, err := template.ParseFS(templateFS, path)
	if err != nil {
		return nil, fmt.Errorf("parse template %s: %w", path, err)
	}
	return &Template{structName: strings.ToUpper(kind[:1]) + kind[1:] + data.Timestamp, data: data, parsed: parsed}, nil
}

// Data returns the template data.
func (tmpl Template) Data() TemplateData { return tmpl.data }

// StructName is the Go type name the file declares.
func (tmpl Template) StructName() string { return tmpl.structName }

// Filename is <timestamp>_<description>.go.
func (tmpl Template) Filename() string {
	return fmt.Sprintf("%s_%s.go", tmpl.data.Timestamp, tmpl.data.Description)
}

// CreateFile renders the file into folder; an existing file is never overwritten.
func (tmpl *Template) CreateFile(folder string) error {
	path := filepath.Join(folder, tmpl.Filename())
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	defer file.Close()
	if err := tmpl.parsed.Execute(file, tmpl.data); err != nil {
		return fmt.Errorf("render %s: %w", path, err)
	}
	return nil
}
