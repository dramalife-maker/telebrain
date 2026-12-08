package conversation

import (
	"context"
	"testing"
	"time"

	"telebrain/application/session/command"
	sessionfake "telebrain/application/session/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	questiondomain "telebrain/domain/coworker"
	domainsession "telebrain/domain/session"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/mcp"
	"telebrain/services/telegram"

	domain "telebrain/domain/agent"
)

type prunedQuestions struct{ questiondomain.Repository }

func (prunedQuestions) Prune(context.Context, time.Time) (int64, error) { return 0, nil }

// Feature: 聊天類型切換
//
//	Scenario: 啟動時清掉同事群組留下的大腦 session 紀錄，信任聊天的保留
//	  Given -300 曾是信任聊天並有主聊天與話題紀錄，1001 是信任聊天
//	  When 以 -300 為同事群組啟動
//	  Then -300 的紀錄全部刪除，1001 的還在
//
// spectra-scenario: coworker-bot / Kind change forgets the session
func Test_Service_StartCoworkers_ForgetsTrustedSessions(t *testing.T) {
	repository := sessionfake.NewSessions()
	agent, topic := "claude-code", "7"
	for _, record := range []domainsession.Record{
		{ChatID: "-300", AgentSessionID: "a", Agent: &agent},
		{ChatID: "-300", ThreadID: &topic, AgentSessionID: "b", Agent: &agent},
		{ChatID: "1001", AgentSessionID: "c", Agent: &agent},
	} {
		if err := repository.Upsert(t.Context(), record, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	service := (&Service{notifier: NewMemoryNotifier()}).WithCoworkers(CoworkerSetup{
		Questions: prunedQuestions{}, Tokens: mcp.NewRunRegistry(), Sessions: command.NewDeleteSession(repository, &todofake.Publisher{}),
	})
	config := settingsdomain.NewFirstRunConfig()
	config.Chat.Allowed = map[int64]settingsdomain.ChatAccess{-300: {Kind: settingsdomain.ChatCoworker}, 1001: {}}

	service.startCoworkers(t.Context(), config, telegram.NewClient("http://127.0.0.1:1", "1:t"), domain.MCPServer{})

	left, err := repository.List(t.Context())
	if err != nil || len(left) != 1 || left[0].ChatID != "1001" {
		t.Fatalf("left %+v %v", left, err)
	}
}
