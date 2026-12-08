# 卡片標題不要直接用 AI 會改寫的欄位

- 日期：2026-12-08
- 類型：design

## 發生什麼

建議卡片的標題原本直接用 AI 寫的 summary。重新評估判「更新」時，AI 會把前因後果都補進 summary，所以標題一輪比一輪長，清單和 Telegram 通知的第一行越來越難讀。

advice-title 的做法：

- result_json 加一個 `title`（20 字內）。初次 suggest 時必填。
- 重新評估和提議可以給新標題；沒給或給空白，就沿用已存的標題。寫入的 SQL 從當下已存的 result_json 取出 title 再合併，不會被新結果蓋掉。
- 舊卡沒有 title，顯示時退回 summary，不回填。
- title 納入內容指紋；沒有 title 的舊資料，指紋維持不變。

驗收時的變異：把寫入 SQL 保留舊 title 的那段改成 NULL，`Test_CommitReeval_KeepsTheTitleUnlessANewOneIsGiven` 會失敗。

## 規則

- 給人辨識用的欄位（標題、名稱）要和 AI 每輪會重寫的內容（摘要、事實）分開存。前者寫入一次之後，只有在明確給了新值時才改。
- 「沿用舊值」寫在資料庫寫入那一層（SQL 取當下已存的值），不要靠呼叫端先讀再傳回，否則同時進行的更新會互相蓋掉。
- 新增可選欄位時，舊資料的顯示退回值與指紋相容性都要有測試。
