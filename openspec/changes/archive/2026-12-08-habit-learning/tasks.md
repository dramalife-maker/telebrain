## 1. 資料與設定

- [x] 1.1 依 design「設定」「資料」：`features.habit_learning`、`state.habit_last_run_date`、migration（`inbox_owner_decisions`、`inbox_habit_proposals`、`memories.habit_chat_id`）、repository。驗證：設定測試（預設關）、migration 測試（暫存 DB、跑兩次無變化、CHECK）。
- [x] 1.2 [after: 1.1] 落實「Owner decisions on Advice are recorded」：各寫入點同交易記錄。驗證：涵蓋「Dismiss is recorded」「Automatic actions are not recorded」與每種動作、30 天清理。

## 2. 每日整理與確認

- [x] 2.1 [after: 1.2] 落實「Daily habit proposals」（design「每日整理」）。驗證：可控時間＋假 agent 測試涵蓋「Proposals are sent at 21:00」「Quiet day sends nothing」「Unanswered proposals expire the next day」與驗證規則。
- [x] 2.2 [after: 2.1] 落實「Owner confirms each habit」（design「按鈕」）。驗證：涵蓋「Adopting stores a habit」「Replacing updates the habit」「Someone else cannot press」、記憶已滿、非 pending。

## 3. 套用與畫面

- [x] 3.1 [after: 2.2] 落實「Adopted habits guide Advice」的 prompt 部分，並在記憶查詢加「排除習慣」選項。驗證：涵蓋「Scoped habit applies only to its chat」「Feature off adds no habits」、上限。
- [x] 3.2 [after: 3.1] 設定頁實驗功能開關、記憶頁習慣範圍顯示（照 `dist/proto/habits.html` ①③）。驗證：`scripts/test-views.cjs`。

## 4. 文件與整體驗證

- [x] 4.1 [after: 3.2] `AGENTS.md` 記錄習慣學習（實驗、21:00、確認才生效、不給同事群組）；`.claude/docs/problems/untrusted-turn-gate-gaps.md` 補一節（習慣提議的輸入來自不受信任內容，靠擁有者確認把關）；`CHANGELOG.md` Added 一句白話；`make build`、`make test`、`make linter`、`make wire`、畫面測試與契約測試全綠。

- [x] 4.2 [after: 4.1] 補「Owner confirms each habit」新增的工具限制：MCP 記憶工具（add／update／remove）拒絕建立、改成、改掉標籤「習慣」或編輯／刪除「習慣」記憶；建議卡「記下來」（SaveAdviceMemo）拒絕標籤「習慣」與覆寫「習慣」記憶；記憶頁不受影響；更新 `.claude/docs/problems/untrusted-turn-gate-gaps.md` 該節為已堵。驗證：涵蓋「Agent tools cannot write habits」；契約測試全綠。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 擁有者打開實驗開關，隔天 21:00 收到提議，採用一條後之後的建議照著做。（擁有者已驗收 2026-12-08）