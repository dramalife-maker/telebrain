package mcpgateway_test

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"telebrain/services/mcpgateway"
)

// exchange sends one HTTP/1.1 request that asks to keep the connection and returns the status of the response and whether
// it announces the close of the connection; an empty origin or token sends no such header, and reader is left after the body.
func (f *fixture) exchange(t *testing.T, connection net.Conn, reader *bufio.Reader, origin, path, host, token, body string) (status int, closes bool) {
	t.Helper()
	request := "POST " + path + " HTTP/1.1\r\nHost: " + host + "\r\nContent-Type: application/json\r\nAccept: application/json, text/event-stream\r\n" +
		"Content-Length: " + strconv.Itoa(len(body)) + "\r\n"
	if origin != "" {
		request += "Origin: " + origin + "\r\n"
	}
	if token != "" {
		request += "Authorization: Bearer " + token + "\r\n"
	}
	_ = connection.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(connection, request+"\r\n"+body); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(reader, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if _, err := io.ReadAll(response.Body); err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, response.Close
}

func (f *fixture) dial(t *testing.T) (net.Conn, *bufio.Reader) {
	t.Helper()
	connection, err := net.Dial("tcp", f.server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	return connection, bufio.NewReader(connection)
}

// Feature: 外部 MCP 入口的檢查
//
//	Scenario: 被拒絕的回應帶 Connection: close 並關閉連線（external-mcp-gateway: Gateway checks path, host, token, rate and size）
//	  Given 一個啟用的 client 與一個已用完額度的 client
//	  When 以各種會被拒絕的請求要求保持連線
//	  Then 回應帶 Connection: close，伺服器關閉連線
//
// spectra-scenario: external-mcp-gateway / Refused request closes its connection
func Test_Gateway_ClosesTheConnectionOfARefusedRequest_Table(t *testing.T) {
	f := newFixture(t)
	valid, busy := f.client(t, "claude"), f.client(t, "muse")
	for range mcpgateway.RateLimit {
		f.status(t, "/mcp", allowedHost, busy, initialize)
	}
	tests := []struct {
		name, origin, path, host, token, body string
		want                                  int
	}{
		{"path", "", "/api/status", allowedHost, valid, initialize, 404},
		{"host", "", "/mcp", "other.example", valid, initialize, 421},
		{"origin", "https://example.com", "/mcp", allowedHost, valid, initialize, 403},
		{"token", "", "/mcp", allowedHost, "", initialize, 401},
		{"rate", "", "/mcp", allowedHost, busy, initialize, 429},
		{"size", "", "/mcp", allowedHost, valid, strings.Repeat("x", mcpgateway.MaxBodyBytes+1), 413},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			connection, reader := f.dial(t)

			status, closes := f.exchange(t, connection, reader, test.origin, test.path, test.host, test.token, test.body)
			_, after := reader.ReadByte()

			if status != test.want || !closes || after != io.EOF {
				t.Fatalf("status %d, close %v, then %v", status, closes, after)
			}
		})
	}
}

// Feature: 外部 MCP 入口的檢查
//
//	Scenario: 通過的請求保留連線（external-mcp-gateway: Gateway checks path, host, token, rate and size）
//	  Given 一個啟用的 client
//	  When 在同一條連線上送兩次 initialize
//	  Then 兩次都 200 且不帶 Connection: close
func Test_Gateway_KeepsTheConnectionOfAServedRequest(t *testing.T) {
	f := newFixture(t)
	token := f.client(t, "claude")
	connection, reader := f.dial(t)

	first, firstCloses := f.exchange(t, connection, reader, "", "/mcp", allowedHost, token, initialize)
	second, secondCloses := f.exchange(t, connection, reader, "", "/mcp", allowedHost, token, initialize)

	if first != http.StatusOK || firstCloses || second != http.StatusOK || secondCloses {
		t.Fatalf("first %d close %v, second %d close %v", first, firstCloses, second, secondCloses)
	}
}
