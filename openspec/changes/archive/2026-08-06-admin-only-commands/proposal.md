## Why

現在只要是 `chat.allowed` 白名單裡的使用者，都能在允許的 chat 裡打任何 `/` 指令——`/project`、`/task`、`/bypass`、`/reset` 這些會動到專案、權限、session 的操作沒有再分層。使用者想要一個更嚴格的邊界：只有一個指定的 admin 能下指令，其他白名單成員仍然可以正常對話，但不能碰指令。

## What Changes

- `config.yaml` 的 `chat` 底下新增必填欄位 `admin_id: int`，全域唯一，不分 chat。**BREAKING**：現有 `config.yaml` 沒有這個欄位會直接載入失敗。
- config 載入時 fail fast 驗證：`admin_id` 必須至少出現在某一個 `chat.allowed.<chat_id>.user_ids` 裡，否則報錯拒絕啟動（避免 admin 設定錯誤、連一般訊息都進不來卻沒人發現）。
- `__main__.py` 的 `_route()` 在判斷訊息「長得像指令」（`commands.looks_like_command()` 成立）之後、分派給任何 `take_*` 解析函式之前，比對 `msg.sender_id` 與 `admin_id`：不相符時整則訊息靜默丟棄（只記 log，不回覆、不轉當一般對話送進大腦），行為比照現有 `chat-allowlist` 對白名單外訊息的靜默丟棄風格。
- 非 admin 使用者在允許的 chat 裡的一般對話（不是 `/` 開頭）完全不受影響，維持現行的 `chat.allowed.<chat_id>.user_ids` 規則。

## Non-Goals

- 不做「非 admin 用某些指令、admin 才能用其他指令」的分級權限——這次是全有全無：只有 admin 能用任何指令。
- 不改變 `chat.allowed.<chat_id>.user_ids` 既有的一般對話白名單語意；`admin_id` 是疊加在它之上的另一層，不取代它。
- 不新增「告訴使用者他沒有權限」的回應；沿用現有白名單的靜默丟棄風格。
- 不影響 `scheduler.py`、MCP 工具呼叫等非聊天觸發的路徑；只管透過 Telegram 收到的訊息。

## Capabilities

### Modified Capabilities

- `chat-allowlist`: 新增一層「只有 `chat.admin_id` 能觸發 `/` 開頭的指令」的判斷；非 admin 的指令訊息在既有 chat／user／thread 白名單檢查之後、進入指令解析之前，被靜默丟棄。

## Impact

- Affected specs: chat-allowlist
- Affected code:
  - Modified:
    - src/telebrain/config.py
    - src/telebrain/__main__.py
    - config.example.yaml
