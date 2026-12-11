## Why

擁有者 2026-12-11 決定：對方設了限時（閱後即焚）的照片不下載，尊重對方的限時設定。目前只要還拿得到就會下載、存一份在 inbox-media 並交給 AI。

## What Changes

- 收件匣照片下載時，訊息帶限時秒數（`media_ttl_seconds` > 0）的照片不下載、不存檔。
- 分析提示把這類照片標成「限時照片（未下載）」，與一般下載失敗區分。

## Non-Goals

- 一般照片、其他媒體的行為。
- 刪除既有已下載的檔案。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-advice-images`：新增「Self-destructing photos are not downloaded」。

## Impact

- Affected specs: inbox-advice-images
- Affected code: services/userclient（live_photo.go、擷取時的 media ttl）、services/inbox/advice_media.go、domain/inbox（提示中的未載入說明）
- 測試：services/userclient、services/inbox 單元測試