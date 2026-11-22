## Why

`contract-tests-batch8` 鎖住了收件匣的擷取行為，Go 版目前完全沒有收件匣。依 `docs/design/go-inbox-db.md` 的拆分，第一份搬擷取：把使用者帳號收到的訊息依白名單與 mention 閘門寫入每個聊天的 JSONL。這也是之後 digest、候選、主動建議的資料來源。

## What Changes

- Go 版的測試 feed 替換點 `TELEBRAIN_INBOX_TEST_FEED_URL`，協定照 `contract-tests/README.md`「收件匣測試 feed」一節，行為比照 Rust 的 `contract-test-hooks`「Inbox test feed override」。
- 擷取：
  - 接上 `go-user-client` 的觀測訊息下游；
  - 觀測訊息轉收件匣紀錄，欄位比照 Rust `map_observed_to_record`；
  - DM 與群組白名單分開，白名單項目可帶顯示名稱；
  - 群組訊息需 mention 或回覆操作者；
  - 每個聊天一個 JSONL，記錄進來的訊息與操作者送出的訊息；
  - 保存聊天與 topic 名稱；媒體只存 metadata；
  - 寫在 brain 相對的收件匣根目錄；
  - 同一則訊息只寫一次。
- 轉傳給 bot 的文字訊息帶 FYR 來源前綴（`forward-fyr-label`）。
- 白名單的設定 API 部分比照 Rust。
- `docs/design/go-inbox-db.md` 第 3 節的 JSONL 規則：
  - 不在 JSONL 寫 status；
  - 保留期清理以 tmp + `Sync` + `Rename` 寫回，並與 append 共用 per-path 鎖；
  - append 用完即關；
  - 檔尾不是換行時先補換行；
  - 讀取遇到壞行就跳過。

## Non-Goals

- digest、候選、收件匣 API 的候選／建議部分（`go-inbox-candidates`）。
- 主動建議、建議討論、待辦目的地。
- 過大文件改走 MTProto。

## Capabilities

### New Capabilities

- `go-inbox-capture`：Go 版收件匣擷取、測試 feed 與 JSONL 儲存需與 Rust 版一致。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-inbox-capture（新）
- Affected code（go-rewrite 分支）:
  - New: services/inbox/（擷取、閘門、JSONL store、測試 feed 用戶端）與測試
  - Modified: services/userclient/（下游接上擷取）、services/telegram/（FYR 前綴）、cmd/server/（feed 環境變數與生命週期）、cmd/server/wire.go
  - Removed: none
