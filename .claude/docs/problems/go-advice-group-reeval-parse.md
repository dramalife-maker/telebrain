# Go 版收件匣群組重新評估反覆解析失敗

- 狀態：觀察中（第 1 輪已上 main，待上線看 log）
- 症狀：正式 log 自 2026-11-25 11:48 起，`inbox advice group re-evaluation failed` 大約每 10 分鐘出現一次，當天 17 次，其中 5 次 `exhausted=true`。錯誤多數是 `assignment.message_id 必須是整數`，少數是 `assignment 含未知 inbound id`。例子是 wynne 私聊的建議 #136、#139。早於大腦換成 Haiku 5.5。
- 影響：用完重試後，`releaseInbound` 會把觸發訊息交給新批次，可能產生重複建議（相關：`advice-duplicates.md`）。

## 第 1 輪：go-advice-group-reeval-parse

- 假設：輸入把 id 標成 `(ID: n, inbound)`，輸出 schema 卻要求 `message_id`，鍵名不一致；觸發紀錄也列了 outbound。
- 改動：
  - 觸發紀錄的標記改成 `(message_id: n, inbound|outbound)`。
  - prompt 加上「只指派 inbound」「id 寫成整數」。
  - 解析失敗時，log 記下清理過的模型輸出（最多 2000 字），以及 member ids、trigger ids。
  - parser 不放寬。
- 預期：上線後失敗不再反覆出現；若仍失敗，log 會有原始輸出可以判斷原因。
- 實際：根因尚未證實，待上線後觀察。
- 下一輪候選：成員區塊寫「Member id N」，輸出卻要求 `advice_id`，也是鍵名不一致（五號觀察到）。

## 注意

- log 現在會記錄對話片段（已清理、最多 2000 字），只存在本機 `logs/`。自動安全審查標成 MEDIUM（敏感資料進 log）。這是暫時的診斷措施。
- 收尾（下一份規格必含，commit 39962a8 之後）：根因查明、3.1 結束後，log 改成只記結構資訊，例如哪個鍵或型別錯、輸出長度，不再記內容。已經寫進 `logs/` 的片段要不要清，由使用者決定。
