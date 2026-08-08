//! M3 手動驗收：Rust 版 `Store` 能不能直接開 Python 版正在用的 db 檔並讀出資料。
//!
//! 用法：
//!   cargo run --example db_compat_check -- /path/to/telebrain.db
//!
//! 只讀，不寫入任何會影響原檔的內容（`Store::connect` 只在欄位缺少時才 ALTER TABLE，
//! 對已經是最新 schema 的檔案是 no-op）。

use telebrain::db::store::Store;

#[tokio::main]
async fn main() -> anyhow::Result<()> {
    let path = std::env::args()
        .nth(1)
        .expect("用法：cargo run --example db_compat_check -- <db 檔路徑>");

    println!("開啟 {path} …");
    let store = Store::connect(&path).await?;

    let candidates = store.list_enabled_project_candidates().await?;
    println!("已註冊且 enabled 的專案（{} 個）：", candidates.len());
    for c in &candidates {
        println!("  - {} ({})", c.name, c.description);
    }

    let logs = store.recent_audit_log(5).await?;
    println!("最近 {} 筆 audit_log：", logs.len());
    for line in &logs {
        println!("  - {line}");
    }

    store.close().await;
    println!("讀取成功，schema 相容。");
    Ok(())
}
