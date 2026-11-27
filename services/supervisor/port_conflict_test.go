package supervisor_test

import (
	"net"
	"net/http"
	"strconv"
	"testing"
)

// useFreePortBody is the body of POST /settings/api/setup/use-free-port.
type useFreePortBody struct {
	OK    bool   `json:"ok"`
	Port  int    `json:"port"`
	Error string `json:"error"`
}

// Feature: 啟動時的 port 衝突
//
//	Scenario: 已存的 port 被占用時進入設定模式並可一鍵換 port（setup-wizard: Port conflict in setup mode）
//	  Given 已儲存的設定，其 port 被另一個監聽占用
//	  When 啟動後讀狀態，再呼叫換 port
//	  Then 狀態帶出被占用的 port；換成 8765–8865 內的 port 後在該 port 以執行模式服務，occupied_port 為 null
func Test_Supervisor_Run_OffersAFreePort_StoredPortTaken(t *testing.T) {
	telegram := newFakeTelegram(t, true)
	holder, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Close() })
	held := holder.Addr().(*net.TCPAddr).Port
	stored := buildSettingsConfig(held)
	harness := startSupervisorStored(t, telegram.server.URL, &stored, nil, nil, nil, nil)
	setupBase := harness.waitSetupBase(t)
	conflict := harness.waitMode(t, setupBase, "setup")

	switched := requestJSON[useFreePortBody](t, harness, http.MethodPost, setupBase+"/settings/api/setup/use-free-port", nil)

	if conflict.OccupiedPort == nil || *conflict.OccupiedPort != held {
		t.Fatalf("setup status = %+v, held %d", conflict, held)
	}
	if !switched.OK || switched.Port < 8765 || switched.Port > 8865 {
		t.Fatalf("switch = %+v", switched)
	}
	running := harness.waitMode(t, "http://127.0.0.1:"+strconv.Itoa(switched.Port), "running")
	if running.OccupiedPort != nil {
		t.Fatalf("running status = %+v", running)
	}
}

// Feature: 啟動時的 port 衝突
//
//	Scenario: 其他原因的設定模式不提供換 port
//	  Given 空資料庫
//	  When 讀狀態並呼叫換 port
//	  Then occupied_port 為 null，換 port 回 ok false 與原因
func Test_Supervisor_Run_RefusesAFreePort_FirstRun(t *testing.T) {
	telegram := newFakeTelegram(t, true)
	harness := startSupervisor(t, telegram.server.URL)
	setupBase := harness.waitSetupBase(t)
	status := harness.waitMode(t, setupBase, "setup")

	switched := requestJSON[useFreePortBody](t, harness, http.MethodPost, setupBase+"/settings/api/setup/use-free-port", nil)

	if status.OccupiedPort != nil || switched.OK || switched.Error == "" {
		t.Fatalf("status %+v switch %+v", status, switched)
	}
}
