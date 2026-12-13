# 對外入口：拒絕路徑也要防資源耗盡與洗 log

- 日期：2026-12-13
- 類型：security
- 相關 change：external-mcp-gateway、external-ai-lockdown（封存於 b948be10）

## 發生什麼

外部 MCP 入口（Funnel 公開）驗收時，主要的認證檢查都有測試守住（停用 client、Host 檢查），但安全 hook 連續指出三個只發生在「拒絕路徑」的問題，前兩個都經過了初版驗收：

1. 同時連線上限 256 是全域的。沒帶 token 的連線被拒後，keep-alive 仍可閒置到 IdleTimeout，佔住名額，擁有者自己的外部 AI 就要排隊。補法：refuse 一律帶 `Connection: close`，IdleTimeout 縮短到 15 秒（1c8b1c93）。
2. 401／421 每次都寫一行 warn。沒 token 的請求只要大量送，就能把日檔洗滿。補法：每 60 秒最多 20 行，超過的只計數（6a75c507）。
3. Origin 的 warn 原本寫在認證之前，帶 Origin 的未授權請求不受上限限制。補法：改成只記被服務的請求，拒絕的紀錄改帶 has_origin。

另外，確認卡（mytodo_start／complete／cancel／update）讀到外部待辦時沒有標記也沒消毒。規格只列了 list／completed／get，漏掉輸出同一筆資料的其他工具（54c4a954 補）。

## 規則

- 對外公開的入口驗收時，除了「誰能進來」，也要逐一看拒絕路徑：拒絕後連線是否關閉、拒絕是否寫 log、有沒有限量、檢查順序是否讓未授權請求先觸發較貴的動作。
- per-IP 限制在 Funnel／Tunnel 後面無效（來源都是代理），只能用全域上限加上快速釋放。
- 規格寫「哪些工具要標記外部資料」時，要用 grep 找出所有輸出同一種資料的地方，而不是只列查詢工具。
- 拿掉一個資料表欄位的開關或新增 migration 時，如果它還沒進任何 tag 且正式環境沒跑過（`git tag --contains <commit>` 為空），可以直接改該 migration；否則一律新增 migration。
