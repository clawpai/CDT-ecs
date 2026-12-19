'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

const root = path.join(__dirname, '..');
const tpl = fs.readFileSync(path.join(root, 'template.html'), 'utf8');
const appJs = fs.readFileSync(path.join(root, 'static/js/app.js'), 'utf8');
const apiJs = fs.readFileSync(path.join(root, 'static/js/api.js'), 'utf8');
const dockerfile = fs.readFileSync(path.join(root, 'Dockerfile'), 'utf8');
const entrypoint = fs.readFileSync(path.join(root, 'docker/entrypoint-go.sh'), 'utf8');
const installSh = fs.readFileSync(path.join(root, 'install.sh'), 'utf8');
const deploySh = fs.readFileSync(path.join(root, 'deploy.sh'), 'utf8');

test('frontend P0/P1/P2 fixes are intact in template.html, app.js and api.js', () => {
  // Dead historyModal & historyChartEl removed completely.
  assert.ok(!tpl.includes('historyModal.open'), 'dead historyModal should be removed from template.html');
  assert.ok(!appJs.includes('historyModal'), 'dead historyModal should be removed from app.js');
  assert.ok(!appJs.includes('historyChartEl'), 'removed historyChartEl must not remain in app.js');

  // API key prefix does not append duplicate ellipsis.
  assert.ok(!tpl.includes('{{ k.keyPrefix }}...'), 'API key prefix should not render duplicate ellipsis');
  assert.ok(!appJs.includes('${k.keyPrefix}...'), 'API key revoke prompt should not render duplicate ellipsis');

  // logController.state.pollError rendered in template.
  assert.ok(tpl.includes('logController.state.pollError'), 'logs panel should render pollError notice');

  // DNS record inline editing & TTL control present.
  assert.ok(tpl.includes('editDNSRecord(rec)'), 'DNS table should expose edit button');
  assert.ok(tpl.includes('dnsForm.ttl'), 'DNS form should expose TTL selector');

  // Failed EIP replacement recovery controls present.
  assert.ok(tpl.includes('retryFailedEip('), 'EIP modal/drawer should expose retryFailedEip');
  assert.ok(appJs.includes("postJSON('retry_eip_replace'"), 'app.js should call retry_eip_replace');

  // Keepalive modal reloads target instance on dropdown change.
  assert.ok(tpl.includes('@change="onKeepaliveAccountChange"'), 'keepaliveModal should reload rule on account change');

  // Spot modal clears stale imageId on OS change.
  assert.ok(tpl.includes('@change="onSpotOsChange"'), 'spotModal should clear stale imageId on OS change');

  // Webhook preset change clears stale custom body.
  assert.ok(tpl.includes('@change="onWebhookPresetChange"'), 'webhook preset selector should clear stale body');

  // onRotMemberDrop does NOT double-splice memberConfigs after syncRotationMemberConfigs.
  const dropMatch = appJs.match(/const onRotMemberDrop = [\s\S]*?^\s{6}\};/m);
  assert.ok(dropMatch, 'onRotMemberDrop should exist');
  assert.ok(!dropMatch[0].includes('cfgs.splice'), 'onRotMemberDrop must not double-splice memberConfigs');

  // closeAllModals resolves open confirmDialog promise instead of only flipping open=false.
  const closeMatch = appJs.match(/const closeAllModals = [\s\S]*?^\s{6}\};/m);
  assert.ok(closeMatch && closeMatch[0].includes('resolveConfirm(false)'), 'closeAllModals must resolve confirmDialog');

  // buildSettingsSnapshot ignores server-side read-only passkey_count, and persistConfig preserves it.
  assert.ok(apiJs.includes('const { Accounts, passkey_count, ...rest } = cfg;'), 'buildSettingsSnapshot should exclude passkey_count');
  assert.ok(apiJs.includes('passkey_count: canonicalPasskeyCount'), 'persistConfig must preserve passkey_count');

  // Non-classic themes expose local GIF controls and privacy masks local GIF.
  assert.ok(appJs.includes('if(!privacy.value && gifSelected.value)'), 'displayedLogo must respect privacy for localGif');
});

test('deploy scripts and Dockerfile fixes are intact', () => {
  assert.ok(dockerfile.includes('/usr/local/bin/ecs-controller'), 'Dockerfile must expose ecs-controller in PATH');
  assert.ok(entrypoint.includes('brand-logo.png') && entrypoint.includes('brand-logo.webp'), 'entrypoint-go.sh must protect brand-logo.* files');
  assert.ok(deploySh.includes('export COMPOSE_PROJECT_NAME='), 'deploy.sh must export COMPOSE_PROJECT_NAME');
  assert.ok(installSh.includes('dir_specified=1') && installSh.includes('branch_specified=1'), 'install.sh must honor explicit --dir and --branch flags');
  assert.ok(installSh.includes('+refs/heads/$BRANCH:refs/remotes/origin/$BRANCH'), 'install.sh must fetch explicit refspec for shallow clones');
});

test('every Vue template handler and v-model root is exported by app.js setup()', () => {
  const insightsJs = fs.readFileSync(path.join(root, 'static/js/insights.js'), 'utf8');
  const retIdx = appJs.lastIndexOf('      return {');
  assert.ok(retIdx > 0, 'setup return block not found');
  const insightsRetIdx = insightsJs.lastIndexOf('return {');
  const retBlock = appJs.slice(retIdx) + '\n' + (insightsRetIdx > 0 ? insightsJs.slice(insightsRetIdx) : '');
  const exported = new Set();
  for (const m of retBlock.matchAll(/\b([A-Za-z_$][A-Za-z0-9_$]*)\b/g)) {
    exported.add(m[1]);
  }
  const builtins = new Set(['true', 'false', 'null', 'undefined', 'event', '$event', 'window', 'document', 'Math', 'Number', 'String', 'Boolean', 'Date', 'Array', 'Object', 'JSON', 'encodeURIComponent']);

  // Check @click/@change/@submit handlers calling a top-level identifier function.
  for (const m of tpl.matchAll(/@(?:click|change|submit|input)(?:\.[a-z]+)*="([A-Za-z_$][A-Za-z0-9_$]*)(?:\(|")/g)) {
    const fn = m[1];
    if (!builtins.has(fn)) {
      assert.ok(exported.has(fn), `template handler ${fn} is not returned by app.js setup()`);
    }
  }
  // Collect v-for loop aliases dynamically so loop variables are never flagged.
  const loopVars = new Set();
  for (const m of tpl.matchAll(/v-for="(?:\(\s*([A-Za-z_$][A-Za-z0-9_$]*)|([A-Za-z_$][A-Za-z0-9_$]*))\s*(?:,|\s+(?:in|of)\s+)/g)) {
    loopVars.add(m[1] || m[2]);
  }
  // Check v-model roots.
  for (const m of tpl.matchAll(/v-model(?:\.[a-z]+)*="([A-Za-z_$][A-Za-z0-9_$]*)/g)) {
    const rootIdent = m[1];
    if (loopVars.has(rootIdent)) continue;
    assert.ok(exported.has(rootIdent), `v-model root ${rootIdent} is not returned by app.js setup()`);
  }
});

test('Track 3: labeling, account distinction, quick ops, composite OR/AND rotation & privacy guards', () => {
  const vm = require('node:vm');
  const appCss = fs.readFileSync(path.join(root, 'static/css/app.css'), 'utf8');
  const themesCss = fs.readFileSync(path.join(root, 'static/css/themes.css'), 'utf8');

  // 1. Asset cache-busters bumped cleanly
  assert.ok(tpl.includes('static/css/app.css?v=__ASSET_VERSION__-cost8'), 'app.css cache-buster bumped');
  assert.ok(tpl.includes('static/css/themes.css?v=__ASSET_VERSION__-themes13'), 'themes.css cache-buster bumped');
  assert.ok(tpl.includes('static/js/app.js?v=__ASSET_VERSION__-themes9'), 'app.js cache-buster bumped');

  // 2. New labeling & account quick-ops endpoints wired
  assert.ok(appJs.includes("postJSON('save_instance_label'"), 'save_instance_label endpoint wired');
  assert.ok(appJs.includes("postJSON('batch_label_instances'"), 'batch_label_instances endpoint wired');
  assert.ok(appJs.includes("postJSON('save_account_group_label'"), 'save_account_group_label endpoint wired');

  // 3. Universal helpers, modals, filters & account grouping wired
  for (const sym of [
    'COLOR_TAGS', 'QUICK_TAG_PRESETS', 'instDisplayName', 'instAccountLabel',
    'instAccountSite', 'instAccountColor', 'instOptionLabel', 'protectedLabel',
    'instanceAccountFilter', 'instanceTagFilter', 'instanceGroupByAccount',
    'labelModal', 'batchLabelModal', 'accountLabelModal'
  ]) {
    assert.ok(appJs.includes(sym), `app.js must define ${sym}`);
  }
  assert.ok(tpl.includes('labelModal.open'), 'labelModal rendered in template.html');
  assert.ok(tpl.includes('batchLabelModal.open'), 'batchLabelModal rendered in template.html');
  assert.ok(tpl.includes('accountLabelModal.open'), 'accountLabelModal rendered in template.html');
  assert.ok(tpl.includes('openLabelModal('), 'quick 标注 button present');
  assert.ok(tpl.includes('openAccountLabelModal('), 'quick 改名/色标 button present');
  assert.ok(tpl.includes('jumpToAccountInstances('), 'clickable account pill & count jump present');
  assert.ok(tpl.includes('toggleGroupByAccount'), 'group-by-account toggle present');
  assert.ok(tpl.includes('dnsForm.note'), 'DNS record note input present');
  assert.ok(tpl.includes('rotationModal.form.note'), 'Rotation group note input present');

  // 4. Composite OR/AND rotation UI & 5th wizard scenario wired
  assert.ok(appJs.includes("id: 'composite_or_and'"), '5th wizard scenario composite_or_and defined');
  assert.ok(appJs.includes("rg.mode === 'budget' || rg.mode === 'composite'"), 'composite evaluation calls budget_rotation_group');
  assert.ok(tpl.includes('<option value="composite">'), 'composite option present in selectors');
  assert.ok(tpl.includes('composite-rule-box'), 'composite condition builder present in template.html');
  assert.ok(tpl.includes('compositeRuleSummary'), 'live composite rule summary present');

  // 5. Privacy mask safety invariants
  assert.match(appJs, /protectedName\s*=\s*i\s*=>[\s\S]*?if\s*\(\s*i\.customName\s*\)\s*return\s+true/, 'protectedName must mask customName in privacy mode');
  assert.match(appJs, /instAccountLabel\s*=\s*\(inst\)\s*=>[\s\S]*?if\s*\(\s*privacy\.value\s*\)\s*return\s+`账号 #\$\{accountIndexOf\(inst\)\}`/, 'instAccountLabel must mask account remark as 账号 #N in privacy mode');
  assert.ok(tpl.includes('v-if="!privacy && rec.note"'), 'DNS note must be hidden in privacy mode');
  assert.ok(tpl.includes('v-if="!privacy && rg.plan?.note"'), 'Rotation group note must be hidden in privacy mode');
  assert.ok(tpl.includes('v-if="!privacy && acc.note"'), 'Account note must be hidden in privacy mode');

  // 6. CSS 12-theme compatibility, deterministic fixed tracks & Shadcn UI polish
  for (const cls of ['.acct-pill', '.color-dot', '.user-tag', '.inst-sub-meta', '.orig-name-sub', '.acct-group-head', '.color-swatch-row', '.tag-filter-bar', '.composite-rule-box']) {
    assert.ok(appCss.includes(cls), `app.css must style ${cls}`);
  }
  assert.ok(appCss.includes('.book-identity small.acct-note-line{font-family:inherit}'), 'app.css must give .acct-note-line higher specificity than .book-identity small');
  assert.ok(themesCss.includes('.book-identity small.acct-note-line { font-family: inherit; }'), 'themes.css must preserve sans font-family for .acct-note-line');
  assert.ok(themesCss.includes(':root[data-style="shadcn"] .acct-pill'), 'themes.css must polish new components for shadcn');
  assert.ok(themesCss.includes(':root[data-style="shadcn"] .composite-rule-box'), 'themes.css must polish composite builder for shadcn');
  assert.doesNotMatch(themesCss, /minmax\([^)]*auto\)/, 'themes.css must NOT use minmax(..., auto) on .fleet-row or .book-row');
  assert.ok(themesCss.includes('@media (min-width: 1001px) and (max-width: 1180px)'), 'themes.css must split 1001-1180px breakpoint');
  assert.ok(themesCss.includes('@media (min-width: 791px) and (max-width: 1000px)'), 'themes.css must split 791-1000px breakpoint');
  assert.ok(themesCss.includes('UNIFIED PIXEL-LOCKED TOPBAR SKELETON'), 'themes.css must enforce unified locked topbar across all 12 themes');
  assert.ok(appCss.includes('html{scrollbar-gutter:stable}'), 'app.css must lock scrollbar gutter to prevent horizontal shift across tabs');
  assert.ok(tpl.includes('static/js/boot-init.js?v=__ASSET_VERSION__'), 'template.html must synchronously restore theme/auth-hint in <head>');
  assert.ok(tpl.indexOf('boot-init.js') < tpl.indexOf('static/css/app.css'), 'boot-init.js must execute before stylesheets');
  assert.doesNotMatch(tpl, /v-if="booting"\s+class="auth-stage"/, 'booting state must never render login .auth-stage wallpaper');
  assert.ok(tpl.includes('v-if="bootError"'), 'template.html must render bootError retry UI instead of flashing login screen on transient network errors');
  assert.ok(tpl.includes('initialDataLoaded && !config.Accounts.length'), 'empty-account welcome card must wait for initialDataLoaded');
  assert.ok(appJs.includes('ecs_auth_hint') && appJs.includes('runBootCheck') && appJs.includes('unauthVerifyPromise'), 'app.js must implement zero-flash auth hydration and verified unauthorized guard');

  // 7. All 8 audit fixes + .orig-name-sub visual polish verified
  // Fix #1: runWizardPreflight sends mode + composite params; selectWizardScenario resets preflight.
  const preflightMatch = appJs.match(/const runWizardPreflight = async[\s\S]*?^\s{6}\};/m);
  assert.ok(preflightMatch, 'runWizardPreflight should exist');
  for (const field of ['mode: f.mode', 'triggerLogic', 'triggerTrafficGb', 'triggerDurationHours', 'triggerBudgetLimit', 'compositeExhaustedAction']) {
    assert.ok(preflightMatch[0].includes(field), `runWizardPreflight must include ${field}`);
  }
  const selectScenarioMatch = appJs.match(/const selectWizardScenario = [\s\S]*?^\s{6}\};/m);
  assert.ok(selectScenarioMatch && selectScenarioMatch[0].includes('wizardModal.preflight = null;'), 'selectWizardScenario must reset wizardModal.preflight');

  // Fix #2 visual polish: .orig-name-sub sits on its own subtle line below .server-title-row (not inline next to .name).
  assert.ok(tpl.includes('class="orig-name-sub mono"'), 'Instances table must render .orig-name-sub on its own line');
  const titleRows = [...tpl.matchAll(/<div class="server-title-row">[\s\S]*?<\/div>/g)];
  assert.ok(titleRows.length >= 2, 'expected server-title-row blocks in grouped and main tables');
  for (const m of titleRows) {
    assert.ok(!m[0].includes('orig-cloud-name') && !m[0].includes('orig-name-sub'), '.server-title-row must not share horizontal space with orig-cloud-name or orig-name-sub');
  }

  // Fix #3: execute real durationToHours, unpackDurationHours & onDurationUnitSwitch helpers via vm.
  const durSnippetMatch = appJs.match(/const durationToHours = [\s\S]*?const buildCompositeRuleSummary =/);
  assert.ok(durSnippetMatch, 'duration helper block must exist in app.js');
  const durCode = durSnippetMatch[0].replace(/const buildCompositeRuleSummary =$/, '')
    + '\nmodule.exports = { durationToHours, unpackDurationHours, onDurationUnitSwitch };';
  const durSandbox = { module: { exports: {} }, rotationModal: { form: {} }, wizardModal: { form: {} } };
  vm.runInNewContext(durCode, durSandbox);
  const { durationToHours, unpackDurationHours, onDurationUnitSwitch } = durSandbox.module.exports;

  // hour -> day must NOT clamp to 0.5; 6h -> 0.25d, 1h -> 0.05d floor, 12h -> 0.5d
  const formA = { triggerDurationUnit: 'hour', triggerDurationValue: 6 };
  onDurationUnitSwitch(formA, 'day');
  assert.equal(formA.triggerDurationUnit, 'day');
  assert.equal(formA.triggerDurationValue, 0.25);
  onDurationUnitSwitch(formA, 'hour');
  assert.equal(formA.triggerDurationUnit, 'hour');
  assert.equal(formA.triggerDurationValue, 6);

  const formB = { triggerDurationUnit: 'hour', triggerDurationValue: 1 };
  onDurationUnitSwitch(formB, 'day');
  assert.equal(formB.triggerDurationValue, 0.05);

  const formC = { triggerDurationUnit: 'day', triggerDurationValue: 1.5 };
  onDurationUnitSwitch(formC, 'hour');
  assert.equal(formC.triggerDurationValue, 36);
  onDurationUnitSwitch(formC, 'day');
  assert.equal(formC.triggerDurationValue, 1.5);

  // unpackDurationHours preserves half-day multiples (12h -> 0.5 day, 36h -> 1.5 day, 744h -> 31 day)
  assert.deepEqual({ ...unpackDurationHours(12) }, { enabled: true, value: 0.5, unit: 'day' });
  assert.deepEqual({ ...unpackDurationHours(36) }, { enabled: true, value: 1.5, unit: 'day' });
  assert.deepEqual({ ...unpackDurationHours(72) }, { enabled: true, value: 3, unit: 'day' });
  assert.deepEqual({ ...unpackDurationHours(744) }, { enabled: true, value: 31, unit: 'day' });
  assert.deepEqual({ ...unpackDurationHours(6) }, { enabled: true, value: 6, unit: 'hour' });
  assert.deepEqual({ ...unpackDurationHours(18) }, { enabled: true, value: 18, unit: 'hour' });
  assert.equal(durationToHours(31, 'day'), 744);

  // template duration inputs use min="0.05", step="any", dynamic :max="... ? 31 : 744"
  assert.ok(tpl.includes('min="0.05" step="any" :max="rotationModal.form.triggerDurationUnit === \'day\' ? 31 : 744"'), 'rotationModal duration input must use dynamic 31/744 max & step=any');
  assert.ok(tpl.includes('min="0.05" step="any" :max="wizardModal.form.triggerDurationUnit === \'day\' ? 31 : 744"'), 'wizardModal duration input must use dynamic 31/744 max & step=any');

  // saveRotationGroup, wizardNextStep, submitRotationWizard validate duration in [1/60, 744]
  const saveRotMatch = appJs.match(/const saveRotationGroup = async[\s\S]*?^\s{6}\};/m);
  assert.ok(saveRotMatch && saveRotMatch[0].includes('1 / 60') && saveRotMatch[0].includes('<= 744'), 'saveRotationGroup must validate duration [1/60, 744]');
  const wizNextMatch = appJs.match(/const wizardNextStep = async[\s\S]*?^\s{6}\};/m);
  assert.ok(wizNextMatch && wizNextMatch[0].includes('1 / 60') && wizNextMatch[0].includes('<= 744'), 'wizardNextStep Step 3 must validate duration [1/60, 744]');

  // Fix #4: composite exhausted phase badge
  assert.ok(tpl.includes("((rg.phase==='budget_exhausted' && rg.mode==='composite') || rg.phase==='composite_exhausted') ? '全员达月度红线'"), 'composite budget_exhausted must display 全员达月度红线');

  // Fix #5: handleLogoutLocal full cleanup
  const logoutMatch = appJs.match(/const handleLogoutLocal = \(\) => \{[\s\S]*?^\s{6}\};/m);
  assert.ok(logoutMatch, 'handleLogoutLocal should exist');
  for (const token of [
    'labelModal.inst = null', 'Object.assign(labelModal.form', 'Object.assign(batchLabelModal',
    'Object.assign(accountLabelModal.form', 'cancelEditDNSRecord()', 'wizardModal.preflight = null',
    "wizardModal.form.note = ''", "rotationModal.form.note = ''",
    "instanceSearch.value = ''", "instanceFilter.value = 'all'", "instanceOwnerFilter.value = 'all'",
    "instanceAccountFilter.value = 'all'", "instanceTagFilter.value = ''"
  ]) {
    assert.ok(logoutMatch[0].includes(token), `handleLogoutLocal must reset ${token}`);
  }

  // Fix #6: Enter-key re-entrancy guards
  assert.match(appJs, /const saveInstanceLabel = async \(\) => \{\s*if \(labelModal\.busy\) return;/, 'saveInstanceLabel must guard labelModal.busy');
  assert.match(appJs, /const saveBatchLabel = async \(\) => \{\s*if \(batchLabelModal\.busy\) return;/, 'saveBatchLabel must guard batchLabelModal.busy');
  assert.match(appJs, /const saveAccountGroupLabel = async \(\) => \{\s*if \(accountLabelModal\.busy\) return;/, 'saveAccountGroupLabel must guard accountLabelModal.busy');

  // Fix #7: saveAccountGroupLabel clears child instance accountRemark & remark cleanly
  const saveAccLabelMatch = appJs.match(/const saveAccountGroupLabel = async[\s\S]*?^\s{6}\};/m);
  assert.ok(saveAccLabelMatch && saveAccLabelMatch[0].includes('inst.accountRemark = nextRemark;') && saveAccLabelMatch[0].includes('inst.remark = nextRemark;'), 'saveAccountGroupLabel must update both inst.accountRemark and inst.remark cleanly on empty clear');

  // 8. Vue 3 template compiles cleanly with zero syntax/directive errors
  const start = tpl.indexOf('<div id="app"');
  const end = tpl.lastIndexOf('<script src=');
  const appHtml = tpl.slice(start, end);
  const vueSrc = fs.readFileSync(path.join(root, 'static/vue.global.prod.js'), 'utf8');
  const mockEl = () => ({ style: {}, setAttribute() {}, getAttribute() { return ''; }, innerHTML: '', textContent: '', children: [{}] });
  const ctx = {
    console, window: {}, self: {},
    document: { createElement: mockEl, createElementNS: mockEl, createTextNode: mockEl, createComment: mockEl, querySelector: () => null },
    navigator: { userAgent: '' }, SVGElement: function () {}, Element: function () {}
  };
  ctx.globalThis = ctx;
  vm.runInNewContext(vueSrc, ctx);
  const Vue = ctx.Vue || ctx.window.Vue;
  const compileErrors = [];
  const fn = Vue.compile(appHtml, { decodeEntities: (s) => s, onError: (e) => compileErrors.push(e) });
  assert.equal(compileErrors.length, 0, `Vue.compile errors: ${compileErrors.map((e) => e.message).join('; ')}`);
  assert.equal(typeof fn, 'function');
});

test('Track C: privacy guards, duration/currency formatting, China/Intl parity, charts ResizeObserver & CSS fixes', () => {
  const vm = require('node:vm');
  const appCss = fs.readFileSync(path.join(root, 'static/css/app.css'), 'utf8');
  const themesCss = fs.readFileSync(path.join(root, 'static/css/themes.css'), 'utf8');
  const chartsSrc = fs.readFileSync(path.join(root, 'static/js/charts.js'), 'utf8');

  // 1. Execute real formatBurnMinutes, formatHumanDurationMinutes, formatCooldownSeconds & formatMoneyPrecise
  const burnMatch = appJs.match(/const formatBurnMinutes = [\s\S]*?const formatBurstRate =/);
  assert.ok(burnMatch, 'formatBurnMinutes block must exist in app.js');
  const moneyMatch = appJs.match(/const formatMoneyPrecise = [\s\S]*?const healthStateLabel =/);
  assert.ok(moneyMatch, 'formatMoneyPrecise block must exist in app.js');
  const helperCode = burnMatch[0].replace(/const formatBurstRate =$/, '')
    + '\n' + moneyMatch[0].replace(/const healthStateLabel =$/, '')
    + '\nmodule.exports = { formatBurnMinutes, formatHumanDurationMinutes, formatCooldownSeconds, formatMoneyPrecise };';
  const helperSandbox = { module: { exports: {} } };
  vm.runInNewContext(helperCode, helperSandbox);
  const { formatBurnMinutes, formatCooldownSeconds, formatMoneyPrecise } = helperSandbox.module.exports;

  assert.equal(formatBurnMinutes(1425), '约 1 天', '23h45m must round to 约 1 天, never 约 24 小时');
  assert.equal(formatBurnMinutes(1439), '约 1 天', '23h59m must round to 约 1 天');
  assert.equal(formatBurnMinutes(1410), '约 1 天', '23h30m must round to 约 1 天');
  assert.equal(formatBurnMinutes(1380), '约 23 小时');
  assert.equal(formatBurnMinutes(45), '约 45 分钟');
  assert.equal(formatCooldownSeconds(45), '45 秒');
  assert.equal(formatCooldownSeconds(300), '约 5 分钟');
  assert.equal(formatMoneyPrecise(1.25, 'CNY'), '¥1.25');
  assert.equal(formatMoneyPrecise(0.42, 'USD'), '$0.420');
  assert.equal(formatMoneyPrecise(12.5, 'HKD'), 'HKD 12.50');
  assert.equal(formatMoneyPrecise(100, 'JPY'), 'JPY 100.00');
  assert.equal(formatMoneyPrecise(9.5, 'EUR'), 'EUR 9.50');

  // 2. Charts ResizeObserver defers rendering when hidden container has 0x0 size and renders once visible
  const observers = [];
  let inits = 0, optionsSet = 0;
  const chartSandbox = {
    module: { exports: {} },
    ResizeObserver: class {
      constructor(cb) { this.cb = cb; this.el = null; this.disconnected = false; observers.push(this); }
      observe(el) { this.el = el; }
      disconnect() { this.disconnected = true; }
    },
    echarts: {
      init() {
        inits++;
        return { isDisposed: () => false, setOption() { optionsSet++; }, resize() {}, dispose() {} };
      }
    },
    getComputedStyle: () => ({ getPropertyValue: () => '' }),
    matchMedia: () => ({ matches: false }),
    document: { documentElement: { getAttribute: () => 'classic' }, querySelector: () => null }
  };
  chartSandbox.globalThis = chartSandbox;
  vm.runInNewContext(chartsSrc, chartSandbox);
  const el = { clientWidth: 0, clientHeight: 0 };
  chartSandbox.module.exports.renderTrafficTrend(el, [{ time: '00:00', value: 1 }], '24h', false, 'classic');
  assert.equal(inits, 0, 'should not init echarts on 0x0 hidden element');
  assert.equal(observers.length, 1, 'should attach ResizeObserver for hidden chart container');
  el.clientWidth = 420;
  el.clientHeight = 180;
  observers[0].cb();
  assert.equal(inits, 1, 'should init echarts automatically once container becomes visible');
  assert.equal(optionsSet, 1, 'should render chart options once container becomes visible');

  // 3. Privacy guards in template.html
  assert.ok(!tpl.includes("{'--ip-ch':i.publicIp.length}"), 'fleet tables must never leak real IP length via --ip-ch');
  assert.equal((tpl.match(/\{'--ip-ch': privacy \? 12 : i\.publicIp\.length\}/g) || []).length, 2, 'both fleet tables must mask --ip-ch to 12 in privacy mode');
  assert.ok(tpl.includes('v-if="releaseModal.open && !privacy"'), 'releaseModal must be gated by !privacy');
  assert.ok(tpl.includes('label="数据卷名称已打码"') && tpl.includes('label="镜像名称已打码"') && tpl.includes('label="部署环境特征已打码"') && tpl.includes('label="升级命令已打码"'), 'about tab must mask volumeName, image, evidence, and upgrade command in privacy mode');
  assert.ok(!tpl.includes('data-share-safe @click="saveCSV"'), 'Accounts CSV export button must not carry data-share-safe');
  assert.ok(tpl.includes('label="代金券余额与有效期已打码"') && tpl.includes('label="资源包类型与有效期已打码"'), 'accountAssets must mask coupons and packages in privacy mode');

  // 4. Double "约 约" removal, durations, parity, modals & A11y
  assert.ok(!tpl.includes('按当前速率约 {{formatHumanDurationMinutes'), 'must not double-prefix 约 on ETA');
  assert.ok(!tpl.includes('满速仅够撑约 {{formatBurnMinutes'), 'must not double-prefix 约 on burstBurnMin');
  assert.ok(!tpl.includes('池内余量约够满速跑 <b>{{ formatBurnMinutes'), 'drawer must not double-prefix 约');
  assert.ok(!tpl.includes('满速约可运行 <b style="color:var(--ink)">{{ formatBurnMinutes'), 'bwModal must not double-prefix 约');
  assert.ok(tpl.includes('冷却 {{ formatCooldownSeconds(tpl.cooldownSeconds) }}'), 'spot template must use formatCooldownSeconds');
  assert.ok(tpl.includes('<td>{{ formatRuntimeHours(m.runtime) }}</td>'), 'monthly ledger must use formatRuntimeHours');
  assert.ok(tpl.includes("v-if=\"resolvedRotationCurrency === 'USD'\""), 'rotationModal USD/0.50 notices must be guarded by resolvedRotationCurrency');
  assert.ok(tpl.includes("cp.currency || (ag.siteType === 'international' ? 'USD' : 'CNY')"), 'coupon currency fallback must respect account siteType');
  assert.ok(tpl.includes("wizardModal.form.mode==='budget' && wizardModal.form.memberIds.length"), 'wizard Step 1 budget sim must require selected members');
  assert.ok(tpl.includes('查看各账号账单明细'), 'wizard Step 3 billing label should be site-neutral');
  assert.ok(tpl.includes('@click="selectSpotRadarZone(pt)"'), 'createModal Spot radar button must call selectSpotRadarZone');
  assert.ok(tpl.includes('eipModalInst?.eipAllocationId === eipModal.task.newAllocationId'), 'eipModal Step 4 must bind live eipModalInst');
  assert.ok(tpl.includes(':disabled="!!sgModal.form.ddnsDomain"'), 'sgModal must disable useClientIp & ttlMinutes when ddnsDomain is set');
  assert.ok(tpl.includes('!(settingsDirty || optionsDirty)'), 'Settings save button must enable for both settingsDirty and optionsDirty');
  assert.ok(tpl.includes('role="group" aria-label="切换部署方式查看对应升级命令"'), 'about deploy switcher must use role=group with aria-pressed');
  assert.ok(appJs.includes('(vm?.notifyToast || vm?.$root?.notifyToast)?.(msg, \'error\')'), 'errorHandler must fall back to vm.$root.notifyToast');

  // 5. CSS fixes
  assert.doesNotMatch(appCss, /@media\(max-width:790px\)\{\s*\.tool-slot-hidden\{display:none\}/, 'mobile .tool-slot-hidden must keep slot width instead of display:none');
  assert.ok(appCss.includes('.tool-slot-hidden{visibility:hidden;pointer-events:none}'), 'mobile .tool-slot-hidden must use visibility:hidden;pointer-events:none');
  assert.ok(themesCss.includes('align-items: stretch; overflow: visible;'), 'themes.css must set overflow: visible on .snapshot at >=1051px');
  assert.ok(themesCss.includes('[data-style="classic"] .app-root .overview .monthly .filter-wrap { width:55%; }'), 'classic mobile <=600px must keep .monthly .filter-wrap at 55%');
  assert.ok(themesCss.includes('-webkit-mask-image:linear-gradient(90deg,transparent 31%,#000 58%),linear-gradient(#000 0 70%,transparent);'), 'themes.css must include -webkit-mask-image');
  assert.ok(themesCss.includes('-webkit-mask-composite:source-in;'), 'themes.css must include -webkit-mask-composite:source-in');
  assert.ok(!themesCss.includes('mask-image:linear-gradient(transparent,#000 0 74%,transparent)'), 'dead redundant mask-image line must be removed from themes.css');
});
