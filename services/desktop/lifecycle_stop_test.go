package desktop_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"telebrain/services/desktop"
)

// Feature: 結束流程
//
//	Scenario: 只有「因為被要求停止而取消」算正常結束（go-desktop-shell: Shutdown during startup is a clean exit）
//	  Given 服務在啟動途中被 Shutdown 或上層 context（帶取消原因，像結束訊號）取消，或沒有人要求停止
//	  When 服務回傳各種錯誤
//	  Then 被要求停止且錯誤只是那次取消時，Err 與 Shutdown 都是 nil；其他錯誤原樣回報
func Test_Lifecycle_ErrorOfARequestedStop_Table(t *testing.T) {
	signalCause := errors.New("interrupt signal received")
	failure := errors.New("telegram getMe: Unauthorized")
	canceled := func(ctx context.Context) error { return fmt.Errorf("telegram hello: %w", ctx.Err()) }
	byCause := func(ctx context.Context) error { return fmt.Errorf("telegram hello: %w", context.Cause(ctx)) }
	tests := []struct {
		name string
		// stop is how the stop is asked for; empty means nobody asks and the service returns by itself.
		stop   string
		result func(ctx context.Context) error
		want   error
	}{
		{name: "shutdown, canceled", stop: "shutdown", result: canceled},
		{name: "signal, canceled", stop: "signal", result: canceled},
		{name: "signal, canceled with its cause", stop: "signal", result: byCause},
		{name: "shutdown, a real failure", stop: "shutdown", result: func(context.Context) error { return failure }, want: failure},
		{name: "signal, a real failure", stop: "signal", result: func(context.Context) error { return failure }, want: failure},
		{name: "no stop asked, a cancellation of its own", result: func(context.Context) error { return fmt.Errorf("inner: %w", context.Canceled) }, want: context.Canceled},
		{name: "no stop asked, a real failure", result: func(context.Context) error { return failure }, want: failure},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			parent, signal := context.WithCancelCause(t.Context())
			defer signal(nil)
			lifecycle := desktop.StartLifecycle(parent, func(ctx context.Context) error {
				if testCase.stop != "" {
					<-ctx.Done()
				}
				return testCase.result(ctx)
			})
			switch testCase.stop {
			case "signal":
				signal(signalCause)
				<-lifecycle.Done()
			case "":
				<-lifecycle.Done()
			}

			stopped := lifecycle.Shutdown(5 * time.Second)

			if testCase.want == nil {
				if stopped != nil || lifecycle.Err() != nil {
					t.Fatalf("Shutdown %v, Err %v", stopped, lifecycle.Err())
				}
				return
			}
			if !errors.Is(stopped, testCase.want) || !errors.Is(lifecycle.Err(), testCase.want) {
				t.Fatalf("Shutdown %v, Err %v", stopped, lifecycle.Err())
			}
		})
	}
}
