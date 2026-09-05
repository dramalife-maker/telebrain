## Problem

桌面設定頁「套用並重啟」在正常模式常失敗，錯誤為 MCP port 已被佔用。

## Root Cause

正常模式套用時舊 MCP listener 故意暫不拆（要先回 HTTP），但 `probe_normal_start` 仍對同一 port 做試綁，把本 process 自己佔用的位址誤判成外部衝突。

## Proposed Solution

預檢接受「本 process 目前佔用的 MCP port」；新設定 port 等於該位址時跳過試綁，只做設定載入與 `App` 建置預檢。port 變更時仍試綁新 port。設定模式（ephemeral、未佔正式 port）維持一律試綁。

## Success Criteria

- 正常模式、MCP port 未改：套用並重啟預檢通過，不因 self-bind 失敗
- 正常模式、改到空閒新 port：仍試綁新 port，佔用則失敗並回錯誤
- 設定模式套用：行為與現況一致（正式 port 可綁才通過）

## Impact

- Affected specs: `settings-web-ui`
- Affected code:
  - Modified: `src/main.rs`（`probe_normal_start` 與正常／設定模式套用呼叫處）、相關單元／整合測試若已有則更新
