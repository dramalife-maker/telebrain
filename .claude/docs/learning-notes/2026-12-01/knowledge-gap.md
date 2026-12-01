<tl;dr>
**何時要想起這則：** 寫或封存含 `## REMOVED Requirements` 的 Spectra delta。
**不要做：** 把要移除的 requirement 寫在新 capability 的 delta 底下（例如新精靈取代舊表單，就寫在 `setup-wizard`）。
**要做：** REMOVED 要寫在「目前持有那條 requirement」的 capability 資料夾，先用 `git grep "### Requirement: <名稱>" -- openspec/specs` 找到所在 spec。
**意圖：** 封存一次到位，不必臨時改規格。
</tl;dr>

## 問題描述

封存 setup-wizard-skeleton 時，spectra 回報：`Delta for setup-wizard declares 1 REMOVED operation(s) but 0 applied`。delta 在 `specs/setup-wizard/spec.md` 移除「First-run simple setup form」，但這條 requirement 在 `openspec/specs/settings-web-ui/spec.md`。

## 解決方法

把 REMOVED 段落移到 `specs/settings-web-ui/spec.md`（新 delta 檔），`spectra validate` 後再封存（main 7ec37843）。

## 避免方法

- 寫 REMOVED 前先 grep 主規格，確認 requirement 所在的 capability。
- `spectra validate` 不會抓到這個錯，只有封存時才會失敗。

## 相關檔案

- `openspec/changes/archive/2026-12-01-setup-wizard-skeleton/specs/settings-web-ui/spec.md`
