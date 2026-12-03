## 1. 接收與存檔

- [x] 1.1 落實 Requirement「Document Attachment Ingestion」的照片部分：services/telegram 的 Message 解析 `photo`（取最大尺寸）與 `media_group_id`；dispatcher 接受允許清單內的照片（無文字也開一輪），附件種類區分檔案與圖片；application/attachment 以 `<訊息id>_photo.jpg` 存到既有位置並寫下載紀錄（沿用保留期清理）。驗證：dispatcher 與 attachment 單元測試涵蓋「Photo without text starts a turn」「Sticker is still discarded」、不在允許清單的照片不下載、取最大尺寸。
- [x] 1.2 [after: 1.1] 落實 Requirement「Attachment Notice in Agent Prompt」的圖片提示行：成功 `[使用者上傳了圖片：<路徑>（可以直接讀取這個檔案查看圖片）]`、失敗 `[圖片下載失敗，agent 看不到這張圖]`，回合照常。驗證：單元測試涵蓋「Photo notice」與圖片下載失敗仍開回合。

## 2. 相簿合併

- [x] 2.1 [after: 1.2] 落實「Album becomes one turn」：同 chat、同 thread、同 `media_group_id` 的訊息在最後一則到達後約 2 秒合併成一輪，帶所有附件提示行與相簿文字。驗證：決定性單元測試（注入計時）涵蓋三張照片一輪、只回一次、文字在任一則都會帶上、不同相簿不合併。

## 3. Codex

- [x] 3.1 [after: 1.2] 落實「Codex receives the image」：codex 回合把該輪成功存檔的圖片以 `--image <絕對路徑>` 帶給 `codex exec`（隔離分析回合不在本規格範圍）。驗證：services/agent/codex 單元測試斷言啟動參數含 `--image` 與路徑，沒有圖片時不帶。

## 4. 文件與整體驗證

- [x] 4.1 [after: 2.1, 3.1] `AGENTS.md` 附件段落補照片與相簿；`CHANGELOG.md` 一句白話；`make build`、`make test`、`make linter`、`make wire` 通過，`gofmt -l`、`go vet` 乾淨；契約測試（`GOWORK=off`）全綠，若有斷言照片被丟棄的契約情境須改為新行為。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 重啟後在 Telegram 傳一張照片（無文字）、一組三張相簿加一句話給 bot，大腦各回一次並描述圖片內容。

## 6. 擁有者實測回報修正

- [x] 6.1 落實 Requirement「Attachment Notice in Agent Prompt」修正後的內容：檔案與圖片提示行改為絕對路徑（工作目錄的絕對路徑加上 `.brain\temp\<檔名>`），codex `--image` 行為不變。驗證：attachment 與 brain 單元測試斷言提示行為絕對路徑；擁有者 2026-12-03 實測時 agent 把相對路徑基準算錯而讀不到圖，修正後重測 5.1。
