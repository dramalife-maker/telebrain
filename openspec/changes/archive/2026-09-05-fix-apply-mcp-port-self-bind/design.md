## Context

「套用並重啟」在正常模式會先 `shutdown` 業務元件、保留 MCP listener 回 HTTP，再呼叫 `probe_normal_start` 試綁正式 port。試綁與現役 listener 同 port 時必敗。存檔驗證已有 `bound_by_us`；預檢沒有對等語意。

## Goals / Non-Goals

**Goals:**

- 正常模式套用、port 未變：預檢不因 self-bind 失敗
- port 改到其他值：仍試綁新 port
- 設定模式套用：維持試綁正式 port

**Non-Goals:**

- 不改 apply 的「先回 HTTP 再拆 listener」順序
- 不改存檔 `bound_by_us` 驗證本身
- 不處理他 process 真的佔用 port 的情況（仍應失敗）

## Decisions

### 預檢帶入 currently_bound_port

`probe_normal_start(db_path, currently_bound: Option<(host, port)>)`（或同等）。當載入後的 `config.mcp.port` 等於 `currently_bound` 的 port（且 host 語意為本 process 正式 MCP listen）時跳過 `bind_mcp_listener`；否則試綁。設定模式傳 `None`；正常模式套用傳目前正式 listen 的 `(SETTINGS_BIND_HOST, old_port)`。

### 失敗語意不變

新 port 被外部佔用、設定無效、`App::build` 失敗：仍回錯誤字串給設定頁。正常模式套用失敗後既有「bail／請重開」路徑不在本 change 重設計。

## Implementation Contract

- **Behavior**: 正常模式、相同 MCP port 套用時預檢可過；改 port 時仍探測新 port 可用性。
- **Interface**: `probe_normal_start` 增加「本 process 已佔用正式 MCP 位址」參數；呼叫端分別傳 `None`／`Some`。
- **Failure modes**: 外部佔用新 port → 既有「已被其他程式佔用」類錯誤；self-bind 不再回此錯。
- **Acceptance**: 單元測跳過條件（同 port 不 bind／異 port 會 bind）；既有 setup 路徑測試不回歸。
- **Scope in**: `src/main.rs` 預檢與套用呼叫、測試。
- **Scope out**: UI 文案、多實例、改 apply 時序。
