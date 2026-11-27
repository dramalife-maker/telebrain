package query_test

import (
	"context"
	"errors"
	"testing"

	"telebrain/application/onboarding/query"
	userclientquery "telebrain/application/userclient/query"
	onboardingdomain "telebrain/domain/onboarding"
	"telebrain/domain/project"
	settingsdomain "telebrain/domain/settings"
)

// world is the state every item of the checklist is read from.
type world struct {
	turns        onboardingdomain.BrainTurns
	connected    bool
	dms          []settingsdomain.InboxWhitelistEntry
	groups       []settingsdomain.InboxWhitelistEntry
	projects     []project.Project
	autoStart    bool
	autoStartErr error
	loadErr      error
	projectErr   error
}

func (state world) Load(context.Context) (settingsdomain.LoadResult, error) {
	config := settingsdomain.NewFirstRunConfig()
	config.Brain.Agent = "main"
	config.Agents = map[string]settingsdomain.AgentConfig{
		"main":  {Profile: settingsdomain.ProfileCodex, Enabled: true},
		"other": {Profile: settingsdomain.ProfileCursor, Enabled: true},
	}
	config.Inbox.DMWhitelist, config.Inbox.GroupWhitelist = state.dms, state.groups
	return settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}, state.loadErr
}

func (world) Save(context.Context, settingsdomain.Config) error { return nil }

func (state world) Turns() onboardingdomain.BrainTurns { return state.turns }

type userClient bool

func (connected userClient) Handle(context.Context) userclientquery.Status {
	return userclientquery.Status{Connected: bool(connected)}
}

type projects world

func (state projects) Handle(context.Context) ([]project.Project, error) {
	return state.projects, state.projectErr
}

type autoStart world

func (state autoStart) Enabled() (bool, error) { return state.autoStart, state.autoStartErr }

func read(state world) (query.Checklist, error) {
	return query.NewGetChecklist(state, state, userClient(state.connected), projects(state), autoStart(state)).Handle(context.Background())
}

// Feature: 下一步清單的伺服器狀態
//
//	Scenario: 每個項目依現況打勾（setup-wizard: Completion view and next steps checklist）
//	  Given 各種現況
//	  When 讀取清單狀態
//	  Then 回覆過、失敗原因、收件匣、專案數與開機啟動各自反映現況；收件匣要連線且白名單非空
func Test_GetChecklist_Handle_ReflectsTheState(t *testing.T) {
	watched := []settingsdomain.InboxWhitelistEntry{{ChatID: 5}}
	base := query.Checklist{BrainProfile: settingsdomain.ProfileCodex}
	tests := []struct {
		name  string
		state world
		want  func(checklist *query.Checklist)
	}{
		{name: "nothing yet", want: func(*query.Checklist) {}},
		{name: "replied", state: world{turns: onboardingdomain.BrainTurns{HasReplied: true}}, want: func(c *query.Checklist) { c.BrainReplied = true }},
		{name: "failed", state: world{turns: onboardingdomain.BrainTurns{Failure: "boom", FailedAgent: "main"}}, want: func(c *query.Checklist) { c.BrainFailure = "boom" }},
		{name: "failed with another agent", state: world{turns: onboardingdomain.BrainTurns{Failure: "boom", FailedAgent: "other"}}, want: func(c *query.Checklist) {
			c.BrainFailure, c.BrainProfile = "boom", settingsdomain.ProfileCursor
		}},
		{name: "failed with an agent that is gone", state: world{turns: onboardingdomain.BrainTurns{Failure: "boom", FailedAgent: "gone"}}, want: func(c *query.Checklist) {
			c.BrainFailure, c.BrainProfile = "boom", ""
		}},
		{name: "connected without chats", state: world{connected: true}, want: func(*query.Checklist) {}},
		{name: "chats without a connection", state: world{dms: watched}, want: func(*query.Checklist) {}},
		{name: "connected with a private chat", state: world{connected: true, dms: watched}, want: func(c *query.Checklist) { c.InboxConnected = true }},
		{name: "connected with a group", state: world{connected: true, groups: watched}, want: func(c *query.Checklist) { c.InboxConnected = true }},
		{name: "projects", state: world{projects: []project.Project{{ID: 1}, {ID: 2, Enabled: false}}}, want: func(c *query.Checklist) { c.ProjectCount = 2 }},
		{name: "auto start", state: world{autoStart: true}, want: func(c *query.Checklist) { c.AutoStart = true }},
		{name: "auto start unreadable", state: world{autoStart: true, autoStartErr: errors.New("registry")}, want: func(*query.Checklist) {}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			want := base
			testCase.want(&want)

			got, err := read(testCase.state)

			if err != nil || got != want {
				t.Fatalf("err %v\n got %+v\nwant %+v", err, got, want)
			}
		})
	}
}

// Feature: 下一步清單的伺服器狀態
//
//	Scenario: 讀不到設定或專案是錯誤
//	  Given 讀取設定失敗、讀取專案失敗
//	  When 讀取清單狀態
//	  Then 回傳錯誤
func Test_GetChecklist_Handle_ReportsReadFailures(t *testing.T) {
	_, loadErr := read(world{loadErr: errors.New("db")})
	_, projectErr := read(world{projectErr: errors.New("db")})

	if loadErr == nil || projectErr == nil {
		t.Fatalf("load %v project %v", loadErr, projectErr)
	}
}
