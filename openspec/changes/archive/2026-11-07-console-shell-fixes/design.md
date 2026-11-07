## Context

`console-shell`（已封存，程式碼在 `4fe5025`）的 `/spectra-review` 找到 1 個 Warning 與 3 個 Suggestion，另有 1 處範圍外的動畫問題。本變更在 `src/settings/page.html` 拆檔之前一次修完，讓 diff 留在單一檔案內。

`App::run` 的啟動順序：啟動 MCP listener → `wait_for_mcp_port` → `on_settings_ready` → `chat.start` → `chat.preflight` → `brain.start`。`supervise` 傳入的 `on_ready` 目前在清除 `settings_pending_apply` 的同時把 mode 設為 running。`App::run` 回傳 `Err` 時，`supervise` 會呼叫 `run_setup_mode`，它與完整 runtime 共用同一個旗標實例。

## Goals / Non-Goals

**Goals:**

- 啟動失敗轉入設定模式後，待套用旗標維持 true
- 啟動期間新儲存的設定不被清掉
- 狀態文字對比、模型字型、色票使用、減少動態都符合既有規格
- 刪除不再有作用的舊側欄 CSS，畫面不變

**Non-Goals:**

- 不改 `on_ready` 把 mode 設為 running 的時間點，也不改啟動失敗的處理流程
- 不改正常模式預檢失敗就結束 process 的行為
- 不修改已封存的 `2026-11-07-console-shell` 文件；更正記錄在本變更的 Decisions
- 不做 `page.html` 拆檔，也不改其他 console 頁面

## Decisions

### 啟動失敗時還原待套用旗標

**Supersedes**: console-shell / 待套用旗標存於 supervise 範圍的 AtomicBool

`on_ready` 以 `swap(false)` 清除旗標並記下舊值；`App::run` 回傳 `Err` 時，舊值為 true 就把旗標設回 true，舊值為 false 時不動旗標。清除放在 `on_ready`，所以啟動期間的 `PUT` 會把旗標設為 true 並保留；還原只會把 false 變成 true，不會覆蓋新值。

更正 `console-shell` 設計的兩處錯誤：`on_ready` 只代表 listener 就緒，不是完整 runtime 就緒；`chat.start` 與 `brain.start` 期間 listener 已在服務，可以收到 `PUT`。

取捨：啟動進行中旗標會短暫讀到 false，啟動失敗才回到 true。

替代方案：

- 把清除移到 `brain.start` 之後：啟動期間儲存的設定會被一起清掉，而那份設定並未載入。
- 用儲存次數與已套用次數兩個計數器比較：沒有短暫的 false，但要多改 `put_config`、`SettingsState` 與 `/api/status`，不值得為這段短暫窗口增加範圍。

### 以純函式包裝旗標的清除與還原

`src/main.rs` 新增 `take_pending_apply(&AtomicBool) -> bool` 與 `restore_pending_apply(&AtomicBool, bool)`，`on_ready` 與 `Err` 分支都呼叫它們。`App::run` 需要真實 Telegram 連線，單元測試無法驅動，所以把判斷邏輯做成可單獨測試的函式，整條路徑由隔離實例驗證。

`on_ready` 是 `Fn` closure，舊值以 `AtomicBool` 區域變數傳回 `supervise`。每一輪迴圈都要重設，避免沿用上一輪的值。

### 狀態文字改用 dirty-text 色票

`#settings-state[data-state=dirty]` 改用 `--dirty-text`，刪除被後續規則蓋掉的 `#shell-settings[data-state=dirty] { color: var(--warn) }`。`--warn` 保留給色點與月曆標記。

### 模型下拉選單套用等寬字型

選擇器改為 `.row select[id$="model"], .row select[data-f="model"]`，涵蓋 `f-brain.model`、`schedule-drawer-agent-model` 與 Agent 列的模型下拉。權重必須高於 `.row select` 的 `font-family: inherit`。頁面沒有 `db_path` 欄位，刪除該選擇器。

### 狀態膠囊改用色票變數並清除舊側欄規則

`#shell-settings` 的 pending、dirty 樣式改用 `--pending-*`、`--dirty-*`，`#shell-runtime[data-mode=setup]::before` 改用 `--warn`。

舊側欄規則包含基礎的 `nav.tools`、`.app-brand` 與 900px、640px 斷點內的對應規則，以及 `.top-bar` 系列中只為抵銷它們而存在的宣告。只刪除不影響計算樣式的規則，逐批以三種寬度確認。

### 捲動行為依減少動態設定

`add-todo-action` 點擊處理內的 `scrollIntoView` 以 `matchMedia('(prefers-reduced-motion: no-preference)')` 決定 `smooth` 或 `auto`。

## Implementation Contract

**行為**

| 情境 | `settings_pending_apply` |
|---|---|
| 新設定啟動成功 | false |
| 新設定在 `chat.start`、`preflight`、`brain.start` 失敗，轉入設定模式 | true |
| 啟動進行中，尚未有結果 | false |
| 啟動期間 `PUT` 成功，之後啟動成功 | true |
| 舊值為 false 的啟動失敗 | false |

`GET /api/status` 欄位不變。

**介面**

```rust
fn take_pending_apply(flag: &AtomicBool) -> bool;
fn restore_pending_apply(flag: &AtomicBool, previous: bool);
```

**失敗模式**

- `App::run` 在 `wait_for_mcp_port` 失敗：`on_ready` 未呼叫，旗標維持原值。
- `run_setup_mode` 內的套用失敗：行為不變。

**驗收**

- `cargo test`、`cargo clippy`、`node scripts/test-control-panel.cjs`
- 隔離實例：repo 外的暫存資料庫，以假 token 讓 `chat.start` 失敗，轉入設定模式後讀到 `settings_pending_apply: true`。不得使用 `telebrain.db` 或 8766 正式實例製造失敗。
- 真實後端 1440／1024／390 逐工具比對截圖，版面與修正前相同。

**範圍**

- 包含：Goals 列出的項目與對應測試。
- 不包含：Non-Goals 列出的項目；新的 API 欄位；資料庫變更。

## Risks / Trade-offs

- [啟動進行中旗標短暫為 false，頂部提示消失後又出現] → 只有啟動失敗時才看得到，接受
- [刪除舊 CSS 誤傷仍有作用的規則，例如窄版設定] → 只刪無作用的規則，並在 3 種寬度比對
- [假 token 的隔離驗證依賴連到 Telegram，連線失敗也會走同一條路徑] → 以 log 的設定模式原因確認實際走到 `chat.start` 失敗
- [`on_ready` 舊值跨迴圈殘留，下一輪失敗時誤還原] → 每輪迴圈開始前重設
