## Why

收件匣建議的 Telegram 通知把編號排在標題前面，下一步夾在摘要後面，全文又是純文字，手機上要讀完才知道要做什麼。加了「知會」和「追蹤」後，三種類型的按鈕仍完全相同，和控制台、Mini App 已經依類型分開的動作不一致。

## What Changes

- 建議通知改排版：第一行是粗體標題，第二行是來源與編號；下一步移到摘要前；回覆草稿放進點一下就能複製的等寬區塊；頁尾「（直接回覆此訊息以接續討論）」保留。
- 追蹤的「等誰、等什麼、期限」移到摘要前；知會有記憶草稿時多一段「要記的內容」。
- 已結束的通知改成同一套樣式。
- 按鈕依類型：一般維持現狀；知會多「記下來」（有記憶草稿才有）；追蹤改成「催」「結案」「不需要」。
- 「記下來」把通知上的記憶草稿存成長期記憶，只限擁有者本人。
- 在控制台或 Mini App 切換類型後，已送出的通知會更新成新類型的內容和按鈕。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `inbox-proactive-advice`：通知的排版、類型標示、標題位置與依類型的按鈕；新增從 Telegram 記下記憶、切換類型後更新通知。
- `inbox-tracking`：「催」和「結案」也能從建議通知按下。

## Impact

- 程式：`domain/inbox/advice_format.go`、`domain/inbox/advice_tracking.go`、`services/inbox/advice.go`、`services/inbox/advice_buttons.go`、`services/inbox/advice_reeval.go`、`services/inbox/advice_close.go`、`services/inbox/advice_tracking.go`、`services/inbox/telegram.go`、`services/telegram/inline.go`、`application/inbox/command/advice.go`、`cmd/server/providers.go`、`cmd/server/wire.go`、`cmd/server/wire_gen.go`
- 測試：上述套件的測試，以及 `contract-tests` 辨識建議通知的標記文字
- 文件：`docs/subsystems/inbox-advice.md`、`CHANGELOG.md`
- 沒有資料表變更，沒有新的 HTTP API
