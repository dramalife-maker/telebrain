updateSettingsState();
refreshShell();
setInterval(refreshShell, POLL_MS);
load().catch(showLoadFailure);
