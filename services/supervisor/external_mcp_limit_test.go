package supervisor_test

import (
	"bufio"
	"io"
	"net"
	"strconv"
	"testing"
	"time"
)

// Feature: 外部 MCP 入口的監聽
//
//	Scenario: 同時連線上限 256（external-mcp-gateway: Gateway checks path, host, token, rate and size）
//	  Given 啟用的外部入口上開著 256 條連線
//	  When 第 257 條連線送出請求，之後關掉一條先前的連線
//	  Then 關掉之前沒有回應，關掉之後收到回應
func Test_Supervisor_ExternalMCP_ServesAtMost256Connections(t *testing.T) {
	gatewayPort := reservePort(t)
	_, customize := newExternalGatewayFixture(t)
	startWithGateway(t, gatewayConfig(reservePort(t), gatewayPort, true), customize)
	dial := func() net.Conn {
		connection, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(gatewayPort)), 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = connection.Close() })
		return connection
	}
	held := make([]net.Conn, 256)
	for index := range held {
		held[index] = dial()
	}
	waiting := dial()
	if _, err := io.WriteString(waiting, "GET /mcp HTTP/1.1\r\nHost: "+gatewayHost+"\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	reply := bufio.NewReader(waiting)

	_ = waiting.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	early, earlyErr := reply.ReadString('\n')
	_ = held[0].Close()
	_ = waiting.SetReadDeadline(time.Now().Add(5 * time.Second))
	late, lateErr := reply.ReadString('\n')

	if earlyErr == nil || lateErr != nil || late != "HTTP/1.1 401 Unauthorized\r\n" {
		t.Fatalf("before closing %q %v, after %q %v", early, earlyErr, late, lateErr)
	}
}
