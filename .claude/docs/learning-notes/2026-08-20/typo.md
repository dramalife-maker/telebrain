# #view-project 面板漏加共用 CSS 規則，視窗縮放時版面跑掉

<tl;dr>
**何時要想起這則：**
修改或新增 `src/settings/page.html` 內的面板元素（如 `#view-status, #view-logs, #view-memory` 等），或在 UI 上進行自適應佈局相關改動時。

**不要做：**
- 新增面板時只考慮新面板的樣式，不檢查現有「同類面板」的相關 CSS 是否已應用
- 看到「某些分頁有自適應，某些分頁沒有」的不一致，卻沒有回頭梳理整個樣式規則清單
- 信賴 CSS 選擇器的完整性而不定期檢查

**要做：**
- 新增/修改面板時，主動搜尋「同類面板的共用 CSS 規則」（如 `#view-a, #view-b, #view-c { ... }`），確認新面板是否應該被加入
- 對每個共用規則的選擇器清單做一遍 audit：「這裡列了所有應該套用這個規則的面板嗎？」
- 更根本的解決方案：改用共用 class（如 `.tool-panel`）取代逐一列舉 id 選擇器

**意圖：**
讓所有「相同類型」的 UI 元件有一致的自適應行為，避免某個面板因為漏加樣式就產生怪異的縮放體驗。

**自問：**
- 這是新增面板嗎？有沒有檢查共用選擇器清單？
- 有沒有 class-based 的共用規則我可以用，而不是 id-based 硬編？
</tl;dr>

## 問題描述

`src/settings/page.html` 中有一條共用 CSS 規則：

```css
#view-status, #view-logs, #view-memory, #view-session, #view-schedule {
    flex: 1;
    padding: 24px 28px;
    overflow: auto;
}
```

這條規則用來讓這些分頁面板能在桌面 app 視窗縮放時正確自適應（該滾動的滾動、不會撐爆版面）。

但 `#view-project`（專案分頁）沒有被加進這條共用規則裡，導致：
- 專案分頁在視窗縮小時版面行為跟其他分頁不一致
- 容易跑版/溢出

另外還發現相關的子元件樣式問題：
- `.project-name` 欄位沒有做 `overflow: hidden; text-overflow: ellipsis`（只有 `.project-path` 有做）
- `.project-summary-side`（右側的 badge/編輯/刪除按鈕群）沒有 `flex-wrap`，在窄視窗下容易被擠出版面

## 錯誤原因

專案分頁（Project tab）是比 Session/排程分頁更早期就存在的功能。後續新增 Session 分頁、排程分頁時，工程師把新面板加進了共用 CSS 規則的選擇器清單，但沒有回頭檢查「既有面板」是否本來就漏掉了。

屬於新增功能時沒做「順手檢查同類既有程式碼一致性」的疏漏。

## 解決方法

1. **加入共用 CSS 規則**：把 `#view-project` 加入選擇器清單，並補上 `min-width: 0`：

```css
#view-status, #view-logs, #view-memory, #view-session, #view-schedule, #view-project {
    flex: 1;
    min-width: 0;  /* 讓 flex 子元件能正確縮小 */
    padding: 24px 28px;
    overflow: auto;
}
```

2. **修複 .project-name 溢出**：

```css
.project-name {
    overflow: hidden;
    text-overflow: ellipsis;
    max-width: 40%;  /* 根據實際佈局調整 */
}
```

3. **修複 .project-summary-side 擁擠問題**：

```css
.project-summary {
    display: flex;
    flex-wrap: wrap;  /* 允許換行 */
}

.project-summary-side {
    display: flex;
    flex-wrap: wrap;  /* 按鈕群也允許換行 */
    gap: 8px;
}
```

## 根本預防方法

改用共用 class 而不是逐一列舉 id 選擇器：

```html
<div id="view-project" class="tool-panel">...</div>
<div id="view-session" class="tool-panel">...</div>
<div id="view-schedule" class="tool-panel">...</div>
```

```css
.tool-panel {
    flex: 1;
    min-width: 0;
    padding: 24px 28px;
    overflow: auto;
}
```

這樣新增面板時只需要加上 `class="tool-panel"`，自動就能套用共用樣式。

## 相關檔案

- `src/settings/page.html` - 所有分頁面板的 HTML 和 CSS
