package migrate

import (
	"context"
	"io"
	"reflect"
	"testing"

	"gorm.io/gorm"
)

// agentHomeVersion is the migration that gives agents an id, a home and accessible projects.
const agentHomeVersion = 1796306460

// openBeforeAgentHome is a database of the former version with agents whose rowids have a gap, sessions bound to
// projects and the configured brain agent crm.
func openBeforeAgentHome(t *testing.T) (context.Context, *gorm.DB) {
	t.Helper()
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(agentHomeVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	execAll(ctx, t, db,
		`INSERT INTO agents (name, provider_id) VALUES ('claude-code', 1), ('gone', 2), ('crm', 1), ('z', 2)`,
		`DELETE FROM agents WHERE name = 'gone'`,
		`UPDATE agents SET model = 'haiku', effort = 'high', good_at = '寫程式', enabled = 0 WHERE name = 'z'`,
		`INSERT INTO projects (id, name, path) VALUES (11, 'crm', 'C:\crm'), (12, 'telebrain', 'C:\tb')`,
		`INSERT INTO app_settings (key, value, updated_at) VALUES ('brain.agent', '"crm"', '2026-12-01 10:00:00+08:00')`,
		`INSERT INTO sessions (chat_id, thread_id, agent_session_id, agent, project_id, summary) VALUES
			(1, 5, 'a', 'claude-code', 11, 's1'), (1, 6, 'b', 'claude-code', 11, NULL), (2, NULL, 'c', NULL, 12, NULL),
			(3, NULL, 'd', 'z', NULL, 's4'), (4, NULL, 'e', 'z', 12, NULL)`,
	)
	return ctx, db
}

const (
	agentIDRows  = `SELECT id || '|' || name || '|' || provider_id || '|' || ifnull(model, '-') || '|' || ifnull(effort, '-') || '|' || good_at || '|' || enabled || '|' || home_dir FROM agents ORDER BY id`
	agentProject = `SELECT a.name || '>' || p.name FROM agent_projects m JOIN agents a ON a.id = m.agent_id JOIN projects p ON p.id = m.project_id ORDER BY 1`
	agentSchema  = `SELECT sql FROM sqlite_master WHERE tbl_name IN ('agents', 'sessions', 'agent_projects') AND sql IS NOT NULL ORDER BY name`
)

func upAgentHome(ctx context.Context, t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := runVersions(ctx, db, io.Discard, versionsThrough(agentHomeVersion)); err != nil {
		t.Fatalf("migrate: %v", err)
	}
}

// Feature: agent 的編號、家與可存取專案
//
//	Scenario: 既有 agent 以原 rowid 為編號，session 原樣保留，話題綁定的專案進可存取清單（agent-home: Agent accessible projects）
//	  Given rowid 1、3、4 的 agent；綁專案的 session（含沒指定 agent、重複配對）；大腦 agent 是 crm
//	  When 升級
//	  Then 編號等於原 rowid、欄位不變、家空白、sequence 是 4；session 逐欄不變；清單是 claude-code>crm、crm>telebrain、z>telebrain
//
// spectra-scenario: agent-home / Upgrade keeps topic projects reachable
func Test_Migrate_AgentHome_KeepsIdsSessionsAndPairs(t *testing.T) {
	ctx, db := openBeforeAgentHome(t)
	sessionsBefore := readText(ctx, t, db, sessionSnapshot)

	upAgentHome(ctx, t, db)

	assertRows(ctx, t, db, agentIDRows, "1|claude-code|1|-|-||1|", "3|crm|1|-|-||1|", "4|z|2|haiku|high|寫程式|0|")
	assertRows(ctx, t, db, `SELECT seq FROM sqlite_sequence WHERE name = 'agents'`, "4")
	assertRows(ctx, t, db, agentProject, "claude-code>crm", "crm>telebrain", "z>telebrain")
	if got := readText(ctx, t, db, sessionSnapshot); !reflect.DeepEqual(got, sessionsBefore) || len(got) != 5 {
		t.Fatalf("sessions %q, before %q", got, sessionsBefore)
	}
	assertRows(ctx, t, db, sessionForeignKeys, wantSessionForeignKeys...)
	assertRows(ctx, t, db, `SELECT "table" FROM pragma_foreign_key_check`)
	assertRows(ctx, t, db, `SELECT name FROM sqlite_master WHERE type = 'index' AND name IN ('idx_agents_provider_id', 'idx_sessions_conversation', 'idx_agent_projects_project') ORDER BY name`,
		"idx_agent_projects_project", "idx_agents_provider_id", "idx_sessions_conversation")
}

// Feature: agent 的編號、家與可存取專案
//
//	Scenario: 刪除最大編號後新增取得新編號；改名串聯 session；刪除 agent 或專案清掉清單（agent-home: Agents have a stable id and a home）
//	  Given 升級後的資料庫
//	  When 刪掉編號 4 再新增、把 claude-code 改名、刪掉專案 telebrain
//	  Then 新 agent 是 5；session 跟著新名字；清單只剩改名後的 agent 對 crm
//
// spectra-scenario: agent-home / Deleted id is not reused
func Test_Migrate_AgentHome_IdsAreNotReusedAndReferencesFollow(t *testing.T) {
	ctx, db := openBeforeAgentHome(t)
	upAgentHome(ctx, t, db)

	execAll(ctx, t, db,
		`DELETE FROM agents WHERE name = 'z'`,
		`INSERT INTO agents (name, provider_id) VALUES ('new', 1)`,
		`UPDATE agents SET name = '助手' WHERE name = 'claude-code'`,
		`DELETE FROM projects WHERE name = 'telebrain'`,
	)

	assertRows(ctx, t, db, `SELECT id FROM agents WHERE name = 'new'`, "5")
	assertRows(ctx, t, db, `SELECT chat_id || ':' || ifnull(agent, '-') FROM sessions ORDER BY id`, "1:助手", "1:助手", "2:-", "3:-", "4:-")
	assertRows(ctx, t, db, agentProject, "助手>crm")
	assertRows(ctx, t, db, `SELECT COUNT(*) FROM agent_projects`, "1")
}

// Feature: agent 的編號、家與可存取專案
//
//	Scenario: 再執行一次沒有變化；家只能是空白或絕對路徑（agent-home: Agents have a stable id and a home）
//	  Given 升級後、使用者已拿掉一筆可存取專案的資料庫
//	  When 再呼叫一次這個 migration 的 Up；寫入各種 home_dir
//	  Then 結構與資料不變（拿掉的配對不回來）；相對路徑被拒，磁碟機與斜線開頭的絕對路徑可寫
func Test_Migrate_AgentHome_RunsTwiceAndChecksHomeDir(t *testing.T) {
	ctx, db := openBeforeAgentHome(t)
	upAgentHome(ctx, t, db)
	execAll(ctx, t, db, `DELETE FROM agent_projects WHERE agent_id = 4`)
	snapshot := func() []string {
		rows := readText(ctx, t, db, agentSchema)
		for _, query := range []string{agentIDRows, agentProject, sessionSnapshot} {
			rows = append(rows, readText(ctx, t, db, query)...)
		}
		return rows
	}
	before := snapshot()

	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, version := range versions {
			if version.ID == agentHomeVersion {
				return version.Func.Up(tx)
			}
		}
		t.Fatal("the version is not registered")
		return nil
	})

	if err != nil || !reflect.DeepEqual(snapshot(), before) {
		t.Fatalf("err %v\nafter %q\nbefore %q", err, snapshot(), before)
	}
	for home, accepted := range map[string]bool{`C:\work\crm`: true, `d:/work`: true, `/srv/agent`: true, `work\crm`: false, `.\x`: false, `C:work`: false} {
		failure := db.WithContext(ctx).Exec(`UPDATE agents SET home_dir = ? WHERE id = 1`, home).Error
		if (failure == nil) != accepted {
			t.Errorf("home %q: %v", home, failure)
		}
	}
}
