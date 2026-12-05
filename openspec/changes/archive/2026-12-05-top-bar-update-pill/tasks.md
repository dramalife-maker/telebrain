## 1. 頂端列膠囊

- [x] 1.1 落實 `desktop-self-update`「Update notice in the console」的頂端列膠囊（樣式照 `.spectra/design-cache/top-bar-update-pill/update-notice.html` 的 A1：實心 `--accent` 底、白字、圓角膠囊、下載圖示沿用共用 `i-download`）：放在 `#shell-status` 與 `#brain-indicator` 之間；依 `/settings/api/update` 狀態與既有版本事件即時更新文字（available／downloading n%／ready），其他狀態與已略過時隱藏；點擊導到設定 → 更新，不送下載或重啟請求；文字以 `textContent` 設定。驗證：`scripts/test-views.cjs` 涵蓋「Top bar pill opens the update section」與「pill text by state」表格各列；既有「Marker shown」「Skip hides the marker」仍通過。
- [x] 1.2 [after: 1.1] `CHANGELOG.md` Unreleased 一句白話；`scripts/test-views.cjs` 全部通過。

## 2. 擁有者驗收

- [x] 2.1 [after: 1.2] 下一版發布後，擁有者在控制台頂端看到「有新版 v<版號>」藍色膠囊，點擊進入設定 → 更新。（擁有者已驗收 2026-12-05）

