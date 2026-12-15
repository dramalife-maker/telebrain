## Why

收件匣的背景分析（摘要分類、主動建議分析與重新評估、每日習慣整理）都用大腦的 agent，所以都跑大腦的模型和額度。摘要分類還是一則訊息開一個 session，訊息一多就很慢、很吃額度。

## What Changes

- 新增設定 `inbox.analysis_agent`：收件匣背景分析用的 agent。空白時跟大腦 agent 相同，行為和以前一樣。
- 摘要分類、主動建議分析、重新評估和習慣整理都改用這個 agent；和使用者討論建議時仍用大腦。
- 儲存時，指向不存在或已停用的 agent 會被拒絕；agent 改名時設定跟著改；它和收件匣頁籤開關一樣立即生效，不標待套用。
- 摘要分類改成一次問最多 20 則（也受字數上限），模型只回一個 JSON 陣列；漏掉的訊息單獨再問一次。
- 一次摘要失敗後，已經分類過的訊息下次不再問，只問剩下的；這份紀錄只在記憶體裡，重新啟動後就沒有了。

## Capabilities

### New Capabilities

- `inbox-analysis-agent`: 收件匣背景分析用的 agent 設定。

### Modified Capabilities

- `go-inbox-candidates`: 分類提示改成一次判斷多則訊息。
- `inbox-digest`: 分類答案改成 JSON 陣列、分批分類、失敗後不重問已分類的訊息。

## Impact

- 設定：`inbox.analysis_agent`（registry、驗證、儲存、主控台下拉選單）。
- 程式：`services/inbox/classifier.go`、`services/inbox/digest.go`、`cmd/server/providers.go`、`domain/settings`、`application/settings`、`controllers/settings`、`views/js/settings`、`views/index.html`。
