package desktop_test

import (
	"errors"
	"testing"

	"telebrain/services/desktop"
)

// fakeRegistry is an in-memory registry key.
type fakeRegistry struct {
	values map[string]string
	err    error
}

func newFakeRegistry() *fakeRegistry { return &fakeRegistry{values: map[string]string{}} }

func (registry *fakeRegistry) Value(name string) (string, bool, error) {
	value, isSet := registry.values[name]
	return value, isSet, registry.err
}

func (registry *fakeRegistry) SetValue(name, value string) error {
	if registry.err != nil {
		return registry.err
	}
	registry.values[name] = value
	return nil
}

func (registry *fakeRegistry) DeleteValue(name string) error {
	if registry.err != nil {
		return registry.err
	}
	delete(registry.values, name)
	return nil
}

const executable = `C:\Program Files\telebrain\telebrain.exe`

// Feature: 登入時自動啟動
//
//	Scenario: 勾選寫入帶引號的執行檔路徑與 --tray，取消移除（go-desktop-shell: Auto-start on login）
//	  Given 空的登錄機碼與含空白的執行檔路徑
//	  When 勾選、再取消
//	  Then 勾選後 telebrain 值是「"路徑" --tray」且狀態為已啟用；取消後值被移除、狀態為未啟用；再取消一次不出錯
func Test_AutoStart_SetWritesAndRemovesTheValue(t *testing.T) {
	registry := newFakeRegistry()
	autoStart := desktop.NewAutoStart(registry, executable)

	setErr := autoStart.Set(true)
	enabledAfterSet, _ := autoStart.Enabled()
	written := registry.values["telebrain"]
	clearErr := autoStart.Set(false)
	enabledAfterClear, _ := autoStart.Enabled()
	secondClearErr := autoStart.Set(false)

	if setErr != nil || !enabledAfterSet || written != `"C:\Program Files\telebrain\telebrain.exe" --tray` {
		t.Fatalf("set: err %v, enabled %v, value %q", setErr, enabledAfterSet, written)
	}
	if clearErr != nil || enabledAfterClear || len(registry.values) != 0 || secondClearErr != nil {
		t.Fatalf("clear: err %v, enabled %v, values %v, second err %v", clearErr, enabledAfterClear, registry.values, secondClearErr)
	}
}

// Feature: 登入時自動啟動
//
//	Scenario: 啟動時勾選狀態反映登錄值（go-desktop-shell: Auto-start on login）
//	  Given 登錄機碼已有 telebrain 值，與沒有該值的另一個機碼
//	  When 讀取啟用狀態
//	  Then 有值是已啟用、沒有值是未啟用
func Test_AutoStart_Enabled_ReflectsTheRegistryValue(t *testing.T) {
	withValue := newFakeRegistry()
	withValue.values["telebrain"] = `"x.exe" --tray`

	on, onErr := desktop.NewAutoStart(withValue, executable).Enabled()
	off, offErr := desktop.NewAutoStart(newFakeRegistry(), executable).Enabled()

	if onErr != nil || offErr != nil || !on || off {
		t.Fatalf("on %v (%v), off %v (%v)", on, onErr, off, offErr)
	}
}

// Feature: 登入時自動啟動
//
//	Scenario: 登錄存取失敗時回錯誤（go-desktop-shell: Auto-start on login）
//	  Given 讀寫都失敗的登錄機碼
//	  When 勾選與讀取狀態
//	  Then 都回傳錯誤，不會假裝成功
func Test_AutoStart_RegistryFailure_IsAnError(t *testing.T) {
	registry := newFakeRegistry()
	registry.err = errors.New("access denied")
	autoStart := desktop.NewAutoStart(registry, executable)

	_, enabledErr := autoStart.Enabled()
	setErr := autoStart.Set(true)

	if enabledErr == nil || setErr == nil {
		t.Fatalf("errors: %v, %v", enabledErr, setErr)
	}
}
