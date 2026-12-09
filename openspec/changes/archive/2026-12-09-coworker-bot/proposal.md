## Why

擁有者 2026-12-08 想讓 telebrain 像 AI 同事：同事在群組 @Bot 就能問進度、規格。grill-me 已定案（Bot 帳號回答、只讀允許的記憶標籤、只有擁有者寫記憶、答不出轉擁有者、每群組每小時 20 次、實驗功能預設關），原型 `dist/proto/coworker-bot.html` 已確認。

現況調查（必須先處理的缺口）：
- 非主場聊天和擁有者共用同一顆 brain 與全部工具（todos、行事曆、收件匣、memory_add）。
- `isMainChat`（services/brain/brain.go:274-283）把「沒有話題的非主場聊天」也當主對話，會拿到 briefing、記憶清單、摘要與記憶通知。
- `send_message`／`send_file` 不檢查 chat_id（services/mcp/message_tools.go:36）。
- Claude Code 的原生讀檔與 Bash 一律放行（HomeGate），Codex 一般回合是 bypass sandbox。
- agent 看不到是誰在問（`Tag()` 只有 chat 與 thread）。

## What Changes

- 新實驗功能 `features.coworker_bot`（預設關）。
- `chat.allowed` 每筆新增 `kind`（`trusted`｜`coworker`，預設 trusted）與 `memory_tags`（同事群組可讀的記憶標籤）。
- 同事群組的 session：
  - 永遠不是主對話；只送同事群組專用開場說明，不送擁有者的 briefing、記憶清單、摘要、記憶通知。
  - 只能用 claude-code，原生工具全部關閉；MCP 只有 `memory_list`／`memory_get`／`memory_search`（限允許標籤、排除「習慣」）、`datetime_*` 與新工具 `ask_owner`。
  - 回覆只送回同一個群組（沒有 send_message／send_file）。
  - 每則訊息附發問者名字。
  - 一律要 @Bot 才回答；每群組每小時最多回答 20 次，超過回「我先休息一下，稍後再問」。
- 答不出來時呼叫 `ask_owner`：群組回「這個我不確定，已轉給 <稱呼>」，主場話題發通知（`↩ 回覆`、`🙈 不用回`）；擁有者回覆該通知後，Bot 把答案以「<稱呼> 回覆：…」貼回群組（回覆原提問），並提供「📝 記下來（<第一個可讀標籤>）」按鈕。
- 功能關閉時，同事群組的訊息一律不處理（不當成信任聊天）。
- 設定頁「允許的聊天」：類型切換、可讀標籤勾選（「習慣」不可選）、同事群組強制需要 mention；摘要列顯示「同事群組」與標籤。

## Non-Goals

- 同事寫入記憶、團隊共用記憶（之後另議）。
- 擷取群組裡沒 @Bot 的訊息。
- Codex 等非 claude-code agent 擔任同事群組 Bot。

## Capabilities

### New Capabilities

- `coworker-bot`：同事群組 Bot。

### Modified Capabilities

(none)

## Impact

- Affected specs: coworker-bot（新）
- Affected code:
  - 設定：domain/settings（config.go、validate.go、registry.go）、database/models/settings.go 與 migration（`chat_allowed` 新欄位）、database/repository/settings.go、views/js/settings/chat.js、實驗功能區
  - 路由與 session：services/telegram（allowlist）、services/conversation、services/brain（isMainChat、introduce、Tag、slot 選項）
  - 工具：services/mcp（新工具組與 `ask_owner`、記憶工具的標籤篩選）、services/agent/acp/profile.go（原生工具關閉）
  - 轉問：新表、home 通知與按鈕、回覆比對、貼回群組
  - 速率限制
- 測試與文件：contract-tests、scripts/test-views.cjs、AGENTS.md、.claude/docs/problems/untrusted-turn-gate-gaps.md、CHANGELOG.md