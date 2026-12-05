## Why

`inbox-proactive-advice` 的 Scenario「Tool restrictions reach the adapter session」要求 ClaudeCode 分析 session 的 `session/new` 帶 `_meta.claudeCode.options` 的 `tools=[]`、`disallowedTools=["*"]`、`settingSources=[]`，但 Go 版沒有實作（Rust 改寫時漏掉；五號 2026-12-05 查到）。分析 session 讀的是不受信任的收件匣內容，目前只靠「不掛 MCP」與「權限一律拒絕＋ask=["*"]」；已知 Claude 綁目錄時讀檔可能不徵詢（`.claude/docs/problems/untrusted-turn-gate-gaps.md`），所以要補回第三道：直接拿掉內建工具。擁有者 2026-12-05 同意。

## What Changes

- `IsolatedAnalysis` 的 ClaudeCode session 在 `session/new` 的 `_meta.claudeCode.options` 加入 `tools`、`disallowedTools`、`settingSources=[]`，與既有 `settings.permissions.ask=["*"]` 合併。
  - 沒有圖片的分析 turn：`tools=[]`、`disallowedTools=["*"]`。
  - 帶圖片的分析 turn（`IsolatedTurn.Images` 非空）：只留讀圖需要的最少工具，其餘一律 disallow；確切做法見 design。
- 不支援這組選項的分析 profile 照現行規則在開 session 前拒絕。
- 這是補齊既有需求的實作，不改規格文字。

## Non-Goals

- 不改主聊天、建議討論、排程 session 的工具。
- 不做 OS sandbox。
- 不改 Codex 的隔離分析（已有 `IsolatedAnalysis` 處理）。

## Impact

- Affected code: services/agent/acp/profile.go, services/agent/acp/backend.go, services/agent/acp 測試, services/agent/isolated.go（必要時）
