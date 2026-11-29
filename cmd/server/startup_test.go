package servercmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hostIn is a host whose executable is in directory and whose writability check is the real one.
func hostIn(directory string) hostEnvironment {
	return hostEnvironment{
		executable:    func() (string, error) { return filepath.Join(directory, "telebrain-desktop.exe"), nil },
		checkWritable: checkWritable,
	}
}

// Feature: 啟動旗標
//
//	Scenario: 系統匣版不帶旗標就進系統匣，主控台版維持前景，任一版帶 --tray 都進系統匣（desktop-double-click-tray: Tray mode activation）
//	  Given 建置預設值（系統匣版 "true"、主控台版空）與有無 --tray 旗標
//	  When 判斷是否進系統匣模式
//	  Then 系統匣版無旗標 → 系統匣；主控台版無旗標 → 前景；任一版 --tray → 系統匣；系統匣版明確 --tray=false → 前景
func Test_TrayRequested_Table(t *testing.T) {
	tests := []struct {
		name         string
		flagValue    bool
		flagChanged  bool
		buildDefault string
		want         bool
	}{
		{name: "tray build, no flag", buildDefault: "true", want: true},
		{name: "console build, no flag", buildDefault: "", want: false},
		{name: "console build, --tray", flagValue: true, flagChanged: true, want: true},
		{name: "tray build, --tray", flagValue: true, flagChanged: true, buildDefault: "true", want: true},
		{name: "tray build, --tray=false", flagChanged: true, buildDefault: "true", want: false},
		{name: "console build, --tray=false", flagChanged: true, want: false},
		{name: "unknown build default text", buildDefault: "yes", want: false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := trayRequested(testCase.flagValue, testCase.flagChanged, testCase.buildDefault); got != testCase.want {
				t.Fatalf("trayRequested = %v, want %v", got, testCase.want)
			}
		})
	}
}

// Feature: 啟動旗標
//
//	Scenario: 資料庫路徑的解析：位置參數優先，系統匣模式預設用執行檔旁的 telebrain.db，前景模式預設用工作目錄的 telebrain.db（desktop-double-click-tray: Tray mode activation）
//	  Given 位於暫存目錄的執行檔、有無 --tray、有無位置參數
//	  When 解析啟動選項
//	  Then 位置參數永遠優先；沒有位置參數時系統匣模式用執行檔所在目錄的 telebrain.db，前景模式用 telebrain.db；解析不會在目錄裡留下任何檔案
func Test_ResolveStartup_Table(t *testing.T) {
	directory := t.TempDir()
	tests := []struct {
		name      string
		tray      bool
		arguments []string
		wantTray  bool
		wantDB    string
	}{
		{name: "foreground default", wantDB: "telebrain.db"},
		{name: "foreground positional", arguments: []string{"my.db"}, wantDB: "my.db"},
		{name: "tray default is beside the executable", tray: true, wantTray: true, wantDB: filepath.Join(directory, "telebrain.db")},
		{name: "tray positional wins", tray: true, arguments: []string{"D:/data/x.db"}, wantTray: true, wantDB: "D:/data/x.db"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := resolveStartup(testCase.tray, testCase.arguments, hostIn(directory))

			if err != nil || got.Tray != testCase.wantTray || got.DBPath != testCase.wantDB {
				t.Fatalf("startup = %+v, err %v, want tray %v database %q", got, err, testCase.wantTray, testCase.wantDB)
			}
			if entries, _ := os.ReadDir(directory); len(entries) != 0 {
				t.Fatalf("resolving left files behind: %v", entries)
			}
		})
	}
}

// Feature: 啟動旗標
//
//	Scenario: 執行檔所在目錄不能寫入時系統匣模式回錯誤（點名目錄與原因）、不建立任何檔案，也不改用其他位置；有位置參數時不檢查（desktop-double-click-tray: Tray mode activation）
//	  Given 執行檔位於一個不存在（因此建不了檔案）的目錄
//	  When 系統匣模式沒有位置參數解析；另外有位置參數解析；前景模式解析
//	  Then 第一個回錯誤，訊息含該目錄與系統原因，目錄沒有被建立；另外兩個照常回傳
func Test_ResolveStartup_UnwritableExecutableDirectory(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "gone", "bin")

	_, err := resolveStartup(true, nil, hostIn(missing))
	withPath, withPathErr := resolveStartup(true, []string{"x.db"}, hostIn(missing))
	foreground, foregroundErr := resolveStartup(false, nil, hostIn(missing))

	if err == nil || !strings.Contains(err.Error(), missing) {
		t.Fatalf("error = %v, want one naming %s", err, missing)
	}
	if _, statErr := os.Stat(missing); !os.IsNotExist(statErr) {
		t.Fatalf("the directory was created: %v", statErr)
	}
	if withPathErr != nil || withPath.DBPath != "x.db" || foregroundErr != nil || foreground.DBPath != "telebrain.db" {
		t.Fatalf("with path %+v (%v), foreground %+v (%v)", withPath, withPathErr, foreground, foregroundErr)
	}
}

// Feature: 啟動旗標
//
//	Scenario: 找不到執行檔位置時系統匣模式回錯誤（desktop-double-click-tray: Tray mode activation）
//	  Given 無法取得執行檔路徑的主機
//	  When 系統匣模式沒有位置參數解析
//	  Then 回錯誤
func Test_ResolveStartup_ExecutableUnknown(t *testing.T) {
	host := hostEnvironment{executable: func() (string, error) { return "", os.ErrNotExist }, checkWritable: checkWritable}

	if _, err := resolveStartup(true, nil, host); err == nil {
		t.Fatal("expected an error")
	}
}

// Feature: 啟動旗標
//
//	Scenario: 可寫入檢查用建立再刪除暫存檔判斷，通過後目錄裡沒有殘留（desktop-double-click-tray: Tray mode activation）
//	  Given 一個暫存目錄
//	  When 檢查可寫入
//	  Then 沒有錯誤且目錄仍是空的
func Test_CheckWritable_LeavesNothingBehind(t *testing.T) {
	directory := t.TempDir()

	err := checkWritable(directory)

	if entries, _ := os.ReadDir(directory); err != nil || len(entries) != 0 {
		t.Fatalf("err %v, leftovers %v", err, entries)
	}
}

// Feature: Double-click starts the tray build
//
//	Scenario: 由未解析的命令列判斷是不是系統匣啟動（go-desktop-shell: Early failure is visible）
//	  Given 建置預設值與原始命令列
//	  When 判斷是否為系統匣啟動
//	  Then 沒有 --tray 時用建置預設值；--tray 與 --tray=<布林> 以最後一個為準；"--" 之後與無法解讀的值不算
func Test_TrayLaunch_Table(t *testing.T) {
	tests := []struct {
		name         string
		arguments    []string
		buildDefault string
		want         bool
	}{
		{name: "tray build without arguments", buildDefault: "true", want: true},
		{name: "tray build with an unknown flag", arguments: []string{"--no-such-flag"}, buildDefault: "true", want: true},
		{name: "tray build asked for the foreground", arguments: []string{"--tray=false", "--no-such-flag"}, buildDefault: "true"},
		{name: "console build without arguments"},
		{name: "console build asked for the tray", arguments: []string{"--no-such-flag", "--tray"}, want: true},
		{name: "console build asked for the tray by value", arguments: []string{"--tray=1"}, want: true},
		{name: "the last flag wins", arguments: []string{"--tray", "--tray=false"}},
		{name: "after the end of flags", arguments: []string{"--", "--tray"}},
		{name: "a value that is not a boolean", arguments: []string{"--tray=maybe"}, buildDefault: "true", want: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := trayLaunch(test.arguments, test.buildDefault); got != test.want {
				t.Fatalf("trayLaunch(%q, %q) = %v, want %v", test.arguments, test.buildDefault, got, test.want)
			}
		})
	}
}
