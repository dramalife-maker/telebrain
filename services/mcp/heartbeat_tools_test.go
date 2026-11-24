package mcp_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"telebrain/services/mcp"
)

// Feature: 心跳清單工具
//
//	Scenario: heartbeat_list／add／remove 在 HEARTBEAT.md 上運作：缺檔時列出「空的」，新增建出帶標題的新檔，重複與空白被拒，可用編號或原文移除，找不到不改檔，檔案寫入沒有留下暫存檔（go-heartbeat-followups: Heartbeat parity）
//	  Given 工作目錄裡沒有 HEARTBEAT.md
//	  When 列出、加入兩項（含重複與空白）、列出、以編號與原文移除、移除不存在的 5
//	  Then 文字與 Rust 相同；檔案先是「# Heartbeat\n- watch deploys\n」，最後只剩被留下的項目；沒有 .tmp 檔
func Test_HeartbeatTools(t *testing.T) {
	directory := t.TempDir()
	tools, _, _ := generalTools(t, "Asia/Taipei", nil)
	tools.WithHeartbeat(directory)
	path := filepath.Join(directory, "HEARTBEAT.md")

	empty := tools.HeartbeatList(t.Context())
	created := tools.HeartbeatAdd(t.Context(), mcp.HeartbeatAddArguments{Text: "watch deploys"})
	afterCreate, _ := os.ReadFile(path)
	added := tools.HeartbeatAdd(t.Context(), mcp.HeartbeatAddArguments{Text: "  check new PRs  "})
	duplicate := tools.HeartbeatAdd(t.Context(), mcp.HeartbeatAddArguments{Text: "watch deploys"})
	blank := tools.HeartbeatAdd(t.Context(), mcp.HeartbeatAddArguments{Text: "   "})
	listed := tools.HeartbeatList(t.Context())
	byNumber := tools.HeartbeatRemove(t.Context(), mcp.HeartbeatRemoveArguments{Item: "1"})
	unknown := tools.HeartbeatRemove(t.Context(), mcp.HeartbeatRemoveArguments{Item: "5"})
	byText := tools.HeartbeatRemove(t.Context(), mcp.HeartbeatRemoveArguments{Item: "check new PRs"})
	last, _ := os.ReadFile(path)
	leftovers, _ := filepath.Glob(filepath.Join(directory, "*.tmp"))

	if empty != "目前沒有心跳清單項目（清單是空的）。" || created != "已加入心跳清單：watch deploys" || string(afterCreate) != "# Heartbeat\n- watch deploys\n" {
		t.Fatalf("empty %q, created %q, file %q", empty, created, afterCreate)
	}
	if added != "已加入心跳清單：check new PRs" || duplicate != "心跳清單已有這一項：watch deploys" || !strings.HasPrefix(blank, "錯誤：") || listed != "1. watch deploys\n2. check new PRs" {
		t.Fatalf("added %q, duplicate %q, blank %q, listed %q", added, duplicate, blank, listed)
	}
	if byNumber != "已從心跳清單移除：watch deploys" || unknown != `錯誤：找不到清單項目 "5"。` || byText != "已從心跳清單移除：check new PRs" || string(last) != "# Heartbeat\n" || len(leftovers) != 0 {
		t.Fatalf("remove %q / %q / %q, file %q, leftovers %v", byNumber, unknown, byText, last, leftovers)
	}
}

// Feature: 心跳清單工具
//
//	Scenario: 沒有設定清單路徑時，工具回「心跳清單檔案路徑未設定」（go-heartbeat-followups: Heartbeat parity）
//	  Given 沒有呼叫 WithHeartbeat 的工具
//	  When 列出
//	  Then 回「錯誤：心跳清單檔案路徑未設定。」
func Test_HeartbeatTools_WithoutAPath(t *testing.T) {
	tools, _, _ := generalTools(t, "Asia/Taipei", nil)

	if got := tools.HeartbeatList(t.Context()); got != "錯誤：心跳清單檔案路徑未設定。" {
		t.Fatalf("list = %q", got)
	}
}
