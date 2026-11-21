# 僅把操作列放在 flex 欄頂端無法「凍結」—需 viewport 高度鏈

<tl;dr>
**何時要想起：** 實作「sticky header／置頂凍結／捲動內容區」的桌面 Web UI（settings、長表單、長列表）時。

**不要做：**
- 只把按鈕 DOM 移到 `.main-body` 之前，就假設使用者捲動時仍看得到
- 祖先鏈只用 `min-height: 100vh` 讓整頁隨內容變高，卻期望「頂部 header 不會捲走」
- 在整頁可 scroll 的容器上靠 `position: sticky` 而不鎖定 viewport 高度

**要做：**
- 建立 viewport 鎖高鏈：`shell` / `workspace` / `#view-settings` 等用 `height: 100vh`（或 flex 子項 `min-height: 0`）+ `overflow: hidden`
- 只讓內容區（如 `.main-body`）`overflow: auto; min-height: 0`，捲動發生在內容區內
- header／操作列放在捲動容器**外**或捲動容器**頂端且不在可捲動子樹內**
- 用長模型 catalog、多列聊天清單實測：捲動時儲存／新增列是否仍固定可見

**意圖（建議）：** 「置頂的凍結」= 捲動內容時主操作始終在視窗內可見，不是僅在 HTML 順序上排在內容前面。

**自問：** 捲動的是整個 document 還是只有 `.main-body`？祖先是否會隨內容增高而把「頂部」一起捲出視窗？
</tl;dr>

## 使用者為何希望這樣改（意圖）

使用者要的是 settings 長內容（尤其模型 catalog）下，「儲存／套用並重啟」與 tab 內操作仍隨時可點，不必捲到頁底。若只把按鈕移到 DOM 頂端但整頁仍一起捲動，視覺上改過了、實際 UX 仍失敗——這與「置頂可及」的意圖不符。

## 問題描述

將操作列移到 flex column 頂部後，在模型 catalog 或聊天 tab 長列表情境下，使用者捲動時 header／儲存列仍會離開視窗。DOM 順序已「在上」，但沒有達到 sticky／freeze 行為；聊天 tab 等需捲動的區塊尤其明顯。

## 錯誤原因

- **CSS 捲動模型誤解：** 以為 flex 子元素排在 column 第一個就會「固定」；實際上若祖先只有 `min-height: 100vh` 且隨內容增高，捲動發生在 viewport／document 層，整塊 layout（含 header）一起移出視窗。
- **`min-height` vs `height`：** `min-height: 100vh` 允許容器長於視窗，不會把捲動限制在子內容區。
- **缺少 `min-height: 0`：** flex 子項預設 `min-height: auto`，子內容撐高時父層跟著長，無法形成「外殼固定、內層 scroll」。
- **未驗證捲動邊界：** 只檢查靜態版面或短內容，未用長 catalog 確認捲動時誰在動。

## 解決方法

1. **鎖定外殼高度：** `shell`、`workspace`、`#view-settings`（或同等 view 根）設 `height: 100vh`（或 `height: 100%` 且父層已鎖高）+ `overflow: hidden`；flex 布局下子項必要時 `min-height: 0`。
2. **單一捲動區：** 僅 `.main-body`（或對應內容 wrapper）設 `overflow: auto; min-height: 0; flex: 1`，讓 tab 內長列表在此區捲動。
3. **操作列位置：** `.main-header`（含儲存／套用）置於 `.main-body` 之外，或確保不在 `overflow: auto` 的可捲動子樹內。
4. **驗收：** 開啟最長 tab，捲至底／頂，確認儲存與「新增一列」始終在視窗內；DevTools 檢查捲動元素是 `.main-body` 而非 `html`/`body`。

示意結構：

```
#view-settings  height:100vh; overflow:hidden; display:flex; flex-direction:column
├── .main-header          （不捲動）
└── .main-body            flex:1; min-height:0; overflow:auto
    └── tab 長內容…
```

## 避免方法

- ❌ 僅調 DOM 順序、不調整 height／overflow 鏈
- ❌ 全頁 `min-height: 100vh` 無 `overflow: hidden`，讓 document 捲動
- ❌ 假設 `position: sticky` 在任意祖先 overflow 下都有效（祖先 overflow 非 visible 時行為常不符合預期）
- ✅ 外殼鎖高 + 單一內容 scroll 區
- ✅ flex 子項 `min-height: 0` 配合 `overflow: auto`
- ✅ 長內容手動捲動驗證「凍結」而非只看靜態截圖

## 相關檔案

- `src/settings/page.html` — settings 殼層 DOM：`.main-header`、`.main-body`、各 tab 內容
- settings 相關 CSS（同 repo 內 styles／embedded styles）— `#view-settings`、`shell`／`workspace` 高度與 overflow 規則
