## 1. 共用圖示

- [x] 1.1 落實 Requirement「Shared icon set」「Icon-only buttons keep their name」「Action colors」的基礎（design「圖示表用內嵌 SVG symbol」「共用函式 iconButton」「提示用 CSS 而非 title」「讀屏名稱沿用舊文字」）：`views/index.html` 加入 design 圖示清單的 SVG symbol；新增 `views/js/shell/icons.js` 的 `iconButton`；CSS 加 `.btn-icon`、`.btn-icon-text`、三種色調與 `[data-tip]` 提示（hover 與 focus-visible）；`docs/design/frontend.md` 更新載入順序。驗證：`scripts/test-views.cjs` 新增情境斷言 `iconButton` 產生的按鈕有 accessible name、焦點時顯示提示、圖示 id 不存在時仍顯示文字。

## 2. 外殼與共用元件

- [x] 2.1 [after: 1.1] 落實「Top bar shows icon and text」：頂端六項加圖示；所有 `.drill-back` 返回、抽屜與對話框關閉、服務重試、頁面錯誤重試、快速新增待辦、待辦右鍵選單的「設定類型 ▶」改用共用圖示。驗證：test-views 斷言頂端六項有圖示、返回鈕為只有圖示且名稱為原文字。

## 3. 各頁替換（每項皆落實 Requirement「Button categories」）

- [x] 3.1 [after: 2.1] 落實 Requirement「Button categories」於總覽與行事曆：已完成／未排日期展開、上月／今天／下月中的上月與下月、每列取消、回到今天等依分類替換。驗證：test-views 既有總覽與行事曆情境以 accessible name 通過。
- [x] 3.2 [after: 2.1] 收件匣：略過、複製草稿、全部略過為只有圖示；加入待辦、送出為圖示加文字；照片關閉為只有圖示。驗證：收件匣既有情境通過。
- [x] 3.3 [after: 2.1] 自動化：排程詳情暫停／恢復、刪除（圖示加文字、紅）、欄位修改／取消／確定、展開全文、＋ 時間、＋ 新增排程、立即同步、＋ 新增外部同步、心跳底部條；建立排程卡片的取消與建立排程。驗證：排程與心跳既有情境通過，刪除鈕平常為紅色。
- [x] 3.4 [after: 2.1] 情境：專案新增、每列修改／取消／儲存、記憶編輯／刪除、＋ 新增記憶、刪除專案（圖示加文字、紅）、開關可寫。驗證：情境既有情境通過。
- [x] 3.5 [after: 2.1] 設定（AI Provider、Agent、助理、聊天、收件匣、連線、更新、待辦類型、底部條）：Agent 頁照原型 icons-c（標題旁啟用／停用依狀態綠／紅、刪除紅、各欄修改、skill 列編輯／刪除、新增 skill）；待辦類型上移／下移／改名／刪除；底部條放棄（紅）／儲存／儲存並套用為圖示加文字；複製、重新檢查、刷新目錄為只有圖示。驗證：test-views 斷言停用中的 agent 顯示綠色啟用鈕、啟用中的顯示紅色停用鈕；設定既有情境通過。
- [x] 3.6 [after: 2.1] 抽屜與對話框內按鈕：Agent 抽屜（刪除 skill 紅、還原、儲存）、外部同步抽屜（上一步／下一步、移除參數等）、待辦編輯器、套用確認、主話題選擇。驗證：既有抽屜與對話框情境通過。

## 4. 收尾

- [x] 4.1 [after: 3.1, 3.2, 3.3, 3.4, 3.5, 3.6] test-views 新增「No glyph icons remain」與「Delete is red before hover」全頁斷言；`CHANGELOG.md` Unreleased 一句白話；`scripts/test-views.cjs` 全部通過。

- [x] 4.2 [after: 4.1] 擁有者 2026-12-04 裁定：情境頁「開啟可寫」改回既有橘色警示樣式（不用啟用的綠色）；AI Provider「新增環境變數」改為圖示加文字。驗證：test-views 斷言「開啟可寫」不帶 success 色調且帶警示樣式、「新增環境變數」有可見文字。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 擁有者逐頁目視：圖示可辨認、提示正確、紅綠藍顏色符合原型 icons-c，行為與改版前相同。（擁有者已驗收 2026-12-04）

