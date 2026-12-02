package supervisor_test

import (
	"context"
	"errors"
	"testing"
	"time"

	brainquery "telebrain/application/brain/query"
	"telebrain/domain/session"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/supervisor"
)

// homeSession is the session record of the home conversation.
type homeSession struct {
	record *session.Record
	err    error
}

func (reader homeSession) Handle(context.Context, string, *string) (*session.Record, error) {
	return reader.record, reader.err
}

func helloSettings(t *testing.T) (settingsdomain.Config, string) {
	t.Helper()
	config := buildSettingsConfig(reservePort(t))
	salutation := "Power"
	config.Brain.Agent = "cursor"
	config.Brain.OperatorSalutation = &salutation
	model := "gpt-5"
	config.Agents = map[string]settingsdomain.AgentConfig{
		"cursor":      {ProviderID: 1, Enabled: true},
		"claude-code": {ProviderID: 2, Enabled: true, Model: &model},
	}
	provider, found := config.Provider(2)
	if !found {
		t.Fatal("no provider 2")
	}
	return config, provider.Name
}

func startHello(t *testing.T, config settingsdomain.Config, reader brainquery.SessionReader) *fakeTelegram {
	t.Helper()
	telegram := newFakeTelegram(t, true)
	startSupervisorBuilt(t, telegram.server.URL, &config, nil, nil, nil, nil, nil, func(dependencies *supervisor.Dependencies) {
		dependencies.BrainInfo = brainquery.NewGetBrainInfo(dependencies.Repository, reader)
	})
	for deadline := time.Now().Add(waitTimeout); len(telegram.listSent()) == 0 && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
	}
	if len(telegram.listSent()) == 0 {
		t.Fatal("no greeting was sent")
	}
	return telegram
}

// Feature: 稱呼操作者
//
//	Scenario: 啟動問候寫主對話實際使用的大腦
//	  Given 稱呼 Power，brain.agent cursor，主對話 session 釘住 claude-code（Provider 2、模型 gpt-5）
//	  When supervisor 進入 running 並送問候到假 Telegram
//	  Then 送到 home chat 的文字為 👋 Power，我回來了。大腦：<Provider 2 名稱>（agent：claude-code，模型：gpt-5）
//
// spectra-scenario: operator-salutation / Hello names the provider of the session agent
func Test_Supervisor_Greeting_NamesTheAgentTheHomeSessionRunsWith(t *testing.T) {
	config, providerName := helloSettings(t)
	agent := "claude-code"

	telegram := startHello(t, config, homeSession{record: &session.Record{Agent: &agent}})

	sent := telegram.listSent()
	want := "👋 Power，我回來了。大腦：" + providerName + "（agent：claude-code，模型：gpt-5）"
	if len(sent) != 1 || sent[0].ChatID != config.Chat.GroupID || sent[0].Text != want {
		t.Fatalf("sent %+v, want %q to %d", sent, want, config.Chat.GroupID)
	}
}

// Feature: 稱呼操作者
//
//	Scenario: 讀不到主對話的 session 時，問候寫設定的 agent
//	  Given 稱呼 Power，brain.agent cursor，讀 session 失敗
//	  When supervisor 送問候到假 Telegram
//	  Then 文字為 👋 Power，我回來了。大腦：<cursor 的 Provider 名稱>（agent：cursor）
func Test_Supervisor_Greeting_FallsBackToTheConfiguredAgentWhenTheSessionCannotBeRead(t *testing.T) {
	config, _ := helloSettings(t)
	provider, _ := config.Provider(1)

	telegram := startHello(t, config, homeSession{err: errors.New("session store down")})

	sent := telegram.listSent()
	want := "👋 Power，我回來了。大腦：" + provider.Name + "（agent：cursor）"
	if len(sent) != 1 || sent[0].Text != want {
		t.Fatalf("sent %+v, want %q", sent, want)
	}
}
