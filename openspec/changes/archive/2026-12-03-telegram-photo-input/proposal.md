## Why

擁有者希望大腦能看懂圖片。目前 bot 收到 Telegram 的照片會直接丟掉（`telegram-document-upload`「Document Attachment Ingestion」明定照片丟棄），只有以檔案傳送的圖片會存到磁碟。擁有者在 grill-me 決定：主對話的照片沿用檔案附件流程存檔、把路徑給大腦，由 agent 自己讀圖。

## What Changes

- bot 接受允許清單內的 `photo` 訊息：下載最大尺寸的那一張，存到與檔案附件相同的位置（`.brain\temp\<訊息id>_photo.jpg`），寫下載紀錄，沿用同一套保留期清理（預設 168 小時）。
- 提示多一行 `[使用者上傳了圖片：<路徑>（可以直接讀取這個檔案查看圖片）]`（預設開場說明寫「你自己不讀檔」，提示行明確允許讀這張圖）；下載失敗時 `[圖片下載失敗，agent 看不到這張圖]`，回合照常進行。
- 只傳圖、沒有文字也照常開一輪。
- 相簿（同一個 `media_group_id`）等約 2 秒收齊，合併成一輪：所有圖片與檔案的提示行加上相簿裡的文字，只回一次。
- Codex 的回合把該輪的圖片以 `--image <路徑>` 帶給 `codex exec`。
- 貼圖、影片維持丟棄；GIF 維持現狀（Telegram 同時以檔案送來，照舊當檔案處理，不當圖片）。

## Non-Goals

- 不用 ACP 圖片區塊直接把圖嵌進提示。
- 不處理收件匣的圖片（另一份 `inbox-advice-images`）。
- 不做圖片辨識、OCR 或縮圖。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `telegram-document-upload`: 照片不再丟棄而是下載；提示加圖片提示行；相簿合併成一輪；Codex 以 `--image` 帶圖。

## Impact

- 影響程式：services/telegram（Message 加 `photo` 與 `media_group_id`、dispatcher 接受照片與相簿合併）、domain/chat（附件種類）、application/attachment（照片存檔與提示行）、services/agent/codex（`--image`）、services/brain（相簿合併後的一輪）。
- 資料庫：沿用 `doc_downloads`，不改結構。
