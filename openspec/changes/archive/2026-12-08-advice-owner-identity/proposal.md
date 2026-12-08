## Why

擁有者 2026-12-08 檢視主動建議的初次分析 prompt，發現：
- prompt 沒說 `outbound` 是擁有者本人，也沒有今天日期。
- 收訊時已判斷「@擁有者／回覆擁有者」（services/userclient/mapping.go:113-117），但結果沒存進紀錄，分析時看不到。
- 群組裡只叫名字（例如「Power 那邊要重做 mock」）的訊息不會被擷取（domain/inbox/capture.go:33 只收 @ 或回覆），AI 連看都看不到。

## What Changes

- 新設定 `inbox.owner_aliases`：擁有者列出別人對他的稱呼（最多 10 個，每個 2–20 字）。
- 擷取：白名單群組裡，對方訊息文字含任一稱呼（不分大小寫）也擷取，等同 @擁有者。
- 紀錄新增選填欄位 `to_owner`：`mention`（@ 擁有者）、`reply`（回覆擁有者）、`alias`（提到稱呼，附命中的稱呼）；只寫在新紀錄。
- 對話快照每行依 `to_owner` 加標記：`（@你）`、`（回覆你）`、`（提到你：<稱呼>）`；同一聊天裡有其他發言者名字包含該稱呼時改標 `（提到「<稱呼>」，群組裡有同名的人）`。
- 初次分析、重新評估、自動代問的 prompt：說明 `outbound` 是擁有者、`inbound` 是對方；附擁有者的顯示名稱、@帳號與稱呼清單，並說明只憑名字判斷要看上下文、以標記與 `outbound` 為準；附今天日期（台灣）。（重新評估已有 outbound 說明與日期，只補名稱與標記說明。）

## Non-Goals

- 補收舊訊息、回填舊紀錄的標記。
- 用 Telegram API 查群組成員名單。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-proactive-advice`：新增「Owner aliases widen group capture」「Snapshot lines mark messages addressed to the owner」「Analysis prompts identify the owner」。

## Impact

- Affected specs: inbox-proactive-advice
- Affected code:
  - 設定：domain/settings/registry.go、config.go（`inbox.owner_aliases`）、設定頁收件匣區
  - 收訊：services/userclient/mapping.go（擁有者顯示名稱、回覆擁有者判斷）、domain/inbox/capture.go（稱呼比對）
  - 紀錄與快照：domain/inbox/record.go（`to_owner`）、domain/inbox/advice_snapshot.go（`FormatLine` 標記與同名判斷）
  - Prompt：domain/inbox/advice_analysis.go、advice_reeval.go、advice_group.go、advice_autoask_prompt.go 與呼叫端
- 測試與文件：contract-tests、scripts/test-views.cjs、CHANGELOG.md