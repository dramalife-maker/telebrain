## Why

擁有者希望收件匣的主動建議也能看懂圖片（例如有人只貼一張錯誤畫面截圖）。目前收件匣只記錄「這是照片」與檔名（`inbox-capture` 明定不下載媒體），主動建議會跳過沒有文字的訊息（`inbox-proactive-advice`），分析回合拒絕所有工具。擁有者在 grill-me 決定：只在主動建議與建議討論使用圖片、純圖訊息也可進分析、每則建議最多 5 張、單張 10 MB 以內、圖片跟著建議一起清理、分析回合只放行讀這幾張圖、控制台顯示縮圖。

## What Changes

- 主動建議選取時，只有圖片、沒有文字的收進訊息也算可分析的訊息。
- 建議批次建立後、分析之前，透過個人帳號連線下載批次裡照片訊息的圖片：取最新的 5 張、單張超過 10 MB 不下載，存到資料庫旁的 `inbox-media/<建議 id>/<訊息 id>.jpg`。沒有連線或下載失敗時照常分析，提示寫明哪些圖無法下載。重新評估加入的新訊息也照此下載，每則建議累計最多 5 張。
- 分析與重新評估的提示列出每張圖的路徑、發送者與時間，以及「另有 N 張圖未載入」。隔離回合的權限閘門只放行讀取這則建議資料夾裡的圖片檔，其他照舊全部拒絕；codex 改以 `--image` 帶圖。
- 建議討論的外部參考列出這則建議已下載的圖片路徑，大腦可以讀。
- 建議被清理時，同步刪除不再存在的建議的圖片資料夾。
- 控制台：建議詳情 API 列出圖片；新增只限本機的圖片讀取 API；建議詳情顯示縮圖，點擊放大。

## Non-Goals

- 摘要分類維持只看文字。
- 不下載貼圖、影片、檔案類附件。
- 不做 OCR 或縮圖產生（縮圖由瀏覽器縮放原圖）。
- 不新增資料表；圖片與建議的對應以資料夾與檔名表示。

## Capabilities

### New Capabilities

- `inbox-advice-images`: 主動建議的圖片下載、上限、分析回合讀圖權限、討論可用、清理、控制台顯示。

### Modified Capabilities

- `inbox-capture`: 收件匣擷取本身仍不下載媒體；主動建議可另外下載被選進分析的照片。
- `inbox-proactive-advice`: 只有照片、沒有文字的收進訊息也可進入分析。

## Impact

- 影響程式：services/inbox（批次選取、下載、提示、清理）、services/userclient（依訊息下載照片）、services/agent/isolated.go 與分析閘門（放行指定圖片）、services/agent/codex（`--image`）、domain/inbox（DiscussionNote 列圖片、快照文字）、controllers/inbox 與 routers（圖片 API、詳情 API 欄位）、views/js/inbox（縮圖與放大）、scripts/test-views.cjs。
- 資料庫：不改。磁碟：資料庫旁新增 `inbox-media/` 資料夾。
