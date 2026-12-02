package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	domain "telebrain/domain/modelcatalog"
)

// parseCodexModels reads the output of "codex debug models": a JSON object whose "models" list holds objects with a
// "slug" and a "display_name". A model whose "visibility" is "hide" is not offered by codex and is left out. A model
// without a slug is skipped; a label that is missing is the slug.
func parseCodexModels(stdout string) ([]domain.CLIModel, error) {
	var output struct {
		Models []struct {
			Slug        string `json:"slug"`
			DisplayName string `json:"display_name"`
			Visibility  string `json:"visibility"`
		} `json:"models"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &output); err != nil {
		return nil, fmt.Errorf("decode codex models: %w", err)
	}
	if output.Models == nil {
		return nil, errors.New("codex models: no models list")
	}
	var models []domain.CLIModel
	for _, item := range output.Models {
		if item.Visibility == "hide" {
			continue
		}
		models = appendModel(models, item.Slug, item.DisplayName)
	}
	return models, nil
}

// cursorMarker is the "(current)" or "(default)" annotation Cursor appends to the label of a model.
var cursorMarker = regexp.MustCompile(`\s*\((?:current|default)(?:\s*,\s*(?:current|default))*\)\s*$`)

// parseCursorModels reads the output of "agent --list-models": one "id - label" line per model. A line that is not of
// that form, such as the heading and the closing tip, is skipped; the marker of the current model is not part of its
// label.
func parseCursorModels(stdout string) ([]domain.CLIModel, error) {
	var models []domain.CLIModel
	for _, line := range lines(stdout) {
		id, label, isModel := strings.Cut(line, " - ")
		id = strings.TrimSpace(id)
		if !isModel || id == "" || strings.ContainsAny(id, " \t") {
			continue
		}
		models = appendModel(models, id, cursorMarker.ReplaceAllString(strings.TrimSpace(label), ""))
	}
	return models, nil
}

// parseAgyModels reads the output of "agy models": one "id<TAB>label" line per model after a "Fetching" line. A line
// without a tab is skipped; a line with a tab whose id is empty or holds white space makes the output unreadable.
func parseAgyModels(stdout string) ([]domain.CLIModel, error) {
	var models []domain.CLIModel
	for _, line := range lines(stdout) {
		id, label, isModel := strings.Cut(line, "\t")
		if !isModel {
			continue
		}
		id = strings.TrimSpace(id)
		if id == "" || strings.ContainsAny(id, " ") {
			return nil, errors.New("agy models: a line has no usable model id")
		}
		models = appendModel(models, id, strings.TrimSpace(label))
	}
	return models, nil
}

// lines are the lines of text that are not blank, without a line ending or spaces around them; a tab stays, it
// separates the columns.
func lines(text string) []string {
	var found []string
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.Trim(line, " \r"); strings.TrimSpace(line) != "" {
			found = append(found, line)
		}
	}
	return found
}

// appendModel adds a model unless its id is blank or listed already; a blank label is the id.
func appendModel(models []domain.CLIModel, id, label string) []domain.CLIModel {
	id = strings.TrimSpace(id)
	if id == "" {
		return models
	}
	for _, model := range models {
		if model.ID == id {
			return models
		}
	}
	if label = strings.TrimSpace(label); label == "" {
		label = id
	}
	return append(models, domain.CLIModel{ID: id, Label: label})
}
