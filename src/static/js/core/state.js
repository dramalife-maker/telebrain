const form = document.getElementById('form');
const banner = document.getElementById('banner');
let chatPlatform = 'telegram';
let simpleMode = false;
let activeTool = 'overview';
let dataSection = 'memories';
let selectedInboxSection = null;
let logsTimer = null;
const POLL_MS = 3000;
let savedBaseline = null;
let savedConfig = null;
let pendingApply = false;
let settingsBusy = '';
let settingsSection = 'chat';
const settingsChannel = typeof BroadcastChannel === 'function' ? new BroadcastChannel('telebrain-settings') : null;
let controlSequence = 0;
/** GET /settings/api/config 的唯讀 defaults；載入預設按鈕從此取值。 */
let settingsDefaults = null;
