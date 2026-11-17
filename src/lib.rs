pub mod agents;
pub mod brain;
pub mod chat;
pub mod cli;
pub mod commands;
pub mod config;
pub mod db;
pub mod doc_downloads;
pub mod followup;
pub mod heartbeat;
pub mod inbox;
pub mod logging;
pub mod mcp;
pub mod permissions;
pub mod placeholder_status;
pub mod projects;
pub mod schedule_create;
pub mod schedule_draft;
pub mod schedule_templates;
pub mod scheduler;
pub mod schedules;
pub mod sessions;
pub mod settings;
pub mod telegram_user;
pub mod todo_sync;

#[cfg(windows)]
pub mod tray;
