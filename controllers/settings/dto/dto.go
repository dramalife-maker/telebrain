// Package dto holds the JSON response bodies of the settings API.
package dto

import (
	"encoding/json"

	settingsdomain "telebrain/domain/settings"
)

// GetConfigResponse is the body of GET /settings/api/config.
type GetConfigResponse struct {
	OK          bool                  `json:"ok"`
	Source      string                `json:"source"`
	Notice      *string               `json:"notice"`
	Config      settingsdomain.Config `json:"config"`
	Defaults    map[string]string     `json:"defaults"`
	SecretHints map[string]*string    `json:"secret_hints"`
}

// OKResponse is the body of a successful PUT /settings/api/config.
type OKResponse struct {
	OK bool `json:"ok"`
}

// ErrorsResponse is the body of a failed PUT /settings/api/config.
type ErrorsResponse struct {
	OK     bool                        `json:"ok"`
	Errors []settingsdomain.FieldError `json:"errors"`
}

// ApplyResponse is the body of POST /settings/api/apply; Error is set when the apply was rejected.
type ApplyResponse struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// StartResponse is the body of POST /settings/api/setup/start. MCPPort is the port of the stored settings when OK;
// Error is set when the start was rejected.
type StartResponse struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	MCPPort uint16 `json:"mcp_port,omitempty"`
}

// SaveConfigRequest is the body of PUT /settings/api/config. HasHeartbeat, HasAdviceEnabled, HasShowTab, HasTodoSync,
// HasAnalysisAgent, HasMiniApp, HasMCPGateway and HasDisplayName tell whether the body carried those fields; the read-only "defaults"
// key is ignored.
type SaveConfigRequest struct {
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

// UnmarshalJSON decodes the settings and records which optional fields were present.
func (request *SaveConfigRequest) UnmarshalJSON(data []byte) error {
	var sections map[string]json.RawMessage
	if err := json.Unmarshal(data, &sections); err != nil {
		return err
	}
	delete(sections, "defaults")

	var decoded SaveConfigRequest
	_, decoded.HasHeartbeat = sections["heartbeat"]
	_, decoded.HasMiniApp = sections["miniapp"]
	_, decoded.HasMCPGateway = sections["mcp_gateway"]
	if rawInbox, hasInbox := sections["inbox"]; hasInbox {
		var inboxFields map[string]json.RawMessage
		if err := json.Unmarshal(rawInbox, &inboxFields); err == nil {
			_, decoded.HasAdviceEnabled = inboxFields["advice_enabled"]
			_, decoded.HasShowTab = inboxFields["show_tab"]
			_, decoded.HasOwnerAliases = inboxFields["owner_aliases"]
			_, decoded.HasAnalysisAgent = inboxFields["analysis_agent"]
		}
	}

	if rawBrain, hasBrain := sections["brain"]; hasBrain {
		var brainFields map[string]json.RawMessage
		if err := json.Unmarshal(rawBrain, &brainFields); err == nil {
			_, decoded.HasDisplayName = brainFields["display_name"]
		}
	}

	// a console page loaded while the calendar preview still had a switch sends this field
	if rawHeartbeat, hasHeartbeat := sections["heartbeat"]; hasHeartbeat {
		var heartbeatFields map[string]json.RawMessage
		if err := json.Unmarshal(rawHeartbeat, &heartbeatFields); err == nil {
			if _, sent := heartbeatFields["check_preview"]; sent {
				delete(heartbeatFields, "check_preview")
				remaining, err := json.Marshal(heartbeatFields)
				if err != nil {
					return err
				}
				sections["heartbeat"] = remaining
			}
		}
	}

	if rawFeatures, hasFeatures := sections["features"]; hasFeatures {
		var featureFields map[string]json.RawMessage
		if err := json.Unmarshal(rawFeatures, &featureFields); err == nil {
			_, decoded.HasTodoSync = featureFields["todo_sync"]
			_, decoded.HasAdviceAutoAsk = featureFields["advice_auto_ask"]
			_, decoded.HasHabitLearning = featureFields["habit_learning"]
			_, decoded.HasCoworkerBot = featureFields["coworker_bot"]
			// a console page loaded while advice sending still had a switch sends this field, which the strict decoding of
			// the settings would refuse
			if _, sent := featureFields["advice_send"]; sent {
				delete(featureFields, "advice_send")
				remaining, err := json.Marshal(featureFields)
				if err != nil {
					return err
				}
				sections["features"] = remaining
			}
		}
	}

	filtered, err := json.Marshal(sections)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(filtered, &decoded.Config); err != nil {
		return err
	}
	*request = decoded
	return nil
}
