package repository

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"telebrain/domain/mcpclient"

	"gorm.io/gorm"
)

// lockdownFixture is claude (enabled) and muse (disabled) over a temporary database.
type lockdownFixture struct {
	ctx          context.Context
	db           *gorm.DB
	clients      *MCPClientRepository
	claude, muse int64
}

func newLockdownFixture(t *testing.T) lockdownFixture {
	t.Helper()
	ctx, db, _ := adviceDatabase(t)
	f := lockdownFixture{ctx: ctx, db: db, clients: NewMCPClientRepository(db)}
	f.claude, f.muse = f.add(t, "claude"), f.add(t, "muse")
	f.enable(t, f.muse, false)
	return f
}

func (f lockdownFixture) add(t *testing.T, name string) int64 {
	t.Helper()
	id, err := f.clients.Add(f.ctx, mcpclient.NewClient{Name: name, TokenSHA256: mcpclient.HashOf(name), CreatedAt: lockdownAt(9)})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (f lockdownFixture) enable(t *testing.T, id int64, enabled bool) {
	t.Helper()
	if err := f.clients.Update(f.ctx, id, mcpclient.Change{Enabled: &enabled}); err != nil {
		t.Fatal(err)
	}
}

// states is "name on|off [hour of the lockdown mark]" of every client.
func (f lockdownFixture) states(t *testing.T) []string {
	t.Helper()
	listed, err := f.clients.List(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	var states []string
	for _, client := range listed {
		state := client.Name + " off"
		if client.Enabled {
			state = client.Name + " on"
		}
		if client.LockdownAt != nil {
			state += fmt.Sprintf(" %d", client.LockdownAt.In(time.FixedZone("+08", 8*3600)).Hour())
		}
		states = append(states, state)
	}
	return states
}

func lockdownAt(hour int) time.Time {
	return time.Date(2026, 12, 13, hour, 0, 0, 0, time.FixedZone("+08", 8*3600))
}

// Feature: 外部 AI 的緊急暫停
//
//	Scenario: 只暫停使用中的；第二次保留先前的時間（external-ai-lockdown: Lockdown command pauses every active external AI）
//	  Given claude 使用中、muse 已暫停
//	  When 10:00 lockdown，11:00 開啟另一個 AI 後 12:00 再 lockdown
//	  Then 依序暫停 1 個與 1 個；muse 沒有標記，claude 保留 10，另一個記 12
//
// spectra-scenario: external-ai-lockdown / Second lockdown keeps earlier time
func Test_MCPClientRepository_LockdownPausesTheActiveClientsOnly(t *testing.T) {
	f := newLockdownFixture(t)

	first, err := f.clients.Lockdown(f.ctx, lockdownAt(10))
	afterFirst := f.states(t)
	f.add(t, "duet")
	second, secondErr := f.clients.Lockdown(f.ctx, lockdownAt(12))
	third, thirdErr := f.clients.Lockdown(f.ctx, lockdownAt(13))

	if err != nil || secondErr != nil || thirdErr != nil || first != 1 || second != 1 || third != 0 {
		t.Fatalf("paused %d %v, %d %v, %d %v", first, err, second, secondErr, third, thirdErr)
	}
	if want := []string{"claude off 10", "muse off"}; !slices.Equal(afterFirst, want) {
		t.Errorf("after the first %v", afterFirst)
	}
	if got, want := f.states(t), []string{"claude off 10", "duet off 12", "muse off"}; !slices.Equal(got, want) {
		t.Errorf("after the third %v", got)
	}
}

// Feature: 外部 AI 的緊急暫停
//
//	Scenario: 恢復只開被緊急暫停的，重按回 0；「知道了」只清標記（external-ai-lockdown: Access is restored only from the settings page）
//	  Given claude 被 lockdown、muse 原本就暫停
//	  When 恢復兩次；再 lockdown 一次後按知道了
//	  Then 只有 claude 開啟，第二次回 0；知道了之後沒有人被開啟、標記清空
//
// spectra-scenario: external-ai-lockdown / Restore enables only locked-down clients
func Test_MCPClientRepository_RestoreAndDismissTheLockdown(t *testing.T) {
	f := newLockdownFixture(t)
	if _, err := f.clients.Lockdown(f.ctx, lockdownAt(10)); err != nil {
		t.Fatal(err)
	}

	restored, err := f.clients.RestoreLockdown(f.ctx)
	again, againErr := f.clients.RestoreLockdown(f.ctx)
	afterRestore := f.states(t)
	if _, err := f.clients.Lockdown(f.ctx, lockdownAt(11)); err != nil {
		t.Fatal(err)
	}
	dismissErr := f.clients.DismissLockdown(f.ctx)

	if err != nil || againErr != nil || dismissErr != nil || restored != 1 || again != 0 {
		t.Fatalf("restored %d %v, again %d %v, dismiss %v", restored, err, again, againErr, dismissErr)
	}
	if want := []string{"claude on", "muse off"}; !slices.Equal(afterRestore, want) {
		t.Errorf("after restore %v", afterRestore)
	}
	if got, want := f.states(t), []string{"claude off", "muse off"}; !slices.Equal(got, want) {
		t.Errorf("after dismiss %v", got)
	}
}

// Feature: 外部 AI 的緊急暫停
//
//	Scenario: 個別開啟清掉該 AI 的標記，個別暫停不動標記；開著又帶標記被資料庫拒絕（external-ai-lockdown: Access is restored only from the settings page）
//	  Given claude 與 duet 被 lockdown
//	  When 開啟 claude、暫停 duet、直接把 duet 改成開啟
//	  Then claude 沒有標記、duet 保留；直接更新被拒
//
// spectra-scenario: external-ai-lockdown / Manual enable clears the mark
// spectra-scenario: external-ai-lockdown / Enabled with a mark is refused
func Test_MCPClientRepository_EnablingAClientClearsItsMark(t *testing.T) {
	f := newLockdownFixture(t)
	duet := f.add(t, "duet")
	if _, err := f.clients.Lockdown(f.ctx, lockdownAt(10)); err != nil {
		t.Fatal(err)
	}

	f.enable(t, f.claude, true)
	f.enable(t, duet, false)
	refused := f.db.WithContext(f.ctx).Exec(`UPDATE mcp_clients SET enabled = 1 WHERE id = ?`, duet).Error

	if got, want := f.states(t), []string{"claude on", "duet off 10", "muse off"}; !slices.Equal(got, want) || refused == nil || !strings.Contains(refused.Error(), "CHECK") {
		t.Fatalf("states %v, raw update %v", got, refused)
	}
}
