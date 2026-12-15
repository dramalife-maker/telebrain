// Package dto holds the data transfer types of the settings application layer.
package dto

import (
	"fmt"

	settingsdomain "telebrain/domain/settings"
)

// Config sources reported by GetConfigResult.
const (
	SourceStore    = "store"
	SourceTemplate = "template"
)

// Notices shown with the first-run template.
const (
	NoticeFirstRun   = "尚未建立設定，填好後按儲存即可"
	NoticeUnreadable = "設定讀不到，填好後按儲存會建立新的設定"
)

// GetConfigResult is the settings shown to the console.
type GetConfigResult struct {
	Source      string
	Notice      *string
	Config      settingsdomain.Config
	Defaults    map[string]string
	SecretHints map[string]*string
}

// SaveConfigInput is a settings save request. HasHeartbeat, HasAdviceEnabled, HasShowTab, HasTodoSync, HasAdviceAutoAsk,
// HasHabitLearning, HasCoworkerBot, HasOwnerAliases, HasAnalysisAgent, HasMiniApp and HasDisplayName tell whether the request body carried those fields; absent ones keep the stored value.
type SaveConfigInput struct {
	Config           settingsdomain.Config
	HasHeartbeat     bool
	HasAdviceEnabled bool
	HasShowTab       bool
	HasTodoSync      bool
	HasAdviceAutoAsk bool
	HasHabitLearning bool
	HasCoworkerBot   bool
	HasOwnerAliases  bool
	HasAnalysisAgent bool
	HasMiniApp       bool
	HasMCPGateway    bool
	HasDisplayName   bool
}

// ValidationError lists the fields that failed validation.
type ValidationError struct {
	Fields []settingsdomain.FieldError
}

// Error implements error.
func (err *ValidationError) Error() string {
	return fmt.Sprintf("settings validation failed: %d field error(s)", len(err.Fields))
}
