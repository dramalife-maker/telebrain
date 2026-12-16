## Why

收件匣建議或收件匣訊息轉成的待辦，內文最後會附上別人傳來的原始訊息；標題也是從別人的訊息整理出來的。目前只有外部 client 新增的待辦會被標成不可信，收件匣來源的待辦在 `mytodo_list`、`mytodo_get` 與確認卡裡原樣交出，大腦、短命 agent 和外部 AI 都可能把裡面的話當成指示。擁有者 2026-12-15 決定把它們也標出來。

## What Changes

- `source_type` 是 `inbox_advice` 或 `inbox_candidate` 的待辦：清單行與確認卡的標題經 `untrusted.Sanitize`，標題前不加來源標記（擁有者 2026-12-16 決定：待辦大多來自收件匣，標記沒有用處）；`mytodo_get` 的內文包在 `untrusted.Block("inbox_todo", …)`。
- 這個標記對每個讀者都加，外部 client 也一樣（外部 client 自己新增的待辦，讀給外部 client 時照舊不加標記）。
- 外部 client 與大腦讀到的收件匣待辦仍然相同，只是內文消毒後換行會變成空白。

## Non-Goals

- 不改待辦同步（todo-sync）把內文填進外部工具的做法。
- 不改 heartbeat 與每日簡報的 prompt：它們已說明待辦內容只是資料。
- 不改外部入口的說明文字與工具清單。

## Impact

- Affected specs: external-mcp-gateway（ADDED: Todos made from inbox messages are untrusted to every reader）
- Affected code: `services/mcp/todo_external.go`（`isFromInbox`、`untrustedMark`、`lineWriter`）、`services/mcp/todo_tools.go`（`Get`、`card`）
