## Context

send_message 在 format 缺省時使用 plain，Brain::take_reply 在 relay 無回覆時將串流文字視為 plain。現有規格記載串流不作回覆，但執行中的程式保留此 fallback；本次僅校正其格式選擇並將例外寫入規格。

## Goals / Non-Goals

Goals：未指定格式時辨識 Markdown 結構；保留明確格式；跨回合獨立判斷。
Non-Goals：不改 Telegram 傳輸、失敗降級、SQLite、排程狀態或 Agent 提示詞；不推斷明確 plain 的意圖；不轉譯 Markdown 方言或啟動服務。

## Decisions

### 共用 parser 偵測

採 pulldown-cmark 的事件串流，不以正則匹配星號，也不引入需要改寫語法樹的 comrak。開啟表格與刪除線擴充。粗體、斜體、標題、連結、圖片、列表、引用、程式碼、表格或刪除線任一結構選 richMessage。只有段落、文字、換行、HTML 或分隔線不作觸發依據；單獨符號與被跳脫的標記保持 plain。

### 只在未指定格式時推斷

共用 MessageFormat::detect(text) 回傳 Plain 或 RichMessage。send_message 保留 Option 的缺省語意，明確值沿用 normalize_send_format；take_reply 只對 streamed fallback 呼叫 detect。relay 已帶格式的內容不重新判斷。格式選擇 debug 紀錄包含來源及格式，不記錄內文。

## Implementation Contract

- src/chat/format.rs 實作 MessageFormat::detect(&str)，模組由 src/chat/mod.rs 宣告。原始文字不改寫。
- send_message format=None 時以 detect 選 plain/richMessage；Some("plain") 保留字面文字；html/richMessage/markdown/xml 分別維持接受、別名或拒絕契約。
- Brain::take_reply 無 relay 且串流文字非空時依同規則選格式；relay 優先、附件、空回覆錯誤及既有傳送失敗行為不變。
- 新測試先驗證未指定格式的粗體訊息仍為 plain 的失敗，再實作。驗證 cargo test --lib、cargo fmt --check、cargo clippy --lib -- -D warnings、spectra validate 與 analyze。
- 範圍包括 parser、MCP 與 Brain 接點、測試及 README；不改執行中服務或資料庫。

## Risks / Trade-offs

Markdown 與純文字存在歧義 → 明確 plain 永遠優先，並測試跳脫字元與零散符號。
CommonMark 與 Telegram Rich Markdown 不完全相同 → parser 僅供選路，傳輸及錯誤處理維持現況，不保證所有方言可渲染。

## Migration Plan

程式測試後由使用者重建並重啟才生效；無資料遷移。回退程式與依賴即可復原。
