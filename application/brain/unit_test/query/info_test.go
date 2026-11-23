package query_test

import (
	"context"
	"errors"
	"testing"

	"telebrain/application/brain/query"
	userclientfake "telebrain/application/userclient/unit_test/fake"
	"telebrain/domain/session"
	settingsdomain "telebrain/domain/settings"
)

type sessions struct {
	record *session.Record
	err    error
	asked  []string
}

func (reader *sessions) Handle(_ context.Context, chatID string, threadID *string) (*session.Record, error) {
	key := chatID
	if threadID != nil {
		key += "/" + *threadID
	}
	reader.asked = append(reader.asked, key)
	return reader.record, reader.err
}

func text(value string) *string { return &value }

func settings(mutate func(*settingsdomain.Config)) *userclientfake.Settings {
	config := settingsdomain.NewFirstRunConfig()
	config.Chat.GroupID = -1001
	config.Brain.Agent = "main"
	config.Brain.Model = text("config-model")
	config.Agents = map[string]settingsdomain.AgentConfig{
		"main":  {Enabled: true, Model: text("main-model")},
		"other": {Enabled: true, Model: text("other-model")},
		"off":   {Enabled: false, Model: text("off-model")},
	}
	if mutate != nil {
		mutate(&config)
	}
	return &userclientfake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}}
}

// Feature: 大腦資訊
//
//	Scenario: 沒有 session 時用設定的 agent（來源 config），有 session 時用 session 記錄的 agent（來源 session）；模型取該 agent 在設定裡的模型，agent 不在設定或已停用時只有就是設定的大腦 agent 才用大腦模型（go-console-apis: Console API parity）
//	  Given 主對話為群組 -1001 話題 7；大腦 agent main、模型 config-model；agent main 與 other 啟用、off 停用
//	  When 無 session、session 為 other、session 為 off、session 為已移除的 gone、session 沒有記 agent、大腦 agent 本身停用
//	  Then (main, main-model, config)、(other, other-model, session)、(off, 無, session)、(gone, 無, session)、(main, main-model, session)；大腦 agent 停用時模型為 config-model
func Test_GetBrainInfo(t *testing.T) {
	home := func(config *settingsdomain.Config) { thread := int64(7); config.Chat.HomeThreadID = &thread }
	cases := []struct {
		name   string
		config func(*settingsdomain.Config)
		record *session.Record
		agent  string
		model  string
		source string
	}{
		{"no session", home, nil, "main", "main-model", "config"},
		{"session of another agent", home, &session.Record{Agent: text("other")}, "other", "other-model", "session"},
		{"session of a disabled agent", home, &session.Record{Agent: text("off")}, "off", "", "session"},
		{"session of a removed agent", home, &session.Record{Agent: text("gone")}, "gone", "", "session"},
		{"session without an agent", home, &session.Record{}, "main", "main-model", "session"},
		{"configured agent disabled", func(config *settingsdomain.Config) {
			home(config)
			config.Agents["main"] = settingsdomain.AgentConfig{Enabled: false}
		}, nil, "main", "config-model", "config"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			reader := &sessions{record: testCase.record}

			info, err := query.NewGetBrainInfo(settings(testCase.config), reader).Handle(t.Context())

			if err != nil || info.Agent != testCase.agent || info.Source != testCase.source || len(reader.asked) != 1 || reader.asked[0] != "-1001/7" {
				t.Fatalf("info %+v, err %v, asked %v", info, err, reader.asked)
			}
			if testCase.model == "" && info.Model != nil || testCase.model != "" && (info.Model == nil || *info.Model != testCase.model) {
				t.Fatalf("model = %v, want %q", info.Model, testCase.model)
			}
		})
	}
}

// Feature: 大腦資訊
//
//	Scenario: 設定尚未建立、設定壞掉、讀取失敗都回錯誤；主對話沒有話題時以 nil 話題查 session（go-console-apis: Console API parity）
//	  Given 從未存過設定、壞設定、session 讀取失敗、沒有主話題的設定
//	  When 查詢
//	  Then 依序是 ErrNoSettings、含「設定無效」的錯誤、含原因的錯誤、查詢鍵為「-1001」
func Test_GetBrainInfo_Failures(t *testing.T) {
	empty := &userclientfake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}}
	invalid := &userclientfake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateInvalid, Reason: "壞掉"}}

	_, noSettings := query.NewGetBrainInfo(empty, &sessions{}).Handle(t.Context())
	_, badSettings := query.NewGetBrainInfo(invalid, &sessions{}).Handle(t.Context())
	diskFailure := errors.New("disk")
	_, sessionFailure := query.NewGetBrainInfo(settings(nil), &sessions{err: diskFailure}).Handle(t.Context())
	noThread := &sessions{}
	_, _ = query.NewGetBrainInfo(settings(nil), noThread).Handle(t.Context())

	if !errors.Is(noSettings, query.ErrNoSettings) || badSettings == nil || badSettings.Error() != "設定無效：壞掉" || !errors.Is(sessionFailure, diskFailure) {
		t.Fatalf("no settings %v, bad %v, session %v", noSettings, badSettings, sessionFailure)
	}
	if len(noThread.asked) != 1 || noThread.asked[0] != "-1001" {
		t.Fatalf("asked %v", noThread.asked)
	}
}
