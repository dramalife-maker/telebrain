package brain_test

import (
	"os"
	"path/filepath"
	"testing"

	"telebrain/domain/agenthome"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/brain"
)

func homeAgent(id int64, home string) settingsdomain.AgentConfig {
	return settingsdomain.AgentConfig{ID: &id, HomeDir: &home, Enabled: true}
}

// Feature: 對話 session 的工作目錄
//
//	Scenario: 沒有自訂家的 agent 在資料庫旁的 agents\<編號>（需要時建立），有自訂家的用那個資料夾（agent-session-home: Conversation sessions run in the agent home）
//	  Given 編號 7 沒有自訂家的 test 與家在既有資料夾的 crm-devops
//	  When 主對話以 test 開 session，話題以 /agent crm-devops 開 session
//	  Then 工作目錄依序是 <資料庫資料夾>\agents\7（已建立）與自訂資料夾
//
// spectra-scenario: agent-session-home / Default home
// spectra-scenario: agent-session-home / Custom home
func Test_Brain_Sessions_RunInTheAgentHome(t *testing.T) {
	data, custom, topic := t.TempDir(), t.TempDir(), "42"
	agents := map[string]settingsdomain.AgentConfig{"test": homeAgent(7, ""), "crm-devops": homeAgent(8, custom)}
	fixture := newFixture(t, func(options *brain.Options) {
		options.Brain.Agent, options.Agents = "test", agents
		options.Home = brain.AgentHomes(agenthome.Homes{DatabasePath: filepath.Join(data, "telebrain.db")}, agents)
	})
	fixture.queueReply("好", "plain")

	if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
		t.Fatal(err)
	}
	fixture.brain.SwitchAgent(t.Context(), "1001", &topic, "crm-devops")

	fallback := filepath.Join(data, "agents", "7")
	info, err := os.Stat(fallback)
	first, last := fixture.cwdOf(0), fixture.cwdOf(len(fixture.backend.sessions)-1)
	if first != fallback || last != custom || err != nil || !info.IsDir() {
		t.Fatalf("first %q, topic %q, default folder %v", first, last, err)
	}
}

// Feature: 對話 session 的工作目錄
//
//	Scenario: 自訂的家不見了就不開 session（agent-session-home: Conversation sessions run in the agent home）
//	  Given 家指到不存在資料夾的 agent
//	  When 傳訊息
//	  Then 回錯誤，沒有開任何 session，資料夾沒有被建立
func Test_Brain_Sessions_MissingConfiguredHome(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")
	agents := map[string]settingsdomain.AgentConfig{"test": homeAgent(7, gone)}
	fixture := newFixture(t, func(options *brain.Options) {
		options.Brain.Agent, options.Agents = "test", agents
		options.Home = brain.AgentHomes(agenthome.Homes{DatabasePath: filepath.Join(t.TempDir(), "telebrain.db")}, agents)
	})

	err := fixture.brain.Handle(t.Context(), message("hi"))

	if _, statErr := os.Stat(gone); err == nil || fixture.backend.opened != 0 || !os.IsNotExist(statErr) {
		t.Fatalf("err %v, opened %d, home %v", err, fixture.backend.opened, statErr)
	}
}

func (fixture *fixture) cwdOf(index int) string {
	fixture.backend.mutex.Lock()
	defer fixture.backend.mutex.Unlock()
	return fixture.backend.sessions[index].options.Cwd
}
