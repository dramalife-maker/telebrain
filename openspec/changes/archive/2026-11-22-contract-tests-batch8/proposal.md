## Why

收件匣是 Go 版最後一大塊未搬的功能。`inbox-test-feed-hook` 讓契約測試能以假 feed 取代 MTProto，從觀測訊息開始驅動收件匣流程。這一批先鎖住擷取、摘要（digest）、候選與收件匣 API；主動建議、建議討論與待辦目的地在下一批。

## What Changes

- 第八批契約測試，對應以下 Requirement：
  - `inbox-capture`：
    - DM 與群組白名單分開；群組需 mention 或回覆操作者。
    - 每個聊天的 JSONL 記錄進出訊息；保存聊天與 topic 名稱；媒體只存 metadata。
    - 設定頁可編輯白名單（API 部分）；寫在 brain 相對的收件匣根目錄。
    - 以 feed 驅動收訊（對應「Capture is driven by the live user-client receive loop」）；同一則訊息只寫一次。
    - 原始列依保留期限清除：可在 90 秒內驗證才納入。
  - `inbox-whitelist-labels`：白名單項目可帶顯示名稱。
  - `inbox-digest`：
    - 立即觸發與依設定時間執行：以 MCP 立即觸發為主，排程時間只驗設定讀寫。
    - 補齊聊天與 topic 名稱；挑選未回覆的請求類候選；寫入分期摘要。
    - 經 bot 主場確認後才送 mytodo；確認回呼不受詢問逾時影響。
    - 以 MCP 與設定讀改排程；摘要保留期限；分析失敗不破壞擷取紀錄。
    - 完整秘書流程；`inbox_summary_get`；分類器回覆嚴格解析。
  - `inbox-http-api`：全部（候選持久化、共用動作、建議送達與略過時間、列表 API、動作 API）。
  - `forward-fyr-label`：轉傳文字訊息帶 FYR 來源前綴。
- 擴充 harness：
  - 假 feed 伺服器，依 `inbox-test-feed-hook` 寫在 README 的協定，可依腳本送出觀測訊息與操作者身分。
  - 啟用收件匣的設定輔助（白名單、`user_client_configured`）。
  - 讀取收件匣 JSONL 與摘要的輔助。
  - 假 agent 依腳本回應分類器與摘要請求。

## Non-Goals

- `inbox-proactive-advice`、`inbox-advice-thread`、`inbox-todo-destination`：下一批。
- 需要真實 MTProto 的部分：最近對話清單、topic 名稱查詢、過大文件。
- 修改 Rust 程式。若發現 Rust 行為與 spec 不符，記錄並回報。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `contract-tests`：新增第八批情境。

## Impact

- Affected specs: contract-tests
- Affected code（main 分支）:
  - New: contract-tests/ 下的第八批測試檔、假 feed 伺服器
  - Modified: contract-tests/ 的 harness、假 agent、README.md
  - Removed: none
