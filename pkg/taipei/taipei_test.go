package taipei_test

import (
	"testing"
	"time"

	"pkg/taipei"
)

// Feature: 固定台灣時區
//
//	Scenario: 任何時刻轉成台灣時間（go-time-model: Taiwan time only）
//	  Given 一個 UTC 時刻 2026-11-20 17:30
//	  When 呼叫 In 與格式化
//	  Then 得到 2026-11-21 01:30 +08:00，Now 的位移也是 +8 小時
func Test_In_ConvertsToTaiwanTime(t *testing.T) {
	instant := time.Date(2026, 11, 20, 17, 30, 0, 0, time.UTC)

	local := taipei.In(instant)
	_, offset := taipei.Now().Zone()

	if got := local.Format("2006-01-02 15:04:05-07:00"); got != "2026-11-21 01:30:00+08:00" || !local.Equal(instant) {
		t.Fatalf("In = %s", got)
	}
	if offset != 8*60*60 {
		t.Fatalf("offset = %d", offset)
	}
}
