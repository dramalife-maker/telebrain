pub mod agents;
pub mod brain;
pub mod chat;
pub mod cli;
pub mod commands;
pub mod config;
pub mod db;
pub mod logging;
pub mod mcp;
pub mod permissions;
pub mod placeholder_status;
pub mod projects;
pub mod scheduler;
pub mod schedules;
pub mod sessions;
pub mod settings;

#[cfg(windows)]
pub mod tray;
