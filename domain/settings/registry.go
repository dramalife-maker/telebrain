package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Keys of the state flags, which a settings save never writes.
const (
	KeyUserClientConfigured = "state.inbox_user_client_configured"
	KeyOnboardingDismissed  = "state.onboarding_checklist_dismissed"
	// KeyInterestFeedSeeded is set once the default interest feed schedule was created.
	KeyInterestFeedSeeded = "state.schedule_interest_feed_seeded"
	// KeyUserClientAPIID and KeyUserClientAPIHash are the credentials of the user account, written by its login.
	KeyUserClientAPIID   = "inbox.user_client_api_id"
	KeyUserClientAPIHash = "inbox.user_client_api_hash"
)

// BriefingMaxBytes is the longest brain briefing a key holds.
const BriefingMaxBytes = 64 * 1024

// Keys of the preferences about new versions; being state keys, a settings save never writes them.
const (
	KeyUpdateAutoCheck      = StatePrefix + "update_auto_check"
	KeyUpdateSkippedVersion = StatePrefix + "update_skipped_version"
)

// KeyHabitLastRunDate is the Taiwan date of the last daily habit run; its row is read and written only by the habit
// repository.
const KeyHabitLastRunDate = StatePrefix + "habit_last_run_date"

// StatePrefix starts the key of every state flag.
const StatePrefix = "state."

// SettingError is a value of one key that cannot be stored or read. Its text names the key and the rule, never the value.
type SettingError struct {
	Key    string
	Reason string
}

func (err *SettingError) Error() string { return err.Key + "：" + err.Reason }

// Setting is one key of app_settings: its JSON default, whether it holds a secret or a state flag, how a stored value
// is read into a Config and how a Config is written back. Keys are the paths of the settings API.
type Setting struct {
	Key    string
	Secret bool
	State  bool
	// Default is the JSON text a key without a row reads as.
	Default string
	apply   func(config *Config, value json.RawMessage) error
	encode  func(config Config) (text string, isStored bool, err error)
}

// Apply reads the stored JSON text into the field of the key; a text of the wrong type or outside the range is a
// *SettingError.
func (setting Setting) Apply(config *Config, text string) error {
	if err := setting.apply(config, json.RawMessage(text)); err != nil {
		if _, isSettingError := errors.AsType[*SettingError](err); isSettingError {
			return err
		}
		return &SettingError{Key: setting.Key, Reason: "儲存值的型別不符"}
	}
	return nil
}

// Encode is the JSON text of the key in config. isStored is false when the key has no row: a missing, blank or empty
// value. A value outside the range is a *SettingError.
func (setting Setting) Encode(config Config) (text string, isStored bool, err error) {
	return setting.encode(config)
}

// Settings are the keys of app_settings, in the order they are listed.
func Settings() []Setting { return registry }

// LookupSetting finds the key.
func LookupSetting(key string) (Setting, bool) {
	for _, setting := range registry {
		if setting.Key == key {
			return setting, true
		}
	}
	return Setting{}, false
}

// SettingRow is the stored form of one key.
type SettingRow struct {
	Key  string
	Text string
}

// ApplyRows reads the stored rows into the fields of config; a key without a row takes its default. It returns the
// keys of the rows no setting declares, sorted. A row that cannot be read is a *SettingError.
func (config *Config) ApplyRows(rows map[string]string) (unknown []string, err error) {
	for _, setting := range registry {
		text, isStored := rows[setting.Key]
		if !isStored {
			text = setting.Default
		}
		if err := setting.Apply(config, text); err != nil {
			return nil, err
		}
	}
	for key := range rows {
		if _, isKnown := LookupSetting(key); !isKnown {
			unknown = append(unknown, key)
		}
	}
	slices.Sort(unknown)
	return unknown, nil
}

// SettingRows are the rows a settings save writes: every key that is not a state flag and has a value. A secret
// equal to the keep-mask is refused.
func (config Config) SettingRows() ([]SettingRow, error) {
	var rows []SettingRow
	for _, setting := range registry {
		if setting.State {
			continue
		}
		text, isStored, err := setting.Encode(config)
		if err != nil {
			return nil, err
		}
		if !isStored {
			continue
		}
		if setting.Secret && text == quoted(SecretMask) {
			return nil, &SettingError{Key: setting.Key, Reason: SecretMask + " 為遮罩保留值，不得存成機密"}
		}
		rows = append(rows, SettingRow{Key: setting.Key, Text: text})
	}
	return rows, nil
}

// marshal is the canonical JSON text of a value: no HTML escaping, so it matches SQLite's json_quote.
func marshal(value any) string {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	// the values are strings, integers, booleans and string arrays: they always encode
	_ = encoder.Encode(value)
	return strings.TrimSuffix(buffer.String(), "\n")
}

func quoted(text string) string { return marshal(text) }

func isNull(value json.RawMessage) bool { return string(bytes.TrimSpace(value)) == "null" }

func decodeString(key string, value json.RawMessage) (string, error) {
	var text string
	if err := json.Unmarshal(value, &text); err != nil || isNull(value) {
		return "", &SettingError{Key: key, Reason: "儲存值不是文字"}
	}
	return text, nil
}

// decodeInteger reads a JSON integer; a fraction or an exponent is refused.
func decodeInteger(key string, value json.RawMessage) (int64, error) {
	decoder := json.NewDecoder(bytes.NewReader(value))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil || decoder.More() {
		return 0, &SettingError{Key: key, Reason: "儲存值不是整數"}
	}
	number, isNumber := decoded.(json.Number)
	if !isNumber {
		return 0, &SettingError{Key: key, Reason: "儲存值不是整數"}
	}
	parsed, err := strconv.ParseInt(number.String(), 10, 64)
	if err != nil {
		return 0, &SettingError{Key: key, Reason: "儲存值不是整數"}
	}
	return parsed, nil
}

func decodeBool(key string, value json.RawMessage) (bool, error) {
	switch string(bytes.TrimSpace(value)) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, &SettingError{Key: key, Reason: "儲存值不是 true 或 false"}
}

func outOfRange(key string) error { return &SettingError{Key: key, Reason: "超出允許的範圍"} }

// stringSetting is a text with a default; a blank text has no row and reads as the default.
func stringSetting(key, defaultValue string, isSecret bool, field func(*Config) *string) Setting {
	return Setting{
		Key: key, Secret: isSecret, Default: quoted(defaultValue),
		apply: func(config *Config, value json.RawMessage) error {
			text, err := decodeString(key, value)
			if err != nil {
				return err
			}
			*field(config) = text
			return nil
		},
		encode: func(config Config) (string, bool, error) {
			text := *field(&config)
			if strings.TrimSpace(text) == "" {
				return "", false, nil
			}
			return quoted(text), true, nil
		},
	}
}

// nullableText is a text that is null without a row; isTrimmed stores it without surrounding blanks, and check
// refuses a value that must not be kept.
func nullableText(key string, isTrimmed bool, check func(text string) error, field func(*Config) **string) Setting {
	return Setting{
		Key: key, Default: "null",
		apply: func(config *Config, value json.RawMessage) error {
			if isNull(value) {
				*field(config) = nil
				return nil
			}
			text, err := decodeString(key, value)
			if err != nil {
				return err
			}
			if err := check(text); err != nil {
				return &SettingError{Key: key, Reason: err.Error()}
			}
			*field(config) = &text
			return nil
		},
		encode: func(config Config) (string, bool, error) {
			stored := *field(&config)
			if stored == nil {
				return "", false, nil
			}
			text := *stored
			if isTrimmed {
				text = strings.TrimSpace(text)
			}
			if strings.TrimSpace(text) == "" {
				return "", false, nil
			}
			if err := check(text); err != nil {
				return "", false, &SettingError{Key: key, Reason: err.Error()}
			}
			return quoted(text), true, nil
		},
	}
}

// integerSetting is a whole number between minimum and maximum, always stored.
func integerSetting[Number ~uint16 | ~uint32 | ~uint64 | ~int64](key string, defaultValue Number, minimum, maximum int64, field func(*Config) *Number) Setting {
	return Setting{
		Key: key, Default: marshal(int64(defaultValue)),
		apply: func(config *Config, value json.RawMessage) error {
			number, err := decodeInteger(key, value)
			if err != nil {
				return err
			}
			if number < minimum || number > maximum {
				return outOfRange(key)
			}
			*field(config) = Number(number)
			return nil
		},
		encode: func(config Config) (string, bool, error) {
			number := int64(*field(&config))
			if number < minimum || number > maximum {
				return "", false, outOfRange(key)
			}
			return marshal(number), true, nil
		},
	}
}

// nullableInteger is a whole number between minimum and maximum that is null without a row.
func nullableInteger[Number ~int32 | ~int64](key string, minimum, maximum int64, field func(*Config) **Number) Setting {
	return Setting{
		Key: key, Default: "null",
		apply: func(config *Config, value json.RawMessage) error {
			if isNull(value) {
				*field(config) = nil
				return nil
			}
			number, err := decodeInteger(key, value)
			if err != nil {
				return err
			}
			if number < minimum || number > maximum {
				return outOfRange(key)
			}
			converted := Number(number)
			*field(config) = &converted
			return nil
		},
		encode: func(config Config) (string, bool, error) {
			stored := *field(&config)
			if stored == nil {
				return "", false, nil
			}
			number := int64(*stored)
			if number < minimum || number > maximum {
				return "", false, outOfRange(key)
			}
			return marshal(number), true, nil
		},
	}
}

// onByDefault makes a flag read true while it has no row.
func onByDefault(flag Setting) Setting {
	flag.Default = "true"
	return flag
}

// boolSetting is a flag; a state flag has a row only while it is true.
func boolSetting(key string, isState bool, field func(*Config) *bool) Setting {
	return Setting{
		Key: key, State: isState, Default: "false",
		apply: func(config *Config, value json.RawMessage) error {
			flag, err := decodeBool(key, value)
			if err != nil {
				return err
			}
			*field(config) = flag
			return nil
		},
		encode: func(config Config) (string, bool, error) {
			flag := *field(&config)
			if isState && !flag {
				return "", false, nil
			}
			return marshal(flag), true, nil
		},
	}
}

// flagOutsideConfig is a state flag that Config does not hold: the settings page edits Config and must not carry it.
// Its row is read and written only by its own port.
func flagOutsideConfig(key string) Setting {
	return Setting{
		Key: key, State: true, Default: "false",
		apply: func(_ *Config, value json.RawMessage) error {
			_, err := decodeBool(key, value)
			return err
		},
		encode: func(Config) (string, bool, error) { return "", false, nil },
	}
}

// preference is a state key with a value of its own that Config does not hold; check refuses a stored value of the
// wrong type. Its row is read and written only by its own port.
func preference(key, standard string, check func(json.RawMessage) error) Setting {
	return Setting{
		Key: key, State: true, Default: standard,
		apply:  func(_ *Config, value json.RawMessage) error { return check(value) },
		encode: func(Config) (string, bool, error) { return "", false, nil },
	}
}

func noCheck(string) error { return nil }

func checkBriefing(text string) error {
	if len(text) > BriefingMaxBytes {
		return errors.New("超過長度上限")
	}
	return nil
}

// displayName is the display name of the assistant, stored without surrounding blanks; a blank one has no row and
// reads as DefaultAssistantName.
var displayName = Setting{
	Key: displayNameKey, Default: quoted(DefaultAssistantName),
	apply: func(config *Config, value json.RawMessage) error {
		text, err := decodeString(displayNameKey, value)
		if err != nil {
			return err
		}
		if err := checkDisplayName(text); err != nil {
			return &SettingError{Key: displayNameKey, Reason: err.Error()}
		}
		config.Brain.DisplayName = text
		return nil
	},
	encode: func(config Config) (string, bool, error) {
		text := strings.TrimSpace(config.Brain.DisplayName)
		if text == "" {
			return "", false, nil
		}
		if err := checkDisplayName(text); err != nil {
			return "", false, &SettingError{Key: displayNameKey, Reason: err.Error()}
		}
		return quoted(text), true, nil
	},
}

const displayNameKey = "brain.display_name"

func checkDisplayName(text string) error {
	if utf8.RuneCountInString(strings.TrimSpace(text)) > MaxAssistantNameChars {
		return fmt.Errorf("顯示名稱最多 %d 個字", MaxAssistantNameChars)
	}
	return nil
}

func checkActiveHours(text string) error {
	if _, err := ParseActiveHours(strings.TrimSpace(text)); err != nil {
		return errors.New("不是 HH:MM-HH:MM 格式")
	}
	return nil
}

// digestTimes is the list of HH:MM times of the inbox digest, always stored; an empty list reads as the default.
var digestTimes = Setting{
	Key: "inbox.digest_times", Default: marshal(defaultDigestTimes),
	apply: func(config *Config, value json.RawMessage) error {
		var times []string
		if err := json.Unmarshal(value, &times); err != nil || times == nil {
			return &SettingError{Key: "inbox.digest_times", Reason: "儲存值不是文字清單"}
		}
		config.Inbox.DigestTimes = NormalizeDigestTimes(times)
		return nil
	},
	encode: func(config Config) (string, bool, error) {
		return marshal(NormalizeDigestTimes(config.Inbox.DigestTimes)), true, nil
	},
}

const ownerAliasesKey = "inbox.owner_aliases"

// ownerAliases is the list of names others call the owner; an empty list has no row.
var ownerAliases = Setting{
	Key: ownerAliasesKey, Default: `[]`,
	apply: func(config *Config, value json.RawMessage) error {
		var aliases []string
		if err := json.Unmarshal(value, &aliases); err != nil || aliases == nil {
			return &SettingError{Key: ownerAliasesKey, Reason: "儲存值不是文字清單"}
		}
		config.Inbox.OwnerAliases = NormalizeOwnerAliases(aliases)
		return nil
	},
	encode: func(config Config) (string, bool, error) {
		aliases := NormalizeOwnerAliases(config.Inbox.OwnerAliases)
		return marshal(aliases), len(aliases) > 0, nil
	},
}

const allowedHostsKey = "mcp_gateway.allowed_hosts"

// allowedHosts is the list of hosts of the external MCP gateway; an empty list has no row.
var allowedHosts = Setting{
	Key: allowedHostsKey, Default: `[]`,
	apply: func(config *Config, value json.RawMessage) error {
		var hosts []string
		if err := json.Unmarshal(value, &hosts); err != nil || hosts == nil {
			return &SettingError{Key: allowedHostsKey, Reason: "儲存值不是文字清單"}
		}
		config.MCPGateway.AllowedHosts = NormalizeAllowedHosts(hosts)
		return nil
	},
	encode: func(config Config) (string, bool, error) {
		hosts := NormalizeAllowedHosts(config.MCPGateway.AllowedHosts)
		return marshal(hosts), len(hosts) > 0, nil
	},
}

var registry = []Setting{
	stringSetting("chat.token", "", true, func(config *Config) *string { return &config.Chat.Token }),
	integerSetting("chat.group_id", int64(0), math.MinInt64, math.MaxInt64, func(config *Config) *int64 { return &config.Chat.GroupID }),
	integerSetting("chat.admin_id", int64(0), math.MinInt64, math.MaxInt64, func(config *Config) *int64 { return &config.Chat.AdminID }),
	nullableInteger("chat.home_thread_id", math.MinInt64, math.MaxInt64, func(config *Config) **int64 { return &config.Chat.HomeThreadID }),
	stringSetting("mcp.host", "127.0.0.1", false, func(config *Config) *string { return &config.MCP.Host }),
	integerSetting("mcp.port", uint16(8765), 1, math.MaxUint16, func(config *Config) *uint16 { return &config.MCP.Port }),
	stringSetting("mcp.token", "", true, func(config *Config) *string { return &config.MCP.Token }),
	stringSetting("brain.agent", "claude-code", false, func(config *Config) *string { return &config.Brain.Agent }),
	nullableText("brain.model", false, noCheck, func(config *Config) **string { return &config.Brain.Model }),
	nullableText("brain.effort", false, noCheck, func(config *Config) **string { return &config.Brain.Effort }),
	nullableText("brain.briefing", true, checkBriefing, func(config *Config) **string { return &config.Brain.Briefing }),
	nullableText("brain.operator_salutation", true, noCheck, func(config *Config) **string { return &config.Brain.OperatorSalutation }),
	displayName,
	integerSetting("brain.session_reset_after_hours", uint64(6), 1, math.MaxInt64, func(config *Config) *uint64 { return &config.Brain.SessionResetAfterHours }),
	integerSetting("brain.doc_download_retention_hours", uint64(168), 0, math.MaxInt64, func(config *Config) *uint64 { return &config.Brain.DocDownloadRetentionHours }),
	integerSetting("scheduler.poll_interval_seconds", uint64(30), 1, math.MaxInt64, func(config *Config) *uint64 { return &config.Scheduler.PollIntervalSeconds }),
	integerSetting("scheduler.max_lateness_minutes", uint64(30), 1, math.MaxInt64, func(config *Config) *uint64 { return &config.Scheduler.MaxLatenessMinutes }),
	digestTimes,
	integerSetting("inbox.raw_retention_days", uint32(30), 0, math.MaxUint32, func(config *Config) *uint32 { return &config.Inbox.RawRetentionDays }),
	integerSetting("inbox.summary_retention_days", uint32(60), 0, math.MaxUint32, func(config *Config) *uint32 { return &config.Inbox.SummaryRetentionDays }),
	integerSetting("inbox.processed_retention_days", uint32(7), 0, math.MaxUint32, func(config *Config) *uint32 { return &config.Inbox.ProcessedRetentionDays }),
	boolSetting("heartbeat.enabled", false, func(config *Config) *bool { return &config.Heartbeat.Enabled }),
	integerSetting("heartbeat.interval_minutes", uint64(30), 1, math.MaxInt64, func(config *Config) *uint64 { return &config.Heartbeat.IntervalMinutes }),
	nullableText("heartbeat.active_hours", true, checkActiveHours, func(config *Config) **string { return &config.Heartbeat.ActiveHours }),
	boolSetting("heartbeat.check_due", false, func(config *Config) *bool { return &config.Heartbeat.CheckDue }),
	boolSetting("heartbeat.check_inbox", false, func(config *Config) *bool { return &config.Heartbeat.CheckInbox }),
	boolSetting("heartbeat.check_stuck", false, func(config *Config) *bool { return &config.Heartbeat.CheckStuck }),
	onByDefault(boolSetting("heartbeat.check_briefing", false, func(config *Config) *bool { return &config.Heartbeat.CheckBriefing })),
	nullableInteger(KeyUserClientAPIID, 1, math.MaxInt32, func(config *Config) **int32 { return &config.Inbox.UserClientAPIID }),
	stringSetting(KeyUserClientAPIHash, "", true, func(config *Config) *string { return &config.Inbox.UserClientAPIHash }),
	boolSetting("inbox.advice_enabled", false, func(config *Config) *bool { return &config.Inbox.AdviceEnabled }),
	onByDefault(boolSetting("inbox.show_tab", false, func(config *Config) *bool { return &config.Inbox.ShowTab })),
	ownerAliases,
	stringSetting(AnalysisAgentKey, "", false, func(config *Config) *string { return &config.Inbox.AnalysisAgent }),
	boolSetting("features.todo_sync", false, func(config *Config) *bool { return &config.Features.TodoSync }),
	boolSetting("features.advice_auto_ask", false, func(config *Config) *bool { return &config.Features.AdviceAutoAsk }),
	boolSetting("features.habit_learning", false, func(config *Config) *bool { return &config.Features.HabitLearning }),
	boolSetting("features.coworker_bot", false, func(config *Config) *bool { return &config.Features.CoworkerBot }),
	boolSetting("miniapp.enabled", false, func(config *Config) *bool { return &config.MiniApp.Enabled }),
	integerSetting("miniapp.port", DefaultMiniAppPort, 1, math.MaxUint16, func(config *Config) *uint16 { return &config.MiniApp.Port }),
	stringSetting("miniapp.public_url", "", false, func(config *Config) *string { return &config.MiniApp.PublicURL }),
	boolSetting("mcp_gateway.enabled", false, func(config *Config) *bool { return &config.MCPGateway.Enabled }),
	integerSetting("mcp_gateway.port", DefaultMCPGatewayPort, 1, math.MaxUint16, func(config *Config) *uint16 { return &config.MCPGateway.Port }),
	allowedHosts,
	boolSetting(KeyUserClientConfigured, true, func(config *Config) *bool { return &config.Inbox.UserClientConfigured }),
	flagOutsideConfig(KeyOnboardingDismissed),
	flagOutsideConfig(KeyInterestFeedSeeded),
	preference(KeyUpdateAutoCheck, "true", func(value json.RawMessage) error {
		_, err := decodeBool(KeyUpdateAutoCheck, value)
		return err
	}),
	preference(KeyUpdateSkippedVersion, `""`, func(value json.RawMessage) error {
		_, err := decodeString(KeyUpdateSkippedVersion, value)
		return err
	}),
	preference(KeyHabitLastRunDate, `""`, func(value json.RawMessage) error {
		_, err := decodeString(KeyHabitLastRunDate, value)
		return err
	}),
}
