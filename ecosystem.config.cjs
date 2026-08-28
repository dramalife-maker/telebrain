/** PM2 開發用：cargo run -- --console telebrain.db（見 scripts/pm2-dev.cmd）。 */
const os = require('os');
const path = require('path');

const repoRoot = __dirname;
const home = process.env.USERPROFILE || os.homedir();
const cargoBin = path.join(home, '.cargo', 'bin');

module.exports = {
  apps: [
    {
      name: 'telebrain-dev',
      script: 'cmd.exe',
      args: '/c scripts\\pm2-dev.cmd',
      interpreter: 'none',
      cwd: repoRoot,
      env: {
        RUST_LOG: 'telebrain=debug',
        TELEBRAIN_LOG_DIR: path.join(repoRoot, 'logs'),
        PATH: `${cargoBin};${process.env.PATH || ''}`,
      },
      autorestart: true,
      max_restarts: 10,
      min_uptime: '30s',
      kill_timeout: 30000,
    },
  ],
};
