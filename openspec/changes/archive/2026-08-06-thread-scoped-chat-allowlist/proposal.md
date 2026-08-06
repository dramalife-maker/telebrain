## Why

共用 Telegram 群組時，白名單只能限到 chat × user；bot 仍會處理該群所有 topic 的訊息。需要把收訊白名單細到 forum topic（thread），讓 bot 只在指定 topic 有作用。

## What Changes

- `chat.allowed` 每個 chat 可選設定 `thread_ids`：有設則只放行列在清單中的 topic；省略則行為與現況相同（該 chat 所有 thread，含 General）
- 收訊關卡在既有 chat → user 之後，再驗 thread；未放行靜默丟棄（僅本機 log）
- General（主話題）在設定中以 `null` 表示；不得用 Telegram API 的字面 `1` 當「允許主話題」的語意寫法
- `/task` 新開 topic：**不做**自動繼承；未寫進 `thread_ids` 的新 topic 一律不理
- 出站（`send_message` 等）仍不重驗白名單

## Capabilities

### New Capabilities

- `chat-allowlist`: 入站訊息／slash 指令的 chat × user ×（可選）thread 白名單，含靜默丟棄與設定語意

### Modified Capabilities

(none)

## Impact

- Affected specs: `chat-allowlist`（新）
- Affected code:
  - Modified: `src/telebrain/config.py`, `src/telebrain/chat/telegram.py`, `src/telebrain/__main__.py`, `config.example.yaml`, `tests/test_config.py`, `tests/test_telegram.py`, `tests/test_logging.py`, `tests/test_commands.py`
  - New: （視實作是否抽出純函式而定；預設不新增模組）
  - Removed: （none）
