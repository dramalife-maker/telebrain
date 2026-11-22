package repository

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	"telebrain/application/project/command"
	"telebrain/cmd/rdbms/migrate"
	"telebrain/domain/project"

	"pkg/rdbms"
)

// Feature: 專案提議
//
//	Scenario: 大腦提議註冊專案：記成待確認的提議、同名（不分大小寫）的待確認提議與已註冊專案、空白名稱或理由、不存在的目錄各被拒絕（go-mcp-tools: Datetime, project and send_file tool parity）
//	  Given 一個已註冊並啟用的專案 alpha、一個停用的專案 off，和真實的目錄
//	  When 提議 demo、再提議 DEMO、提議 alpha、空白名稱、空白理由、不存在的目錄、與停用專案同名的 off
//	  Then 第一次回提議 id 與解析後的路徑，資料列為 pending 且帶 +08:00 的建立時間；DEMO 回 ErrProposalPending；alpha 回「已經有一個註冊過的專案叫」；空白名稱與理由、不存在的目錄各回固定文字；off 因為停用而可以提議
func Test_ProposeProject(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "proposal.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	projects, proposals := NewProjectRepository(db), NewProjectProposalRepository(db)
	at := time.Date(2026, 11, 22, 14, 0, 0, 0, time.FixedZone("+08", 8*3600))
	for _, draft := range []project.Draft{{Name: "alpha", Path: t.TempDir(), Enabled: true}, {Name: "off", Path: t.TempDir(), Enabled: false}} {
		if _, err := projects.Create(ctx, draft, at); err != nil {
			t.Fatal(err)
		}
	}
	propose := command.NewProposeProject(projects, proposals, func() time.Time { return at })
	target := t.TempDir()

	first, firstErr := propose.Handle(ctx, "demo", target, "示範", "要放報告檔")
	_, pendingErr := propose.Handle(ctx, "DEMO", target, "", "再提一次")
	_, existsErr := propose.Handle(ctx, "alpha", target, "", "重複")
	_, noName := propose.Handle(ctx, "  ", target, "", "x")
	_, noReason := propose.Handle(ctx, "other", target, "", "  ")
	_, noDirectory := propose.Handle(ctx, "other", filepath.Join(target, "nope"), "", "x")
	disabled, disabledErr := propose.Handle(ctx, "off", target, "", "重新啟用")

	var row struct {
		Name, Path, Description, Reason, Status, CreatedAt string
	}
	rowErr := db.WithContext(ctx).Raw(`SELECT name, path, description, reason, status, created_at FROM project_proposals WHERE id = ?`, first.ID).Scan(&row).Error
	if firstErr != nil || first.ID == 0 || first.Name != "demo" || rowErr != nil || row.Status != "pending" || row.Description != "示範" || row.Reason != "要放報告檔" || row.CreatedAt != "2026-11-22 14:00:00+08:00" || row.Path != first.Path {
		t.Fatalf("first %+v %v, row %+v %v", first, firstErr, row, rowErr)
	}
	if !errors.Is(pendingErr, command.ErrProposalPending) || existsErr == nil || existsErr.Error() != `已經有一個註冊過的專案叫 "alpha" 了。` || noName != project.ErrEmptyName ||
		noReason == nil || noReason.Error() != "要說明為什麼要加這個專案，使用者才知道自己在同意什麼。" || noDirectory == nil || disabledErr != nil || disabled.ID == first.ID {
		t.Fatalf("errors: %v | %v | %v | %v | %v | %v", pendingErr, existsErr, noName, noReason, noDirectory, disabledErr)
	}
}
