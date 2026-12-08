## Why

擁有者 2026-12-08 回報：資料 › 記憶的「編輯」是在清單裡就地展開，內容長（最多 1200 字＋標題、標籤、有效期、範圍）時把清單推開、存完要捲回原位。要改成右側抽屜，與 Agent 頁、心跳自訂項目一致。

## What Changes

- 記憶卡片的編輯（鉛筆圖示，tooltip「編輯記憶」）改為打開右側抽屜；新增記憶（「新增記憶」／「新增記憶到這裡」）也用同一個抽屜。
- 抽屜內：標題、標籤（沿用標籤建議）、內容大文字框＋字數 `N / 1200`、有效期與「+1 週／+1 月／永久」、習慣適用範圍（只在習慣記憶出現，可改回全部）、新增時的範圍（全域／chat_id／thread_id，只在總覽出現）。
- 底部：未儲存標記、刪除（只在編輯時，圖示＋確認）、儲存（圖示＋「儲存」）；關閉為 ✕ 圖示。
- 有未儲存修改時關閉（✕、陰影、Esc）先確認；焦點進第一個欄位，關閉回到觸發按鈕。
- 儲存與刪除沿用既有 API 與欄位規則（只送改過的欄位、空字串清除）。清單不再就地展開編輯。

## Non-Goals

- 手機 Mini App 的記憶編輯。
- 記憶 API 或欄位規則的改變。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `control-console-shell`：新增「Memory editing uses a side drawer」。

## Impact

- Affected specs: control-console-shell
- Affected code: views/js/data/memory.js（`buildMemoryDraft`、`buildMemoryEditorCard`、卡片按鈕）、views/index.html（抽屜 DOM）、views/css/pages.css（共用抽屜樣式）
- 測試：scripts/test-views.cjs