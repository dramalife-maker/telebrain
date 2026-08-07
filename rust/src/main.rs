mod chat;
mod config;

use std::path::PathBuf;

use config::Config;

fn main() -> anyhow::Result<()> {
    tracing_subscriber::fmt()
        .with_env_filter(
            tracing_subscriber::EnvFilter::try_from_default_env()
                .unwrap_or_else(|_| tracing_subscriber::EnvFilter::new("info")),
        )
        .init();

    let config_path = std::env::args()
        .nth(1)
        .map(PathBuf::from)
        .unwrap_or_else(|| PathBuf::from("config.yaml"));

    let config = Config::load(&config_path)?;
    tracing::info!(
        agent = %config.brain.agent,
        chats = config.chat.allowed.len(),
        "telebrain 設定載入成功"
    );

    Ok(())
}
