package heartbeat

import (
	"testing"
	"time"
)

// Feature: 心跳回合
//
//	Scenario: 上一次執行期間到的 tick 直接丟掉（heartbeat: Heartbeat runs do not overlap）
//	  Given 一個已經到期、還沒取走的 tick
//	  When 上一次心跳剛結束
//	  Then 那個 tick 被丟掉，之後沒有可取的 tick；沒有到期的 tick 時什麼都不丟
//
// spectra-scenario: heartbeat / Slow run skips the next tick
// spectra-scenario: heartbeat / Missed ticks are not replayed
func Test_SkipMissed(t *testing.T) {
	ticks := make(chan time.Time, 1)
	ticks <- time.Now()

	dropped := skipMissed(ticks)
	again := skipMissed(ticks)

	if !dropped || again || len(ticks) != 0 {
		t.Fatalf("dropped %v, again %v, waiting %d", dropped, again, len(ticks))
	}
}
