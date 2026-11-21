package desktop_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"telebrain/services/desktop"
)

// serveOnLoopback is a stand-in for the server: it holds a loopback port, and after its context ends it
// spends cleanup closing the port the way the real shutdown ends sessions and the HTTP service.
func serveOnLoopback(address chan<- string, cleanup time.Duration) func(context.Context) error {
	return func(ctx context.Context) error {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return err
		}
		address <- listener.Addr().String()
		<-ctx.Done()
		time.Sleep(cleanup)
		return listener.Close()
	}
}

func portIsFree(address string) bool {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return false
	}
	_ = listener.Close()
	return true
}

// Feature: 結束流程
//
//	Scenario: 結束要求停止服務、釋放 port，並在逾時內返回（go-desktop-shell: Graceful shutdown from tray）
//	  Given 佔著一個 loopback port 的服務，收尾需要 200 毫秒
//	  When 呼叫 Shutdown（系統匣結束與 Ctrl+C 共用的函式）
//	  Then 回傳 nil，且發生在逾時之前，服務已返回、port 已釋放
func Test_Lifecycle_Shutdown_StopsTheServiceAndReleasesThePort(t *testing.T) {
	address := make(chan string, 1)
	lifecycle := desktop.StartLifecycle(t.Context(), serveOnLoopback(address, 200*time.Millisecond))
	bound := <-address

	begun := time.Now()
	err := lifecycle.Shutdown(5 * time.Second)

	if err != nil || time.Since(begun) > 4*time.Second {
		t.Fatalf("Shutdown = %v after %v", err, time.Since(begun))
	}
	if !portIsFree(bound) {
		t.Fatalf("%s is still held", bound)
	}
	select {
	case <-lifecycle.Done():
	default:
		t.Fatal("the service did not return")
	}
}

// Feature: 結束流程
//
//	Scenario: 收尾超過逾時就放棄等待（go-desktop-shell: Graceful shutdown from tray）
//	  Given 收到結束要求後仍不返回的服務
//	  When 以 300 毫秒的逾時呼叫 Shutdown
//	  Then 在逾時附近回傳 ErrShutdownTimeout
func Test_Lifecycle_Shutdown_GivesUpAtTheTimeout(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	lifecycle := desktop.StartLifecycle(t.Context(), func(context.Context) error {
		<-release
		return nil
	})

	begun := time.Now()
	err := lifecycle.Shutdown(300 * time.Millisecond)

	if !errors.Is(err, desktop.ErrShutdownTimeout) || time.Since(begun) > 3*time.Second {
		t.Fatalf("Shutdown = %v after %v", err, time.Since(begun))
	}
}

// Feature: 結束流程
//
//	Scenario: 服務自己出錯結束時，錯誤由 Err 回報（go-desktop-shell: Graceful shutdown from tray）
//	  Given 啟動即失敗的服務
//	  When 等待 Done
//	  Then Done 關閉、Err 是該錯誤；之後的 Shutdown 回傳同一個錯誤
func Test_Lifecycle_ServiceFailure_IsReported(t *testing.T) {
	failure := errors.New("cannot start")
	lifecycle := desktop.StartLifecycle(t.Context(), func(context.Context) error { return failure })

	select {
	case <-lifecycle.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("Done was not closed")
	}

	if !errors.Is(lifecycle.Err(), failure) || !errors.Is(lifecycle.Shutdown(time.Second), failure) {
		t.Fatalf("Err = %v", lifecycle.Err())
	}
}

// Feature: 結束流程
//
//	Scenario: 上層 context 結束（Ctrl+C）時服務一併停止（go-desktop-shell: Graceful shutdown from tray）
//	  Given 以可取消的 context 啟動的服務
//	  When 取消該 context
//	  Then Done 關閉且 port 已釋放
func Test_Lifecycle_ParentCancel_StopsTheService(t *testing.T) {
	parent, cancel := context.WithCancel(t.Context())
	address := make(chan string, 1)
	lifecycle := desktop.StartLifecycle(parent, serveOnLoopback(address, 0))
	bound := <-address

	cancel()

	select {
	case <-lifecycle.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the service kept running")
	}
	if !portIsFree(bound) {
		t.Fatalf("%s is still held", bound)
	}
}
