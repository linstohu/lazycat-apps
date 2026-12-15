const fs = require('node:fs');
const { join } = require('node:path');

const data = process.env.DATA_DIR || '/data';
const id = 'lazycat-starter';
const profiles = join(data, 'profiles');
const configuration = join(data, 'active.yaml');
const template = join(__dirname, '..', 'starter.yaml');

if (!fs.existsSync(profiles) && !fs.existsSync(configuration)) {
  const staging = fs.mkdtempSync(join(data, '.profiles-'));
  try {
    fs.copyFileSync(template, join(staging, `${id}.yaml`));
    fs.writeFileSync(join(staging, 'index.json'), JSON.stringify([
      { id, name: '默认配置 / Starter', type: 'local', updatedAt: Date.now() },
    ]));
    fs.writeFileSync(join(staging, 'state.json'), JSON.stringify({ activeId: id }));
    fs.renameSync(staging, profiles);
  } finally {
    if (fs.existsSync(staging)) fs.rmSync(staging, { recursive: true });
  }
}

const statePath = join(profiles, 'state.json');
if (!fs.existsSync(configuration) && fs.existsSync(statePath)) {
  const state = JSON.parse(fs.readFileSync(statePath, 'utf8'));
  const starter = join(profiles, `${id}.yaml`);
  if (state.activeId === id && fs.existsSync(starter)) {
    const pending = `${configuration}.starter`;
    fs.copyFileSync(starter, pending);
    fs.renameSync(pending, configuration);
  }
}
