package repository

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"telebrain/domain/studio"
)

var studioNow = time.Date(2026, 12, 18, 10, 0, 0, 0, time.FixedZone("CST", 8*3600))

func newStudioRepository(t *testing.T) (context.Context, *StudioRepository) {
	t.Helper()
	ctx, db, _ := adviceDatabase(t)
	return ctx, NewStudioRepository(db)
}

func (repository *StudioRepository) mustStudio(ctx context.Context, t *testing.T, name string) studio.Studio {
	t.Helper()
	created, err := repository.CreateStudio(ctx, studio.Draft{Name: name}, studioNow)
	if err != nil {
		t.Fatalf("create studio %q: %v", name, err)
	}
	return created
}

func (repository *StudioRepository) mustOpen(ctx context.Context, t *testing.T, session studio.NewSession) studio.Session {
	t.Helper()
	opened, err := repository.OpenSession(ctx, session, studioNow)
	if err != nil {
		t.Fatalf("open %+v: %v", session, err)
	}
	return opened
}

func pm(studioID int64) studio.NewSession {
	return studio.NewSession{StudioID: studioID, Role: studio.RolePM, TaskText: "整理 TODO", Model: "opus", Effort: "high"}
}

// Feature: 工作室
//
//	Scenario: 建立工作室存下清理後的欄位；名稱不分大小寫重複被拒，不合格的名稱與用途被拒
//	  Given 一個工作室「整理 Ops」
//	  When 建立「  整理 OPS 」、「Éa」後再建「éA」、空白名稱、41 字名稱、201 字用途
//	  Then 第一個回 ErrNameTaken；「Éa」與「éA」也算同名；其餘回 ErrName 或 ErrPurpose；清單只有成功的那些，由舊到新
//
// spectra-scenario: studios / Duplicate name is refused
func Test_StudioRepository_CreateStudio_NamesAreUniqueIgnoringCase(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	first, err := repository.CreateStudio(ctx, studio.Draft{Name: "整理 Ops", Purpose: " 整理專案 TODO ", WindowModel: "opus", WindowEffort: "high"}, studioNow)
	if err != nil || first.ID != 1 || first.Status != studio.StatusActive || first.Purpose != "整理專案 TODO" || first.WindowModel != "opus" || !first.CreatedAt.Equal(studioNow) {
		t.Fatalf("first studio %+v, %v", first, err)
	}
	if _, err := repository.CreateStudio(ctx, studio.Draft{Name: "Éa"}, studioNow); err != nil {
		t.Fatal(err)
	}

	for _, refused := range []struct {
		draft studio.Draft
		want  error
	}{
		{studio.Draft{Name: "  整理 OPS "}, studio.ErrNameTaken},
		{studio.Draft{Name: "éA"}, studio.ErrNameTaken},
		{studio.Draft{Name: " "}, studio.ErrName},
		{studio.Draft{Name: strings.Repeat("名", 41)}, studio.ErrName},
		{studio.Draft{Name: "新的", Purpose: strings.Repeat("用", 201)}, studio.ErrPurpose},
	} {
		if _, err := repository.CreateStudio(ctx, refused.draft, studioNow); !errors.Is(err, refused.want) {
			t.Errorf("CreateStudio(%+v) = %v, want %v", refused.draft, err, refused.want)
		}
	}
	studios, err := repository.Studios(ctx)
	if err != nil || len(studios) != 2 || studios[0].Name != "整理 Ops" || studios[1].Name != "Éa" {
		t.Fatalf("studios %+v, %v", studios, err)
	}
	if _, err := repository.Studio(ctx, 99); !errors.Is(err, studio.ErrNotFound) {
		t.Errorf("a studio that is not there: %v", err)
	}
}

// Feature: session 狀態
//
//	Scenario: 狀態在執行中之間轉換；轉到結束的狀態會寫結束時間，結束後不能再改；不認得的狀態被拒
//	  Given 一個執行中的 PM
//	  When 設為 blocked、設為 done、再設為 running、對不存在的 session 設狀態、設為不認得的狀態
//	  Then blocked 仍執行中；done 之後有結束時間且不再執行中；之後的設定回 false；不認得的狀態回錯誤；agent session id 可記錄
func Test_StudioRepository_SetStatus_EndsOnce(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	opened := repository.mustOpen(ctx, t, pm(repository.mustStudio(ctx, t, "一").ID))

	blocked, _ := repository.SetStatus(ctx, opened.ID, studio.SessionBlocked, studioNow.Add(time.Minute))
	afterBlocked, _ := repository.Session(ctx, opened.ID)
	done, _ := repository.SetStatus(ctx, opened.ID, studio.SessionDone, studioNow.Add(2*time.Minute))
	afterDone, _ := repository.Session(ctx, opened.ID)
	again, againErr := repository.SetStatus(ctx, opened.ID, studio.SessionRunning, studioNow.Add(3*time.Minute))
	endedAgain, endedAgainErr := repository.SetStatus(ctx, opened.ID, studio.SessionFailed, studioNow.Add(4*time.Minute))
	missing, missingErr := repository.SetStatus(ctx, 99, studio.SessionDone, studioNow)
	_, badErr := repository.SetStatus(ctx, opened.ID, "paused", studioNow)
	acpErr := repository.SetAgentSession(ctx, opened.ID, "acp-1")
	final, _ := repository.Session(ctx, opened.ID)

	if !blocked || afterBlocked.Status != studio.SessionBlocked || !afterBlocked.Running() || !done || afterDone.Status != studio.SessionDone || afterDone.Running() ||
		!afterDone.EndedAt.Equal(studioNow.Add(2*time.Minute)) || again || againErr != nil || endedAgain || endedAgainErr != nil || missing || missingErr != nil || badErr == nil || acpErr != nil ||
		final.ACPSessionID == nil || *final.ACPSessionID != "acp-1" || final.Status != studio.SessionDone {
		t.Fatalf("blocked %v %+v, done %v %+v, again %v %v, missing %v %v, bad %v, acp %v %+v", blocked, afterBlocked, done, afterDone, again, againErr, missing, missingErr, badErr, acpErr, final)
	}
	running, err := repository.RunningSessions(ctx)
	all, allErr := repository.Sessions(ctx, afterDone.StudioID)
	if err != nil || len(running) != 0 || allErr != nil || len(all) != 1 {
		t.Fatalf("running %+v %v, all %+v %v", running, err, all, allErr)
	}
}

// Feature: 工作室事件
//
//	Scenario: 比 session 最後事件時間更早的事件不會把它往回移
//	  Given 最後事件在第 5 分鐘的窗口
//	  When 寫一筆第 1 分鐘的事件
//	  Then 最後事件時間仍是第 5 分鐘
func Test_StudioRepository_AppendEvent_NeverMovesTheLastEventBack(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	studioRow := repository.mustStudio(ctx, t, "一")
	opened := repository.mustOpen(ctx, t, pm(studioRow.ID))
	for _, minutes := range []int{5, 1} {
		if _, err := repository.AppendEvent(ctx, studio.Event{StudioID: studioRow.ID, SessionID: opened.ID, Kind: studio.EventProgress, Summary: "x", CreatedAt: studioNow.Add(time.Duration(minutes) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}

	after, err := repository.Session(ctx, opened.ID)

	if err != nil || !after.LastEventAt.Equal(studioNow.Add(5*time.Minute)) {
		t.Fatalf("last event %v, %v", after.LastEventAt, err)
	}
}

// Feature: 工作室
//
//	Scenario: 結束 session 時狀態與最後一筆事件在同一次寫入：沒結束的兩個都寫，已結束的什麼都不寫，事件不合格時 session 照舊
//	  Given 一個執行中的 PM
//	  When 用 failed 與事件結束它，再結束一次，再結束另一個窗口但事件不合格
//	  Then 第一次寫狀態與事件並回 true；第二次回 false 且沒有第二筆事件；不合格的事件回錯誤、窗口仍在執行
//
// spectra-scenario: studios / Stop a task with a sub-worker
func Test_StudioRepository_EndSession_WritesTheStatusAndTheEventTogether(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	row := repository.mustStudio(ctx, t, "一")
	first := repository.mustOpen(ctx, t, pm(row.ID))
	event := studio.Event{StudioID: row.ID, SessionID: first.ID, Kind: studio.EventFailed, Summary: "逾時", Notify: true, CreatedAt: studioNow}

	ended, err := repository.EndSession(ctx, first.ID, studio.SessionFailed, &event, studioNow)
	again, againErr := repository.EndSession(ctx, first.ID, studio.SessionStopped, &event, studioNow)

	stored, _ := repository.Session(ctx, first.ID)
	events, _ := repository.Events(ctx, first.ID)
	if err != nil || !ended || againErr != nil || again || stored.Status != studio.SessionFailed || stored.Running() || len(events) != 1 || events[0].Kind != studio.EventFailed || !events[0].Notify {
		t.Fatalf("ended %v %v, again %v %v, session %+v, events %+v", ended, err, again, againErr, stored, events)
	}

	second := repository.mustOpen(ctx, t, pm(row.ID))
	broken := studio.Event{StudioID: row.ID, SessionID: second.ID, Kind: studio.EventFailed, Summary: "", CreatedAt: studioNow}
	refused, refusedErr := repository.EndSession(ctx, second.ID, studio.SessionFailed, &broken, studioNow)
	notEnded, notEndedErr := repository.EndSession(ctx, second.ID, studio.SessionRunning, nil, studioNow)
	left, _ := repository.Session(ctx, second.ID)
	if refusedErr == nil || refused || notEndedErr == nil || notEnded || !left.Running() {
		t.Fatalf("refused %v %v, not ended %v %v, session %+v", refused, refusedErr, notEnded, notEndedErr, left)
	}
	none, noneErr := repository.EndSession(ctx, second.ID, studio.SessionDone, nil, studioNow)
	if noneErr != nil || !none {
		t.Errorf("ending without an event: %v %v", none, noneErr)
	}
}

// mustProject stores a project row and returns its id.
func (repository *StudioRepository) mustProject(ctx context.Context, t *testing.T, name string) int64 {
	t.Helper()
	if err := repository.db.WithContext(ctx).Exec(`INSERT INTO projects (name, path, description, enabled, writable) VALUES (?, ?, '', 1, 1)`, name, `C:\`+name).Error; err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := repository.db.WithContext(ctx).Raw(`SELECT id FROM projects WHERE name = ?`, name).Scan(&id).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

// Feature: 工作室
//
//	Scenario: 工作室存下 AI Provider 與專案；專案清單不重複、由小到大；沒有 Provider 的工作室 provider 是空的；不存在的專案被拒且什麼都不存
//	  Given 兩個專案
//	  When 建立帶 Provider 5 與專案（亂序、重複）的工作室、建立沒有 Provider 的工作室、建立帶不存在專案的工作室
//	  Then 讀回 Provider 5 與去重排序的專案；另一個 provider 為 nil、專案是空清單；不存在的專案回 ErrProjectNotFound 且沒有那個工作室
//
// spectra-scenario: studios / Adding a writable project allows commands
func Test_StudioRepository_CreateStudio_KeepsTheProviderAndTheProjects(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	first, second := repository.mustProject(ctx, t, "a"), repository.mustProject(ctx, t, "b")

	created, err := repository.CreateStudio(ctx, studio.Draft{Name: "整理", ProviderID: 5, ProjectIDs: []int64{second, first, second}}, studioNow)
	bare, bareErr := repository.CreateStudio(ctx, studio.Draft{Name: "空的"}, studioNow)
	_, missing := repository.CreateStudio(ctx, studio.Draft{Name: "壞的", ProviderID: 5, ProjectIDs: []int64{first, 999}}, studioNow)

	read, _ := repository.Studio(ctx, created.ID)
	readBare, _ := repository.Studio(ctx, bare.ID)
	all, _ := repository.Studios(ctx)
	if err != nil || bareErr != nil || created.ProviderID == nil || *created.ProviderID != 5 || !slices.Equal(created.ProjectIDs, []int64{first, second}) ||
		read.ProviderID == nil || *read.ProviderID != 5 || !slices.Equal(read.ProjectIDs, []int64{first, second}) {
		t.Fatalf("created %+v %v, read %+v", created, err, read)
	}
	if readBare.ProviderID != nil || readBare.ProjectIDs == nil || len(readBare.ProjectIDs) != 0 {
		t.Errorf("a studio with none: %+v", readBare)
	}
	if !errors.Is(missing, studio.ErrProjectNotFound) || len(all) != 2 || !slices.Equal(all[0].ProjectIDs, []int64{first, second}) || len(all[1].ProjectIDs) != 0 {
		t.Errorf("missing project %v, studios %+v", missing, all)
	}
}

// Feature: 工作室
//
//	Scenario: 編輯換掉用途、Provider、窗口模型、強度與整份專案清單，名稱不變；不存在的工作室與專案被拒且原樣保留
//	  Given 一個帶 Provider 與專案的工作室
//	  When 編輯成另一個 Provider 與另一個專案、改成沒有 Provider 與專案、編輯不存在的工作室、編輯成不存在的專案、用途超過 200 字
//	  Then 每次讀回的是新值；後三者回 ErrNotFound、ErrProjectNotFound、ErrPurpose，工作室仍是上一次成功的樣子
//
// spectra-scenario: studios / Adding a writable project allows commands
func Test_StudioRepository_UpdateStudio_ReplacesTheEditableFields(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	first, second := repository.mustProject(ctx, t, "a"), repository.mustProject(ctx, t, "b")
	created, err := repository.CreateStudio(ctx, studio.Draft{Name: "整理", Purpose: "舊用途", ProviderID: 1, WindowModel: "opus", ProjectIDs: []int64{first}}, studioNow)
	if err != nil {
		t.Fatal(err)
	}
	later := studioNow.Add(time.Hour)

	changed, err := repository.UpdateStudio(ctx, created.ID, studio.Edit{Purpose: " 新用途 ", ProviderID: 5, WindowModel: "sonnet", WindowEffort: "high", ProjectIDs: []int64{second}}, later)
	cleared, clearedErr := repository.UpdateStudio(ctx, created.ID, studio.Edit{}, later)
	changedAgain, _ := repository.UpdateStudio(ctx, created.ID, studio.Edit{Purpose: "又一次", ProviderID: 5, ProjectIDs: []int64{first, second}}, later)
	_, notFound := repository.UpdateStudio(ctx, 99, studio.Edit{ProviderID: 5}, later)
	_, noProject := repository.UpdateStudio(ctx, created.ID, studio.Edit{Purpose: "不該存", ProviderID: 5, ProjectIDs: []int64{999}}, later)
	_, longPurpose := repository.UpdateStudio(ctx, created.ID, studio.Edit{Purpose: strings.Repeat("用", 201)}, later)

	if err != nil || changed.Name != "整理" || changed.Purpose != "新用途" || *changed.ProviderID != 5 || changed.WindowModel != "sonnet" || changed.WindowEffort != "high" ||
		!slices.Equal(changed.ProjectIDs, []int64{second}) || !changed.UpdatedAt.Equal(later) || !changed.CreatedAt.Equal(studioNow) {
		t.Fatalf("changed %+v, %v", changed, err)
	}
	if clearedErr != nil || cleared.ProviderID != nil || len(cleared.ProjectIDs) != 0 || cleared.WindowModel != "" {
		t.Errorf("cleared %+v, %v", cleared, clearedErr)
	}
	kept, _ := repository.Studio(ctx, created.ID)
	if !errors.Is(notFound, studio.ErrNotFound) || !errors.Is(noProject, studio.ErrProjectNotFound) || !errors.Is(longPurpose, studio.ErrPurpose) ||
		kept.Purpose != changedAgain.Purpose || !slices.Equal(kept.ProjectIDs, []int64{first, second}) {
		t.Errorf("not found %v, no project %v, long purpose %v, kept %+v", notFound, noProject, longPurpose, kept)
	}
}

// mustEvent stores a progress event at the time.
func (repository *StudioRepository) mustEvent(ctx context.Context, t *testing.T, studioID, sessionID int64, at time.Time) {
	t.Helper()
	if _, err := repository.AppendEvent(ctx, studio.Event{StudioID: studioID, SessionID: sessionID, Kind: studio.EventProgress, Summary: "x", CreatedAt: at}); err != nil {
		t.Fatal(err)
	}
}
