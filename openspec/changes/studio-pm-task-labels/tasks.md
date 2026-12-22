## 1. 任務標籤

- [x] 1.1 PM 訊息與擁有者回答的任務改成訊息上方的標籤（箭頭、狀態圖示、標題、未看圓點，按了開任務頁，刪除的任務不能按），拿掉任務卡片；連續同角色同一組任務只標第一則。驗證：`scripts/test-views.cjs` 的 studios 案例。
- [x] 1.2 選項按鈕放在帶這件任務的最新一則 PM 訊息文字下面，前面一行 `等你：<問題>`。驗證：`studios tool: a question shows as buttons under the newest PM message about its task and on the task page`。
- [x] 1.3 PM 開場提示、`studio_say` 的 `task_ids` 說明與 `AskedPrompt` 要 PM 講到任務時帶編號。驗證：`Test_PMOpeningPrompt`、`Test_WorkerAndEventPrompts`。
- [x] 1.4 `docs/subsystems/studios.md` 與 `CHANGELOG.md`。
- [ ] 1.5 在有 Chromium 的機器跑 `node scripts/test-views.cjs`（`UI_TEST_FILTER=studios` 即可）。
- [ ] 1.6 擁有者在自己的工作室實際看 PM 聊天的標籤。
