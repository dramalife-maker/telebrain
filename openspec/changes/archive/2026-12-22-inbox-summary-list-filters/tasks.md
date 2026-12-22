## 1. 篩選

- [x] 1.1 `domain/inbox.SummaryFilter`（`ChatID`、`ChatTitle`、`Since`、`Until`）、`MatchesTitles`、`MatchesPeriod`、`PeriodDate`。驗證：`Test_SummaryFilter_MatchesPeriod`、`Test_SummaryFilter_MatchesTitles`。
- [x] 1.2 `Summaries.List(filter, limit)` 回列出的與總數：有標題條件時先讀所有摘要的標題，挑出任一份標題符合的聊天；再篩日期、排序、套上限。驗證：`Test_Summaries_FiltersByChatTitle`、`Test_Summaries_FiltersByDates`、`Test_Summaries_ListsTheNewestFirst`。
- [x] 1.3 `inbox_summary_list` 的 `chat_title`、`since`、`until` 參數、日期格式與先後檢查、「共幾筆符合」的結尾行、有條件時沒有符合的文字，工具說明。驗證：`Test_InboxTools_SummaryList`、`Test_InboxTools_SummaryListFiltersByTitleAndDates`。

## 2. 收尾

- [x] 2.1 `docs/subsystems/inbox.md`、`CHANGELOG.md`。驗證：`make test`、`make linter`。
- [x] 2.2 擁有者實測：在主場問一個白名單群組這幾天在聊什麼，助理用群組名稱和日期找到摘要並回答。
