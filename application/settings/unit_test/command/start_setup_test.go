package command_test

import (
	"context"
	"errors"
	"testing"

	"telebrain/application/settings/command"
	"telebrain/application/settings/dto"
	settingsdomain "telebrain/domain/settings"
)

// setupApplierFake answers an apply of unsaved settings: it calls store unless refusal is set.
type setupApplierFake struct {
	refusal  error
	received []settingsdomain.Config
}

func (applier *setupApplierFake) ApplyUnsaved(ctx context.Context, config settingsdomain.Config, store func(context.Context) error) error {
	applier.received = append(applier.received, config)
	if applier.refusal != nil {
		return applier.refusal
	}
	return store(ctx)
}

// Feature: 首次啟動
//
//	Scenario: 套用端拒絕就什麼都不存，原因原樣回傳（setup-wizard: Setup wizard steps and resume）
//	  Given 沒有設定的資料庫，套用端拒絕待存的設定
//	  When 儲存並啟動
//	  Then 沒有寫入、沒有標記待套用、首次儲存掛勾沒執行；錯誤就是套用端的原因
func Test_StartSetup_Handle_StoresNothingWhenRefused(t *testing.T) {
	refusal := errors.New("bot token 驗證失敗：Unauthorized")
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}}
	runtime := &fakeRuntime{isPortFree: true}
	hooks := 0
	handler := command.NewStartSetup(command.NewSaveConfig(repository, runtime).OnFirstSave(func() { hooks++ }), &setupApplierFake{refusal: refusal})

	_, err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: portConfig(8765)})

	if err == nil || err.Error() != refusal.Error() || repository.saved != nil || runtime.pendingCount != 0 || hooks != 0 {
		t.Fatalf("err %v saved %v pending %d hooks %d", err, repository.saved != nil, runtime.pendingCount, hooks)
	}
}

// Feature: 首次啟動
//
//	Scenario: 套用端接受的是合併、選好 port 的設定，寫入後回傳實際的 port（setup-wizard: Default port is taken）
//	  Given 沒有設定的資料庫，8765 被占用
//	  When 儲存並啟動
//	  Then 套用端收到 port 8766；寫入 port 8766、標記待套用、掛勾執行一次；回傳 8766
func Test_StartSetup_Handle_StoresWhatTheApplierAccepts(t *testing.T) {
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}}
	runtime := &fakeRuntime{isPortFree: true, busy: map[uint16]bool{8765: true}}
	applier := &setupApplierFake{}
	hooks := 0
	handler := command.NewStartSetup(command.NewSaveConfig(repository, runtime).OnFirstSave(func() { hooks++ }), applier)

	port, err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: portConfig(8765)})

	if err != nil || port != 8766 || len(applier.received) != 1 || applier.received[0].MCP.Port != 8766 {
		t.Fatalf("port %d err %v received %+v", port, err, applier.received)
	}
	if repository.saved == nil || repository.saved.MCP.Port != 8766 || runtime.pendingCount != 1 || hooks != 1 {
		t.Fatalf("saved %+v pending %d hooks %d", repository.saved, runtime.pendingCount, hooks)
	}
}

// Feature: 首次啟動
//
//	Scenario: 欄位驗證失敗時不問套用端
//	  Given 不合法的設定
//	  When 儲存並啟動
//	  Then 回欄位錯誤；套用端沒有被呼叫、沒有寫入
func Test_StartSetup_Handle_RejectsInvalidSettingsFirst(t *testing.T) {
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}}
	applier := &setupApplierFake{}
	handler := command.NewStartSetup(command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true}), applier)

	_, err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: portConfig(0)})

	var validation *dto.ValidationError
	if !errors.As(err, &validation) || len(applier.received) != 0 || repository.saved != nil {
		t.Fatalf("err %v received %d saved %v", err, len(applier.received), repository.saved != nil)
	}
}
