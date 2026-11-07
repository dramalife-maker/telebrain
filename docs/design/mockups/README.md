# 控制台設計稿（參考用）

從 Design 畫布匯出的定案畫板原始碼（`.dc.html`，Design Component 格式）。
**不能直接用瀏覽器開**：它們依賴畫布的執行環境（`support.js`、`<x-dc>` 模板語法）。實作時當作「版面、文案、互動狀態、假資料形狀」的參考，用文字編輯器讀即可。

| 檔案 | 畫面 |
|---|---|
| ComboOverview.dc.html | 總覽（週列、逾期／今天／未排、收件匣入口、agent 進行中、快速新增） |
| ComboCalendar.dc.html | 行事曆（待辦狀態色條、排程詳情、快速新增） |
| ComboInbox.dc.html | 收件匣（待確認／建議／已過期、建議詳情、討論面板） |
| ComboSchedules.dc.html | 排程（篩選、先讀後改、Agent／模型連動、一句話新增） |
| ComboData.dc.html | 情境（全域／專案／聊天，記憶、專案設定、對話紀錄） |
| ComboSettings.dc.html | 設定（分組、先讀後改、白名單、Agent、模型、儲存→套用並重啟） |
| ComboSetup.dc.html | 首次設定 |
| Mobile*.dc.html | 390 寬度版（以 `<dc-import>` 套用上列元件） |

畫布連結與規則見 `../console.md`；後端差距見 `../implementation-gap.md`。
