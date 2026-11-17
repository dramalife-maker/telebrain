## 1. 行事曆類型篩選

- [x] 1.1 符合「Calendar type filter」：行事曆圖例列左側顯示各類型切換標籤（必要時加 `無類型`），`aria-pressed` 反映狀態，關閉時變灰並從月曆格、選定日明細、未排日期隱藏該類型待辦，「還有 N 項」只計顯示中的項目；排程與總覽不受影響；隱藏狀態存 localStorage 並在載入時還原（新類型預設顯示、已刪除類型忽略）；全關時顯示 `已隱藏所有類型` 與 `全部顯示`。驗證：scripts/test-control-panel.cjs 新增測試涵蓋全部 scenario（mock API；測試前清空 localStorage），既有 hover 對比測試仍通過，`node scripts/test-control-panel.cjs` 連跑兩次 exit 0。