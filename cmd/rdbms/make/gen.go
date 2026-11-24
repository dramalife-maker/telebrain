package makecmd

import (
	"bytes"
	"fmt"
	"go/format"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"pkg/migration"
)

// registerVersion appends the entry of template just before the closing brace of the version list.
func (generator Generator) registerVersion(template migration.Template, depends []int64) error {
	dependencies := make([]string, 0, len(depends))
	for _, dependency := range depends {
		dependencies = append(dependencies, strconv.FormatInt(dependency, 10))
	}
	entry := fmt.Sprintf("\t{ID: %s, Func: &%s.%s{}, DependsOn: []int64{%s}},\n",
		template.Data().Timestamp, template.Data().Package, template.StructName(), strings.Join(dependencies, ", "))

	content, err := os.ReadFile(generator.VersionFile)
	if err != nil {
		return fmt.Errorf("read %s: %w", generator.VersionFile, err)
	}
	closing := bytes.LastIndex(content, []byte("}"))
	if closing == -1 {
		return io.ErrUnexpectedEOF
	}
	updated := append(append(append([]byte{}, content[:closing]...), entry...), content[closing:]...)
	formatted, err := format.Source(updated)
	if err != nil {
		return fmt.Errorf("format %s: %w", generator.VersionFile, err)
	}
	return os.WriteFile(generator.VersionFile, formatted, 0o644)
}

var versionIDPattern = regexp.MustCompile(`ID:\s*(\d+)`)

// nextTimestamp returns the current Unix time, or one more than the highest ID already registered when that is not smaller.
func (generator Generator) nextTimestamp() (int64, error) {
	stamp := generator.Now().Unix()
	content, err := os.ReadFile(generator.VersionFile)
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", generator.VersionFile, err)
	}
	for _, match := range versionIDPattern.FindAllSubmatch(content, -1) {
		id, err := strconv.ParseInt(string(match[1]), 10, 64)
		if err == nil && id >= stamp {
			stamp = id + 1
		}
	}
	return stamp, nil
}
