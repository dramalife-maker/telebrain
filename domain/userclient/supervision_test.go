package userclient_test

import (
	"testing"

	"telebrain/domain/userclient"
)

// Feature: 使用者帳號連線監督
//
//	Scenario: 預算內的失敗不告警，成功歸零，連續失敗用盡預算才是 Exhausted（go-user-client: Long-lived receive produces observed messages）
//	  Given 預算 3 的監督器
//	  When 失敗一次、成功、連續失敗三次
//	  Then 事件依序是 Transient、Recovered、Transient、Transient、Exhausted；成功後失敗數歸零
func Test_Supervisor_BudgetCountsFailuresInARow(t *testing.T) {
	supervisor := userclient.NewSupervisor(userclient.DefaultFailureBudget)

	first := supervisor.Failure()
	recovered := supervisor.Success()
	afterSuccess := supervisor.Failures()
	second, third, fourth := supervisor.Failure(), supervisor.Failure(), supervisor.Failure()

	if first != userclient.Transient || recovered != userclient.Recovered || afterSuccess != 0 ||
		second != userclient.Transient || third != userclient.Transient || fourth != userclient.Exhausted || supervisor.Failures() != 3 {
		t.Fatalf("events %v %v %v %v %v", first, recovered, second, third, fourth)
	}
	if userclient.NewSupervisor(0).Failure() != userclient.Exhausted {
		t.Fatal("a budget below 1 must count as 1")
	}
}

// Feature: 使用者帳號收訊條件
//
//	Scenario: 旗標為真、session 有效、api_id 為正且 api_hash 非空白才啟動（go-user-client: Long-lived receive produces observed messages）
//	  Given 各種組合
//	  When 判斷是否啟動收訊
//	  Then 只有全部齊備的才啟動
func Test_ShouldReceive_Table(t *testing.T) {
	positive, zero := int32(12345), int32(0)
	tests := []struct {
		name       string
		configured bool
		apiID      *int32
		apiHash    string
		session    bool
		want       bool
	}{
		{name: "complete", configured: true, apiID: &positive, apiHash: "hash", session: true, want: true},
		{name: "not configured", apiID: &positive, apiHash: "hash", session: true},
		{name: "no session", configured: true, apiID: &positive, apiHash: "hash"},
		{name: "no api id", configured: true, apiHash: "hash", session: true},
		{name: "zero api id", configured: true, apiID: &zero, apiHash: "hash", session: true},
		{name: "blank hash", configured: true, apiID: &positive, apiHash: " \t ", session: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := userclient.ShouldReceive(testCase.configured, testCase.apiID, testCase.apiHash, testCase.session); got != testCase.want {
				t.Fatalf("ShouldReceive = %v, want %v", got, testCase.want)
			}
		})
	}
}
