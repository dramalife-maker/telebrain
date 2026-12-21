<tl;dr>

- **何時要想起這則：** 動到工作室（studio）選用 AI 執行者的邏輯，或任何以「使用者自取的名稱」去解析資源（agent、專案、標籤）時。
- **不要做：**
  - 用 agent 名稱（使用者自取）當程式內的固定識別。
  - 測試環境的 agent 名稱與種類名稱相同，讓寫死的名稱恰好通過測試。
- **要做：**
  - 設定存 `provider_id`，依 provider 的種類（如 `claude-code`）判斷能力。
  - 沒有可用 provider 時，在表單上明說，不靜默失敗。
  - 測試用的 agent 名稱必須與種類名稱不同。
- **意圖：** 擁有者想自己指定工作室用哪個 AI、能碰哪些專案，不依賴名稱剛好相同。
- **自問：** 這個值是系統定義的，還是使用者取的？使用者取的，不可當識別。

</tl;dr>

## 使用者為何希望這樣改（意圖）

擁有者想自己指定工作室用哪個 AI、能碰哪些專案。工作室不應該依賴某個 agent「剛好叫這個名字」。

## 問題描述

工作室第一版（commit `3959d38b`）部署後，擁有者第一次試用就不能用。

## 原因

`services/conversation/studio.go` 寫死 `const studioAgent = "claude-code"`，並用這個 agent 名稱去解析執行者。agent 名稱是使用者自己取的，正式環境沒有叫這個名字的 agent。測試環境剛好有同名 agent，所以測試全綠。

## 解法（`8f659edb`）

- 工作室改存 `provider_id`。
- Resolver 增加 `ResolveProvider`／`CheckProvider`，依 provider 的種類（`claude-code`）判斷。
- 沒有可用 provider 時，在表單上明說。

## 避免方法

- 可由使用者命名的東西，不可當識別。
- 測試的 agent 名稱必須與種類名稱不同，否則寫死名稱的錯誤會被測試掩蓋。

## 相關檔案

- `services/conversation/studio.go`
- `services/agent/resolver.go`
