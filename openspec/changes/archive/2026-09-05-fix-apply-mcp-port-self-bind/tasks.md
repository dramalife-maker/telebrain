<!--
tdd: true
-->

## 1. 預檢豁免

- [x] 1.1 依 Decision「預檢帶入 currently_bound_port」／「失敗語意不變」與 Requirement「Apply and restart runtime in-process」：`probe_normal_start` 接受本 process 已佔用的正式 MCP 位址；同 port 跳過試綁、異 port 仍試綁；設定模式傳 `None`；正常模式套用傳現役 listen；外部佔用新 port／建 App 失敗仍回錯誤；驗證：Apply while still listening on the same MCP port succeeds preflight bind check、Apply to a different occupied MCP port still fails（單元測跳過／試綁分支）、既有 setup apply 路徑不回歸
