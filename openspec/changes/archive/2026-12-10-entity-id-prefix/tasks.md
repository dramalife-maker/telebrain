## 1. 共用前綴

- [x] 1.1 建立 `domain/entityref` 與 `views/js/shared/entity-ref.js`，落實「Entity ids are shown with a one-letter prefix」的前綴表與「Id inputs accept prefixed and bare forms」的解析規則（design「前綴表（唯一來源）」）。驗證：entityref 單元測試涵蓋 design 列的接受與拒絕案例；test-views 比對 JS 表與 Go 表一致。

## 2. 後端

- [x] 2.1 [after: 1.1] MCP 工具、Telegram 卡片與訊息、AI 提示改用前綴顯示（design「顯示」）。驗證：情境「Todo list line uses the prefix」「Several todos for one advice」「Reply card heading」的單元測試；followup 與建議討論提示含 `F-`／`A-`。
- [x] 2.2 [after: 1.1] MCP id 參數與 `/remember update|remove` 改用彈性解析（design「輸入」）。驗證：情境「Prefixed todo id」「Legacy forms still work」「Wrong prefix is rejected」「Ids given in prompts round-trip」，每個帶 id 的工具至少一個帶前綴與錯前綴案例。
- [x] 2.3 [after: 1.1] 收件匣加入待辦 API 的 `ref` 一律純數字（design「API 與前端」）。驗證：controllers/inbox 測試，已有待辦時 `ref` 為純數字。

## 3. 前端

- [x] 3.1 [after: 1.1, 2.3] 控制台與 Mini App 顯示建議、待辦、記憶、專案編號處改用 `formatEntityRef`（design「API 與前端」）。驗證：情境「Console and Mini App show the same id as the AI」的 test-views／test-mini 斷言。

## 4. 整體驗證

- [x] 4.1 [after: 2.1, 2.2, 3.1] 契約測試（`GOWORK=off`）全綠（harness 解析改認前綴）；`make build`、`make test`、`make linter`、`node scripts/test-views.cjs`、`node scripts/test-mini.cjs` 通過；`CHANGELOG.md` Changed 一句白話（編號改成 T-42、S-3 這種帶字母的格式，舊寫法仍可用）。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 擁有者在 Telegram 請 AI 列待辦與排程，看到 `T-`、`S-` 編號，並用「完成 T-N」操作成功；控制台與 Mini App 顯示相同編號。 2026-12-10 擁有者確認看到 T-／S- 編號；「完成 T-N」與控制台／Mini App 尚未遇到情境，擁有者決定先封存。