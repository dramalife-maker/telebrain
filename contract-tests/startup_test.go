package contracttests

import (
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: 受測執行檔路徑
//
//	Scenario: 未設定 TELEBRAIN_BIN
//	  Given 環境變數 TELEBRAIN_BIN 為空
//	  When 解析受測執行檔路徑
//	  Then 錯誤訊息點名 TELEBRAIN_BIN
//
//	對應 openspec contract-tests: Contract test suite execution（Missing binary path）
func Test_ResolveBinPath_NamesVariable_Unset(t *testing.T) {
	verifies(t, "contract-tests", "Contract test suite execution")

	_, err := harness.ResolveBinPath(func(string) string { return "" })

	if err == nil || !strings.Contains(err.Error(), "TELEBRAIN_BIN") {
		t.Fatalf("error %v does not name TELEBRAIN_BIN", err)
	}
}

// Feature: 啟動與設定
//
//	Scenario: 空資料庫經設定 API 進入 running
//	  Given 空資料庫、setup 模式的執行檔與假 Telegram
//	  When 透過 PUT /settings/api/config 與 POST /settings/api/apply 套用設定
//	  Then /api/status 回報 mode running 與版本，設定讀回 source store 且 token 被遮罩
//
//	對應 openspec settings-web-ui: Config read and write with validation、
//	Apply and restart runtime in-process
func Test_Startup_ReachesRunning_FromEmptyDatabase(t *testing.T) {
	verifies(t, "settings-web-ui", "Config read and write with validation")
	verifies(t, "settings-web-ui", "Apply and restart runtime in-process")
	ctx, inst := startInstance(t)

	status, err := inst.Console.GetStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if status["ok"] != true || status["mode"] != "running" {
		t.Fatalf("GET /api/status: %v", status)
	}
	if version, _ := status["version"].(string); version == "" {
		t.Fatalf("status has no version: %v", status)
	}

	response := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/config", nil)
	if source := response.DecodeObject(t)["source"]; source != "store" {
		t.Fatalf("config source = %v, want store", source)
	}
	if strings.Contains(string(response.Body), harness.FakeBotToken) {
		t.Fatal("GET /settings/api/config returned the bot token unmasked")
	}
}

// Feature: 實例隔離
//
//	Scenario: 兩個測試各自擁有目錄、資料庫與 port
//	  Given 同時啟動兩個實例
//	  When 兩者都在運作並回應 /api/status
//	  Then 目錄、資料庫與 port 皆不同，測試結束後目錄被刪除
//
//	對應 openspec contract-tests: Contract test suite execution（Isolated instances）
func Test_Instances_AreIsolated_RunningTogether(t *testing.T) {
	verifies(t, "contract-tests", "Contract test suite execution")
	type instanceFootprint struct {
		directory string
		port      int
		database  string
	}
	var footprintsMutex sync.Mutex
	var footprints []instanceFootprint
	var allStarted sync.WaitGroup
	allStarted.Add(2)

	t.Run("running together", func(t *testing.T) {
		for _, name := range []string{"first", "second"} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				ctx, inst := startInstance(t)
				footprintsMutex.Lock()
				footprints = append(footprints, instanceFootprint{inst.Dir, inst.Port, inst.DBPath})
				footprintsMutex.Unlock()
				allStarted.Done()
				allStarted.Wait()
				if _, err := inst.Console.GetStatus(ctx); err != nil {
					t.Fatalf("%s instance status while both run: %v", name, err)
				}
			})
		}
	})

	if len(footprints) != 2 {
		t.Fatalf("recorded %d instances", len(footprints))
	}
	first, second := footprints[0], footprints[1]
	if first.directory == second.directory || first.port == second.port || first.database == second.database {
		t.Fatalf("instances share resources: %+v %+v", first, second)
	}
	for _, footprint := range footprints {
		if _, err := os.Stat(footprint.directory); !os.IsNotExist(err) {
			t.Fatalf("directory %s still exists after the test (err=%v)", footprint.directory, err)
		}
	}
}
