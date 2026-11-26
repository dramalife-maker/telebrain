## 1. 修正

- [x] 1.1 落實 MODIFIED Requirement「Model catalog view in Models section」：`views/js/settings/models.js` 的 `selectModelProfileTab`（或初次顯示分頁的地方）對尚未載入的 profile 呼叫 `loadModelCatalogCard(profile, false)`，讀快取、不帶 `refresh`；未載入時的文字「尚未載入，按刷新查看目前快取」改為載入中。刷新按鈕行為不變。驗證：`scripts/test-views.cjs` 調整或新增情境：「開 kiro 分頁 → 不按刷新就顯示快取模型，且請求不含 `refresh=1`」「按刷新 → 請求含 `refresh=1`、按鈕載入中」「claude-code 自動載入不變」，並全部通過。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `scripts/test-views.cjs` 通過；`make build`、`make test` 通過；契約測試第一到十一批以 Go 執行檔跑一次全綠（`GOWORK=off`）。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 重啟後，擁有者在設定「模型」區切到 cursor、kiro、codex、agy 分頁，不用按刷新就看到已快取的模型。
