package servercmd

import (
	"path/filepath"
	"testing"
)

// Feature: 啟動旗標
//
//	Scenario: --tray 與資料庫路徑的解析（go-desktop-shell: Tray mode activation）
//	  Given 有無 --tray、有無位置參數資料庫路徑、有無 %APPDATA%
//	  When 解析啟動選項
//	  Then 位置參數永遠優先；沒有位置參數時前景模式用 telebrain.db，系統匣模式用 %APPDATA%\telebrain\telebrain.db；系統匣模式沒有位置參數也沒有 APPDATA 是錯誤
func Test_ResolveStartup_Table(t *testing.T) {
	appData := filepath.Join("C:", "Users", "me", "AppData", "Roaming")
	tests := []struct {
		name      string
		tray      bool
		arguments []string
		appData   string
		wantTray  bool
		wantDB    string
		wantError bool
	}{
		{name: "foreground default", wantDB: "telebrain.db"},
		{name: "foreground positional", arguments: []string{"my.db"}, wantDB: "my.db"},
		{name: "tray default", tray: true, appData: appData, wantTray: true, wantDB: filepath.Join(appData, "telebrain", "telebrain.db")},
		{name: "tray positional wins", tray: true, arguments: []string{"D:/data/x.db"}, appData: appData, wantTray: true, wantDB: "D:/data/x.db"},
		{name: "tray positional without appdata", tray: true, arguments: []string{"x.db"}, wantTray: true, wantDB: "x.db"},
		{name: "tray without appdata and positional", tray: true, wantError: true},
		{name: "foreground ignores appdata", appData: appData, wantDB: "telebrain.db"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := resolveStartup(testCase.tray, testCase.arguments, testCase.appData)

			if (err != nil) != testCase.wantError {
				t.Fatalf("err = %v, wantError %v", err, testCase.wantError)
			}
			if err == nil && (got.Tray != testCase.wantTray || got.DBPath != testCase.wantDB) {
				t.Fatalf("startup = %+v, want tray %v database %q", got, testCase.wantTray, testCase.wantDB)
			}
		})
	}
}
