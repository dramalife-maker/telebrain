## 1. 選取與下載

- [x] 1.1 落實 Requirement「Bounded analysis of captured text」的修改：主動建議選取時，只有照片、沒有文字的收進訊息也是可分析的訊息（含主題群重新評估的同一判斷）；快照裡純圖訊息顯示為圖片標記。驗證：單元測試涵蓋「Photo without text is eligible」與既有「Empty and old input is excluded」仍成立（貼圖、檔案類無文字訊息仍排除）。
- [x] 1.2 [after: 1.1] 落實 Requirement「Photos of an advice batch are downloaded within bounds」與「Media without downloadable understanding stores metadata only」（擷取本身仍不下載）：services/userclient 依 chat 與訊息 id 下載照片（最大尺寸、超過 10 MB 不下載）；services/inbox 在分析與重新評估前把批次的照片存到資料庫旁 `inbox-media/<建議id>/<訊息id>.jpg`，最新優先、每則建議累計最多 5 張，未載入與下載失敗的列入提示。驗證：以假 user client 的單元測試涵蓋「Newest five are kept」「Account offline」、超過 10 MB 不下載、重新評估累計不超過 5、貼圖與檔案不下載；暫存目錄。

## 2. 分析與討論

- [x] 2.1 [after: 1.2] 落實 Requirement「Analysis turns may read only the photos of their advice」：分析與重新評估提示列出每張圖的絕對路徑、發送者、時間與未載入數；隔離回合的閘門只放行讀取該建議已存的圖片（路徑正規化後比對，連結解析後仍須在該資料夾內），其他照舊拒絕；codex 改以 `--image` 帶圖。驗證：閘門單元測試涵蓋「Reading the advice photo is allowed」「Other files stay refused」、`..` 與符號連結逃逸被拒；codex 啟動參數測試。
- [x] 2.2 [after: 1.2] 落實 Requirement「Discussion can see the advice photos」：DiscussionNote 列出該建議已存圖片的絕對路徑。驗證：domain/inbox 單元測試涵蓋「Photo listed in discussion」與沒有圖片時不列。

## 3. 清理與控制台

- [x] 3.1 [after: 1.2] 落實 Requirement「Advice photos are removed with their advice」：清理建議後刪除 `inbox-media/` 底下對應建議已不存在的資料夾。驗證：單元測試涵蓋「Pruned advice loses its photos」且仍存在的建議資料夾保留。
- [x] 3.2 [after: 1.2] 落實 Requirement「Console shows advice photos」：建議詳情 API 列出圖片；新增 `GET /api/inbox/advice/{id}/images/{message id}`（只接受數字 message id、只讀該建議資料夾、其他一律 404）；控制台建議詳情顯示縮圖、點擊開對話框放大、Escape 關閉。驗證：controller 測試涵蓋正常回傳、「Path tricks are refused」、不存在的圖 404；`scripts/test-views.cjs` 新增縮圖與放大情境。

## 4. 文件與整體驗證

- [x] 4.1 [after: 2.1, 2.2, 3.1, 3.2] `AGENTS.md` 收件匣段落補圖片下載、上限、閘門與清理；`CHANGELOG.md` 一句白話；`make build`、`make test`、`make linter`、`make wire` 通過，`gofmt -l`、`go vet` 乾淨，`scripts/test-views.cjs` 通過；契約測試（`GOWORK=off`）全綠，若有斷言純圖訊息被跳過的情境須改為新行為。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 重啟後在監聽的群組裡讓人傳一張只有圖的截圖（例如錯誤畫面），等主動建議產生：建議內容有參考圖片、控制台建議詳情看得到縮圖、在討論裡問圖片內容大腦答得出來。
