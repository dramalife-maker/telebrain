## Context

- 擷取日誌已記 `media_ttl_seconds`（commit dc70b85b）；照片下載 services/userclient/live_photo.go、services/inbox/advice_media.go。
- 未載入照片在提示中會被列出（inbox-advice-images「Photos of an advice batch are downloaded within bounds」）。

## Decisions

- 判斷限時：只看下載時回傳的 `MessageMediaPhoto.TTLSeconds` > 0（record 不存 ttl、不加欄位）；下載前訊息已不存在時提示只寫未載入，不標「限時照片」（2026-12-11 pm1 接受）。
- 限時照片：不呼叫下載、不建檔；不算暫時性失敗（不延後重試）；提示列為「限時照片（未下載）」。
- 不改資料庫；若 record 需新增欄位存 ttl，先回報 pm1（走 DBA）。

## Implementation Contract

- 單元測試：限時照片不下載、不建檔、不延後；提示含「限時照片（未下載）」；一般照片照常下載。