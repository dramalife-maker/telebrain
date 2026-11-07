## 1. 解析

- [x] 1.1 實作「字面 null 才代表 General」與「無效片段保留到送出前攔下」：`parseThreadList` 依 design 的對照表輸出，`collectAllowed` 不變，`settingsDirty()` 在輸入無效片段時為 true。驗證：`scripts/test-control-panel.cjs` 新增案例，以 `page.evaluate` 逐列比對對照表的 8 種輸入，修正前應失敗。

## 2. 送出前檢查

- [x] 2.1 實作「共用欄位錯誤標記」與「送出前檢查話題 ID 欄位」，完成「Allowed chat topic list validation」：新增 `markFieldError` 與 `validateThreadInputs`，`persistSettings` 在 `collect()` 前檢查，無效時切到「聊天」分類、標出欄位、聚焦第一個錯誤、不送 `PUT`。驗證：`scripts/test-control-panel.cjs` 新增案例，涵蓋輸入 `12a, 34` 時按 Save 與 Apply 都沒有 `PUT` 和 apply 請求、欄位有 `aria-invalid` 與錯誤文字、輸入保留、改正後可成功儲存；`34,` 送出 `[34]`；`thread_ids [null]` 的既有回歸測試仍通過。[after: 1.1]

## 3. 驗收

- [x] 3.1 跑完整檢查確認沒有其他回歸。驗證：`cargo fmt --check`、`cargo test`、`cargo clippy --all-targets`、`node scripts/test-control-panel.cjs` 全數通過，且 `src/` 下 Rust 檔案沒有改動（`git diff --stat -- "src/**/*.rs"` 為空）。[after: 2.1]
- [x] 3.2 在真實後端確認：不重啟 telebrain，重新整理後於設定頁輸入 `12a, 34` 按「儲存」，看到欄位錯誤且 `/api/status` 的 `settings_pending_apply` 維持 false，還原輸入不存檔。驗證：附 API 回應與截圖路徑。[after: 3.1]
