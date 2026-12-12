package command_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"telebrain/application/settings/command"
	"telebrain/application/settings/dto"
	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"
	"telebrain/entity"
)

func portConfig(port uint16) settingsdomain.Config {
	config := buildValidConfig()
	config.MCP.Port = port
	return config
}

// Feature: 首次啟動自動選 port
//
//	Scenario: 首次儲存時設定的 port 綁不到就換範圍內第一個可用的（setup-wizard: Default port is taken）
//	  Given 資料庫沒有設定或讀到無效設定，各種占用情形
//	  When 儲存
//	  Then port 可用時照存；被占時存範圍內第一個可用的
func Test_SaveConfig_Handle_PicksAFreePort_FirstStart(t *testing.T) {
	tests := []struct {
		name      string
		state     settingsdomain.LoadState
		requested uint16
		busy      map[uint16]bool
		want      uint16
	}{
		{name: "default free", state: settingsdomain.LoadStateEmpty, requested: 8765, want: 8765},
		{name: "default taken", state: settingsdomain.LoadStateEmpty, requested: 8765, busy: map[uint16]bool{8765: true}, want: 8766},
		{name: "two taken, 8767 and 8768 belong to other listeners", state: settingsdomain.LoadStateEmpty, requested: 8765, busy: map[uint16]bool{8765: true, 8766: true}, want: 8769},
		{name: "invalid stored settings", state: settingsdomain.LoadStateInvalid, requested: 8765, busy: map[uint16]bool{8765: true}, want: 8766},
		{name: "another port taken", state: settingsdomain.LoadStateEmpty, requested: 9100, busy: map[uint16]bool{9100: true}, want: 8765},
		{name: "another port free", state: settingsdomain.LoadStateEmpty, requested: 9100, want: 9100},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			repository := &memoryRepository{result: settingsdomain.LoadResult{State: testCase.state}}
			handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true, busy: testCase.busy})

			err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: portConfig(testCase.requested)})

			if err != nil || repository.saved == nil || repository.saved.MCP.Port != testCase.want {
				t.Fatalf("err %v saved %+v", err, repository.saved)
			}
		})
	}
}

// Feature: 首次啟動自動選 port
//
//	Scenario: 範圍全滿就拒絕並說明（setup-wizard: Free MCP port on first start）
//	  Given 沒有任何 port 可綁
//	  When 首次儲存
//	  Then mcp.port 的錯誤訊息點名 8765 到 8865，沒有寫入
func Test_SaveConfig_Handle_RejectsAFullRange_FirstStart(t *testing.T) {
	repository := &memoryRepository{}
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: false})

	err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: portConfig(8765)})

	var validation *dto.ValidationError
	if !errors.As(err, &validation) || len(validation.Fields) != 1 || validation.Fields[0].Field != "mcp.port" {
		t.Fatalf("err = %v", err)
	}
	if message := validation.Fields[0].Message; !strings.Contains(message, "8765") || !strings.Contains(message, "8865") || repository.saved != nil {
		t.Fatalf("message %q saved %+v", message, repository.saved)
	}
}

// Feature: 首次啟動自動選 port
//
//	Scenario: 已有設定時不自動換 port
//	  Given 已儲存的設定，要改成被占用的 port
//	  When 儲存
//	  Then 回 mcp.port 錯誤，沒有寫入
func Test_SaveConfig_Handle_KeepsRejectingABusyPort_StoredSettings(t *testing.T) {
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: portConfig(9100)}}
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true, busy: map[uint16]bool{9200: true}})

	err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: portConfig(9200)})

	if field := firstFieldOf(t, err); field != "mcp.port" || repository.saved != nil {
		t.Fatalf("field %q saved %+v", field, repository.saved)
	}
}

type statusFake runtimedomain.Snapshot

func (status statusFake) Snapshot() runtimedomain.Snapshot { return runtimedomain.Snapshot(status) }

type applierFake struct {
	count int
	err   error
}

func (applier *applierFake) Apply(context.Context) error {
	applier.count++
	return applier.err
}

func conflictOn(port uint16) statusFake {
	return statusFake{Mode: entity.ModeSetup, OccupiedPort: &port}
}

// Feature: 設定模式的一鍵換 port
//
//	Scenario: 寫入第一個可用的 port 並套用（setup-wizard: Port conflict in setup mode）
//	  Given 因 8765 被占用而在設定模式
//	  When 換用空的 port
//	  Then 8766 寫入設定、其他設定不變、標記待套用並套用一次
func Test_UseFreePort_Handle_StoresAndApplies(t *testing.T) {
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: portConfig(8765)}}
	runtime := &fakeRuntime{isPortFree: true, busy: map[uint16]bool{8765: true}}
	applier := &applierFake{}

	port, err := command.NewUseFreePort(repository, runtime, conflictOn(8765), applier).Handle(context.Background())

	if err != nil || port != 8766 || applier.count != 1 || runtime.pendingCount != 1 {
		t.Fatalf("port %d err %v applied %d pending %d", port, err, applier.count, runtime.pendingCount)
	}
	if saved := repository.saved; saved == nil || saved.MCP.Port != 8766 || saved.Chat.Token != "123456:ABCDEFGH" || saved.MCP.Token != "mcp-token" {
		t.Fatalf("saved = %+v", saved)
	}
}

// Feature: 設定模式的一鍵換 port
//
//	Scenario: 換 port 時跳過 Mini App 與外部 MCP 入口的 port（external-mcp-gateway: Gateway listener is separate and off by default）
//	  Given 8765 與 8766 被占用、8767 是 Mini App、8768 是外部入口
//	  When 換用空的 port
//	  Then 寫入 8769
func Test_UseFreePort_Handle_SkipsThePortsOfTheOtherListeners(t *testing.T) {
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: portConfig(8765)}}
	runtime := &fakeRuntime{isPortFree: true, busy: map[uint16]bool{8765: true, 8766: true}}

	port, err := command.NewUseFreePort(repository, runtime, conflictOn(8765), &applierFake{}).Handle(context.Background())

	if err != nil || port != 8769 {
		t.Fatalf("port %d, err %v", port, err)
	}
}

// Feature: 設定模式的一鍵換 port
//
//	Scenario: 沒有 port 衝突、範圍全滿、套用被拒
//	  Given 執行中、因其他原因在設定模式、全部 port 被占、套用失敗
//	  When 換用空的 port
//	  Then 前三種不寫入也不套用並回對應錯誤；套用失敗時回該錯誤
func Test_UseFreePort_Handle_Failures(t *testing.T) {
	occupied := uint16(8765)
	rejected := errors.New("rejected")
	tests := []struct {
		name       string
		status     statusFake
		isPortFree bool
		applyErr   error
		want       error
		saves      bool
	}{
		{name: "running", status: statusFake{Mode: entity.ModeRunning, OccupiedPort: &occupied}, isPortFree: true, want: command.ErrNoPortConflict},
		{name: "setup for another reason", status: statusFake{Mode: entity.ModeSetup}, isPortFree: true, want: command.ErrNoPortConflict},
		{name: "no free port", status: conflictOn(8765), want: command.ErrNoFreePort},
		{name: "apply rejected", status: conflictOn(8765), isPortFree: true, applyErr: rejected, want: rejected, saves: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: portConfig(8765)}}
			applier := &applierFake{err: testCase.applyErr}

			_, err := command.NewUseFreePort(repository, &fakeRuntime{isPortFree: testCase.isPortFree}, testCase.status, applier).Handle(context.Background())

			if !errors.Is(err, testCase.want) || (repository.saved != nil) != testCase.saves || (applier.count == 1) != testCase.saves {
				t.Fatalf("err %v saved %v applied %d", err, repository.saved != nil, applier.count)
			}
		})
	}
}

// Feature: 首次啟動
//
//	Scenario: 只有首次儲存成功後執行首次啟動的掛勾
//	  Given 首次儲存成功、首次儲存驗證失敗、已有設定時儲存
//	  When 儲存
//	  Then 掛勾只在第一種執行一次
func Test_SaveConfig_Handle_RunsTheFirstSaveHook(t *testing.T) {
	count := 0
	run := func(state settingsdomain.LoadState, config settingsdomain.Config) {
		repository := &memoryRepository{result: settingsdomain.LoadResult{State: state, Config: portConfig(9100)}}
		_ = command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true}).OnFirstSave(func() { count++ }).
			Handle(context.Background(), dto.SaveConfigInput{Config: config})
	}

	run(settingsdomain.LoadStateEmpty, portConfig(9100))
	afterFirst := count
	run(settingsdomain.LoadStateEmpty, portConfig(0))
	run(settingsdomain.LoadStateLoaded, portConfig(9100))

	if afterFirst != 1 || count != 1 {
		t.Fatalf("after first %d, total %d", afterFirst, count)
	}
}
