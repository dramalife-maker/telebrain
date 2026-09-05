<!--
tdd: true
-->

## 1. 儲存與 Config

- [x] 1.1 依 Decision「欄位名與位置」與 Requirement「app_settings stores operator_salutation」／「Operator salutation is stored and editable in settings」：schema／`ensure_column` 補 `operator_salutation`；load／save 對應 `brain.operator_salutation`（空白→NULL）；驗證：New database has operator_salutation column、Legacy database gains the column、Blank salutation stored as null、Non-empty salutation round-trips（DB／Config／Settings API）

## 2. Hello 與 briefing

- [x] 2.1 依 Requirement「Startup hello includes salutation only when set」／「Startup hello is delivered to the operator home key」與 Decision「hello 句式」：`hello` 依稱呼有無組句；目的地仍為 home key；驗證：Hello without salutation、Hello with salutation
- [x] 2.2 依 Requirement「Brain briefing substitutes the operator placeholder」／「Brain briefing template is stored and assembled from settings」／「Built-in brain briefing default is readable by Settings」與 Decision「briefing 佔位」：組裝替換 `{{operator}}`；內建預設含佔位且 GET `defaults.brain_briefing` 同源；無佔位不附加；驗證：Placeholder replaced with salutation、Empty salutation clears placeholder、No placeholder means no salutation injection、Null briefing uses built-in default、Config GET includes default briefing text、`cargo test` 涵蓋 `briefing`／`hello`

## 3. Settings UI

- [x] 3.1 依 Requirement「Brain section includes operator salutation field」與「Settings UI can edit the brain briefing template」：大腦分類單行欄＋說明；briefing 說明提及 `{{operator}}`；fill／collect／GET／PUT；驗證：Brain section shows salutation field、Empty salutation save clears stored value、Brain section shows briefing editor、相關 `settings` 測試通過
