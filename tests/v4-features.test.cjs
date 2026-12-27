'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const root = path.join(__dirname, '..');
const tpl = fs.readFileSync(path.join(root, 'template.html'), 'utf8');
const appJs = fs.readFileSync(path.join(root, 'static/js/app.js'), 'utf8');
const v4Js = fs.readFileSync(path.join(root, 'static/js/v4-features.js'), 'utf8');
const appCss = fs.readFileSync(path.join(root, 'static/css/app.css'), 'utf8');
const themesCss = fs.readFileSync(path.join(root, 'static/css/themes.css'), 'utf8');
const V4 = require('../static/js/v4-features.js');

function loadVueRuntime() {
  const vueSrc = fs.readFileSync(path.join(root, 'static/vue.global.prod.js'), 'utf8');
  const mockEl = () => ({ style: {}, setAttribute() {}, getAttribute() { return ''; }, click() {}, innerHTML: '', textContent: '', children: [{}] });
  const ctx = {
    console, window: {}, self: {}, setTimeout, clearTimeout,
    document: { createElement: mockEl, createElementNS: mockEl, createTextNode: mockEl, createComment: mockEl, querySelector: () => null },
    navigator: { userAgent: '' }, SVGElement: function () {}, Element: function () {}
  };
  ctx.globalThis = ctx;
  vm.runInNewContext(vueSrc, ctx);
  return ctx.Vue || ctx.window.Vue;
}

test('v4 pure helpers: RAM modules, DNS types, orphan risk gating, SWAS metrics, v4 policy & batch import validation', () => {
  // The server supplies the catalog and presets for each generated document.
  assert.ok(!v4Js.includes('const RAM_POLICY_MODULES = ['));
  assert.ok(!appJs.includes('bssopenapi:'));
  assert.match(appJs, /postJSON\('generate_ram_policy', \{ modules: \['budget'\]/);

  // 2. DNS record types include A, AAAA, BOTH; SWAS firewall protocols exclude unsupported ALL
  assert.deepEqual(V4.DNS_RECORD_TYPES.map((d) => d.value), ['A', 'AAAA', 'BOTH']);
  assert.deepEqual(V4.SWAS_FIREWALL_PROTOCOLS, ['TCP', 'UDP', 'TCP+UDP', 'ICMP']);

  // 3. Orphan audit kinds & read-only cleanup gating
  assert.deepEqual(V4.orphanKindMeta('non_cdt_traffic'), { label: '未开 CDT 高危', cls: 'tag-cutoff' });
  assert.deepEqual(V4.orphanKindMeta('pay_by_bandwidth'), { label: '固定带宽计费', cls: 'tag-warn' });
  assert.equal(V4.canCleanupOrphanItem({ kind: 'idle_eip', canCleanup: true }), true);
  assert.equal(V4.canCleanupOrphanItem({ kind: 'non_cdt_traffic', canCleanup: false }), false);
  assert.equal(V4.canCleanupOrphanItem({ kind: 'pay_by_bandwidth', canCleanup: true, canDelete: false }), false);
  assert.equal(V4.canCleanupOrphanItem({ kind: 'non_cdt_traffic', canDelete: false }), false);
  assert.equal(V4.canCleanupOrphanItem(null), false);

  // 4. SWAS usage percentage & spec formatter
  assert.equal(V4.swasUsagePercent({ trafficUsedGb: 250, trafficTotalGb: 1000 }), 25);
  assert.equal(V4.swasUsagePercent({ trafficUsedGb: 10, trafficTotalGb: 0 }), 0);
  assert.equal(V4.formatSwasSpec({ cpu: 2, memoryGb: 1, diskGb: 40, bandwidthMbps: 30 }), '2核 / 1 GB / 40 GB / 30 Mbps');
  assert.equal(V4.formatSwasSpec({ cpu: 2, memoryGb: 0.5, diskGb: 20, bandwidthMbps: 200 }), '2核 / 0.5 GB / 20 GB / 200 Mbps');

  // 5. Reset day & bandwidth schedule validator matching internal/server/v4_apis.go
  assert.equal(V4.normalizeResetDay(0), 1);
  assert.equal(V4.normalizeResetDay(29), 1);
  assert.equal(V4.normalizeResetDay(15), 15);
  assert.equal(V4.validHHMM2359('23:59'), '23:59');
  assert.equal(V4.validHHMM2359('24:00'), null);
  assert.equal(V4.validHHMM2359('7:05'), '07:05');

  assert.equal(V4.validateV4PolicyForm({ trafficResetDay: 0, bwScheduleEnabled: false }).ok, false);
  assert.equal(V4.validateV4PolicyForm({ trafficResetDay: 29, bwScheduleEnabled: false }).ok, false);
  assert.equal(V4.validateV4PolicyForm({
    trafficResetDay: 15, bwScheduleEnabled: true,
    bwScheduleLowStart: '02:00', bwScheduleLowEnd: '02:00',
    bwScheduleLowMbps: 10, bwScheduleNormalMbps: 100
  }).ok, false);
  assert.equal(V4.validateV4PolicyForm({
    trafficResetDay: 15, bwScheduleEnabled: true,
    bwScheduleLowStart: '23:00', bwScheduleLowEnd: '07:00',
    bwScheduleLowMbps: 0, bwScheduleNormalMbps: 100
  }).ok, false);
  const validPol = V4.validateV4PolicyForm({
    trafficResetDay: 22, bwScheduleEnabled: true,
    bwScheduleLowStart: '23:30', bwScheduleLowEnd: '07:00',
    bwScheduleLowMbps: 15, bwScheduleNormalMbps: 200
  });
  assert.equal(validPol.ok, true);
  assert.deepEqual(validPol.payload, {
    trafficResetDay: 22,
    bwScheduleEnabled: true,
    bwScheduleLowStart: '23:30',
    bwScheduleLowEnd: '07:00',
    bwScheduleLowMbps: 15,
    bwScheduleNormalMbps: 200
  });

  // 6. Batch import parser (CSV & JSON) — clean 8-column CSV without ignored threshold column
  assert.equal(V4.parseBatchImportInput('csv', '   ', false).ok, false);
  const csvLines = V4.BATCH_IMPORT_CSV_TEMPLATE.split('\n');
  assert.equal(csvLines[0], 'remark,siteType,regionId,accessKeyId,accessKeySecret,maxTraffic,balanceAlert,monthlyBudgetLimit');
  for (const line of csvLines) {
    assert.equal(line.split(',').length, 8, `CSV template row must have 8 columns: ${line}`);
  }
  const csvRes = V4.parseBatchImportInput('csv', V4.BATCH_IMPORT_CSV_TEMPLATE, true);
  assert.equal(csvRes.ok, true);
  assert.equal(csvRes.payload.overwrite, true);
  assert.ok(csvRes.payload.csv.includes('accessKeyId'));

  assert.equal(V4.parseBatchImportInput('json', '{bad', false).ok, false);
  assert.equal(V4.parseBatchImportInput('json', '{"a":1}', false).ok, false);
  assert.equal(V4.parseBatchImportInput('json', '[]', false).ok, false);
  const jsonRes = V4.parseBatchImportInput('json', V4.BATCH_IMPORT_JSON_TEMPLATE, false);
  assert.equal(jsonRes.ok, true);
  assert.equal(Array.isArray(jsonRes.payload.items), true);
  assert.equal(jsonRes.payload.items.length, 2);

  // 7. Prometheus scrape config builder
  const promHttps = V4.buildPrometheusScrapeConfig('https://panel.example.com:8443', 'ecsk_live123');
  assert.ok(promHttps.includes("metrics_path: '/metrics'"));
  assert.ok(promHttps.includes("scheme: 'https'"));
  assert.ok(promHttps.includes("credentials: 'ecsk_live123'"));
  assert.ok(promHttps.includes("targets: ['panel.example.com:8443']"));

  const promHttp = V4.buildPrometheusScrapeConfig('http://127.0.0.1:8080', '');
  assert.ok(promHttp.includes("scheme: 'http'"));
  assert.ok(promHttp.includes("credentials: 'ecsk_你的API密钥'"));
  assert.ok(promHttp.includes("targets: ['127.0.0.1:8080']"));
});

test('v4 setup() orchestration: CDT, SWAS, SSH one-time key wipe, RAM audit, Stock watch, batch import & diagnostics', async () => {
  const Vue = loadVueRuntime();
  const { ref, reactive, nextTick } = Vue;

  const calls = [];
  const toasts = [];
  let confirmAnswer = { ok: true, extra: false };
  let slowCdtResolve;
  let cdtCallCount = 0;

  const API = {
    async getJSON(action, params = {}) {
      calls.push({ method: 'GET', action, params });
      if (action === 'get_cdt_diagnostics') {
        cdtCallCount++;
        if (cdtCallCount === 1) {
          return new Promise((r) => { slowCdtResolve = r; });
        }
        return {
          success: true,
          items: [{ ownerKey: 'own1', groupKey: 'LTAIsecret0|cn-hongkong', remark: 'HK号', siteType: 'international', enabled: false, crossBorderEnabled: false, crossBorderKnown: true, regions: [{ regionId: 'cn-hongkong', trafficGb: 12.34, overseas: true }], checkedAt: 1700000000 }]
        };
      }
      if (action === 'list_swas_instances') {
        return { success: true, items: [{ id: 10, instanceId: 'swas-1', instanceName: 'hk-light', regionId: 'cn-hongkong', status: 'Running', publicIp: '198.51.100.10', cpu: 2, memoryGb: 1, diskGb: 40, bandwidthMbps: 30, trafficUsedGb: 120, trafficTotalGb: 1000, trafficRemainingGb: 880, trafficOverflowGb: 0, thresholdPercent: 90, autoStopEnabled: true }] };
      }
      if (action === 'list_swas_firewall') {
        return { success: true, rules: [{ ruleId: 'fw-1', ruleProtocol: 'TCP', port: '443', sourceCidrIp: '0.0.0.0/0', remark: 'HTTPS' }] };
      }
      if (action === 'list_key_pairs') {
        return { success: true, keyPairs: [{ name: 'prod-key', fingerprint: 'aa:bb:cc:dd' }] };
      }
      if (action === 'list_stock_watches') {
        return { success: true, items: [{ id: 5, groupKey: 'LTAIsecret0|cn-hongkong', regionId: 'cn-hongkong', instanceType: 'ecs.e-c1m1.large', spotStrategy: 'SpotAsPriceGo', maxHourlyPrice: 0.005, currency: 'USD', alertOnStock: true, enabled: true, cooldownMinutes: 60 }] };
      }
      return { success: true, items: [] };
    },
    async postJSON(action, payload = {}) {
      calls.push({ method: 'POST', action, payload });
      if (action === 'generate_ram_policy') {
        return { success: true, policyJson: '{"Version":"1","Statement":[]}', modules: payload.modules,
          catalog: [{id:'readonly'},{id:'ram_audit'}], presets:{ readonly:['readonly'], B:['readonly','control','billing'] } };
      }
      if (action === 'sync_swas_instances') {
        return { success: true, items: [{ id: 10, instanceId: 'swas-1', instanceName: 'hk-light', regionId: 'cn-hongkong', status: 'Running', trafficUsedGb: 120, trafficTotalGb: 1000, thresholdPercent: 95, autoStopEnabled: false }], warnings: [] };
      }
      if (action === 'save_swas_guard') {
        return { success: true, data: { id: payload.id, thresholdPercent: payload.thresholdPercent, autoStopEnabled: payload.autoStopEnabled } };
      }
      if (action === 'create_key_pair') {
        return { success: true, keyPair: { name: payload.name, fingerprint: '11:22' }, privateKeyBody: '-----BEGIN RSA PRIVATE KEY-----\nSECRET_KEY_BODY\n-----END RSA PRIVATE KEY-----' };
      }
      if (action === 'audit_ram_access_keys') {
        return { success: false, permissionDenied: true, keys: [], message: '缺少 ram:ListAccessKeys 权限' };
      }
      if (action === 'batch_import_accounts') {
        return { success: true, added: 2, updated: 0, skipped: 1, errors: [{ row: 4, message: '地域 ID 格式无效' }] };
      }
      if (action === 'check_stock_watch_now') {
        return { success: true, inStock: true, availableZones: ['cn-hongkong-b'], hasSpotPrice: true, spotPrice: 0.0035, currency: 'USD', data: { id: 5, groupKey: 'LTAIsecret0|cn-hongkong', regionId: 'cn-hongkong', instanceType: 'ecs.e-c1m1.large', lastStatus: 'WithStock', lastPrice: 0.0035 } };
      }
      return { success: true, message: 'ok' };
    },
    async request(url, opts) {
      calls.push({ method: opts?.method || 'GET', url });
      return {
        ok: true,
        headers: { get: () => 'attachment; filename="ecs-controller-diagnostics.json"' },
        blob: async () => new Blob(['{"sanitized":true}'], { type: 'application/json' })
      };
    }
  };

  // Mock minimal DOM download globals for exportDiagnosticsBundle
  const prevDoc = globalThis.document;
  const prevURL = globalThis.URL;
  let downloadedName = '';
  let revokedDelayed = false;
  globalThis.document = { createElement: () => ({ click() {}, set download(v) { downloadedName = v; }, href: '' }) };
  globalThis.URL = { createObjectURL: () => 'blob:diag', revokeObjectURL: () => { revokedDelayed = true; } };

  try {
    const loggedIn = ref(true);
    const privacy = ref(false);
    const config = ref({
      Accounts: [
        { groupKey: 'LTAIsecret0|cn-hongkong', remark: 'HK国际号', siteType: 'international', regionId: 'cn-hongkong' },
        { groupKey: 'LTAIsecret1|cn-shenzhen', remark: '深圳国内号', siteType: 'china', regionId: 'cn-shenzhen' }
      ]
    });
    const instances = ref([{ id: 1, groupKey: 'LTAIsecret0|cn-hongkong', regionId: 'cn-hongkong', instanceId: 'i-abc123', instanceType: 'ecs.e-c1m1.large', internetMaxBandwidthOut: 100, trafficResetDay: 15, bwScheduleEnabled: true, bwScheduleLowStart: '01:00', bwScheduleLowEnd: '07:00', bwScheduleLowMbps: 5, bwScheduleNormalMbps: 100 }]);
    const opsModal = reactive({ open: true, inst: instances.value[0], instId: 1, tab: 'keypair', busy: false });
    const opsModalInst = Vue.computed(() => instances.value.find((x) => x.id === opsModal.instId) || opsModal.inst);

    const v4 = V4.setup({
      API,
      Vue,
      loggedIn,
      privacy,
      config,
      instances,
      opsModal,
      opsModalInst,
      notifyToast: (msg, type, shareSafe) => toasts.push({ msg, type, shareSafe }),
      askConfirm: async () => confirmAnswer,
      fetchConfig: async () => {},
      fetchStatusData: async () => {},
      fetchOverviewCharts: async () => {},
      regionName: (r) => r,
      siteDefaultCurrency: (st) => (st === 'china' || st === 'domestic') ? 'CNY' : 'USD',
      copyText: async () => {}
    });

    // 1. Sequence guard on CDT diagnostics: slow stale reply must NOT overwrite newer refresh reply
    const pSlow = v4.loadCDTDiagnostics(false);
    const pFresh = v4.loadCDTDiagnostics(true);
    await pFresh;
    assert.equal(v4.cdtDiag.items.length, 1);
    assert.equal(v4.cdtDiag.items[0].ownerKey, 'own1');
    slowCdtResolve({ success: true, items: [{ ownerKey: 'STALE_OWNER', remark: 'OLD' }] });
    await pSlow;
    assert.equal(v4.cdtDiag.items[0].ownerKey, 'own1', 'stale CDT response must be discarded');

    // 2. SWAS opaque index selection -> resolves groupKey on POST without exposing groupKey in option value
    privacy.value = true;
    assert.ok(!v4.swasAccountOptions.value[0].label.includes('HK国际号'), 'SWAS account label must mask remark in privacy mode');
    assert.ok(!v4.swasAccountOptions.value[0].label.includes('LTAIsecret'), 'SWAS account label must never include AccessKeyId');
    privacy.value = false;
    v4.swasState.selectedAccountIdx = '0';
    await v4.syncSWASInstancesNow();
    const syncCall = calls.find((c) => c.action === 'sync_swas_instances');
    assert.equal(syncCall.payload.groupKey, 'LTAIsecret0|cn-hongkong');

    // SWAS guard validation rejects out-of-range and saves valid threshold
    const sw = v4.swasState.items[0];
    v4.swasGuardDraft[sw.id].thresholdPercent = 5;
    await v4.saveSWASGuard(sw);
    assert.equal(calls.some((c) => c.action === 'save_swas_guard'), false, 'threshold < 10 must be rejected client-side');
    v4.swasGuardDraft[sw.id].thresholdPercent = 88;
    v4.swasGuardDraft[sw.id].autoStopEnabled = true;
    await v4.saveSWASGuard(sw);
    const guardCall = calls.find((c) => c.action === 'save_swas_guard');
    assert.deepEqual(guardCall.payload, { id: 10, thresholdPercent: 88, autoStopEnabled: true, expectedThreshold:95, expectedEnabled:false });

    v4.swasGuardDraft[10].thresholdPercent = 72;
    await Promise.all([v4.syncSWASInstancesNow(),v4.loadSWASInstances()]);
    assert.equal(v4.swasState.syncing, false);
    assert.equal(v4.swasState.loading, false);
    assert.equal(v4.swasGuardDraft[10].thresholdPercent, 72);
    assert.equal(v4.swasGuardDraft[10].conflict, true);
    v4.resetSwasDraft(v4.swasState.items[0]);
    assert.equal(v4.swasGuardDraft[10].conflict, false);
    await Promise.all([v4.loadSWASInstances(),v4.syncSWASInstancesNow()]);
    assert.equal(v4.swasState.syncing, false);
    assert.equal(v4.swasState.loading, false);
    // SWAS firewall ICMP sends -1/-1 port
    await v4.openSWASFirewallModal(sw);
    v4.swasFwModal.form.protocol = 'ICMP';
    v4.swasFwModal.form.port = '';
    await v4.addSWASFirewallRule();
    const fwCall = calls.find((c) => c.action === 'add_swas_firewall');
    assert.equal(fwCall.payload.port, '-1/-1');

    // 3. SSH KeyPair one-time privateKeyBody auto-clears on tab switch, privacy toggle, and modal close
    v4.opsV4.createKpName = 'test-kp';
    await v4.createKeyPairNow();
    assert.ok(v4.opsV4.createdPrivateKey.includes('SECRET_KEY_BODY'));
    opsModal.tab = 'spec';
    await nextTick();
    assert.equal(v4.opsV4.createdPrivateKey, '', 'privateKeyBody must clear immediately when leaving keypair tab');

    opsModal.tab = 'keypair';
    v4.opsV4.createKpName = 'test-kp-2';
    await v4.createKeyPairNow();
    assert.ok(v4.opsV4.createdPrivateKey.includes('SECRET_KEY_BODY'));
    privacy.value = true;
    await nextTick();
    assert.equal(v4.opsV4.createdPrivateKey, '', 'privateKeyBody must clear immediately when privacy mode turns ON');
    privacy.value = false;

    v4.opsV4.createKpName = 'test-kp-3';
    await v4.createKeyPairNow();
    assert.ok(v4.opsV4.createdPrivateKey.includes('SECRET_KEY_BODY'));
    // 3b. deleteCustomImageNow reads resolveConfirm's { ok, extra } shape so force=true is actually sent
    confirmAnswer = { ok: true, extra: true };
    await v4.deleteCustomImageNow({ imageId: 'm-img-force', imageName: 'snap-force' });
    const delForceCall = calls.find((c) => c.action === 'delete_custom_image' && c.payload.imageId === 'm-img-force');
    assert.equal(delForceCall.payload.force, true, 'checking force checkbox ({ ok: true, extra: true }) must send force: true');

    confirmAnswer = { ok: true, extra: false };
    await v4.deleteCustomImageNow({ imageId: 'm-img-normal', imageName: 'snap-normal' });
    const delNormalCall = calls.find((c) => c.action === 'delete_custom_image' && c.payload.imageId === 'm-img-normal');
    assert.equal(delNormalCall.payload.force, false, 'leaving force checkbox unchecked ({ ok: true, extra: false }) must send force: false');

    opsModal.open = false;
    await nextTick();
    assert.equal(v4.opsV4.createdPrivateKey, '', 'privateKeyBody must clear immediately when opsModal closes');

    // 4. RAM AK Audit permissionDenied -> jumpToRAMPolicyForAudit opens RAM policy generator with ram_audit
    await v4.openRAMAuditModal(config.value.Accounts[0]);
    assert.equal(v4.ramAuditModal.permissionDenied, true);
    await v4.jumpToRAMPolicyForAudit();
    assert.equal(v4.ramAuditModal.open, false);
    assert.equal(v4.ramPolicyModal.open, true);
    assert.ok(v4.ramPolicyModal.modules.includes('ram_audit'));
    assert.ok(v4.ramPolicyModal.policyJson.includes('"Version":"1"'));
    assert.equal(v4.RAM_POLICY_MODULES.value.length, 2);
    await v4.selectRAMPolicyPreset('B');
    assert.equal(v4.ramPolicyModal.modules.join(','), 'readonly,control,billing');
    const pending = v4.toggleRAMPolicyModule('control');
    assert.equal(v4.ramPolicyModal.policyJson, '');
    v4.ramPolicyModal.regions = 'cn-hangzhou';
    await pending;
    assert.equal(v4.ramPolicyModal.policyJson, '', 'stale result left after changing region');
    await v4.generateRAMPolicyNow();
    assert.ok(v4.ramPolicyModal.policyJson);
    v4.ramPolicyModal.accountUid = 'bad';
    assert.equal(v4.ramPolicyModal.policyJson, '');
    assert.equal(v4.ramPolicyModal.loading, false);

    // 5. Stock Watch Radar currency derivation + live check
    v4.openStockWatchModal();
    v4.stockWatchModal.form.groupKey = 'LTAIsecret1|cn-shenzhen';
    assert.equal(v4.stockWatchCurrency.value, 'CNY');
    v4.stockWatchModal.form.groupKey = 'LTAIsecret0|cn-hongkong';
    assert.equal(v4.stockWatchCurrency.value, 'USD');
    await v4.loadStockWatches();
    await v4.checkStockWatchNow(v4.stockWatches.items[0]);
    assert.equal(v4.stockWatches.items[0].lastStatus, 'WithStock');
    assert.equal(v4.stockWatches.liveResults[5].inStock, true);

    // 6. Batch Import accounts CSV submission + result counts
    v4.openBatchImportModal();
    v4.fillBatchImportTemplate();
    await v4.submitBatchImport();
    assert.deepEqual(v4.batchImportModal.result, { added: 2, updated: 0, skipped: 1, errors: [{ row: 4, message: '地域 ID 格式无效' }] });

    // 7. Sanitized Diagnostics export works in privacy mode with share-safe toast & deferred revokeObjectURL
    privacy.value = true;
    await v4.exportDiagnosticsBundle();
    assert.equal(downloadedName, 'ecs-controller-diagnostics.json');
    assert.equal(revokedDelayed, false, 'revokeObjectURL must be deferred, not synchronous');
    assert.equal(toasts.at(-1).shareSafe, true, 'diagnostics export toast must be share-safe in privacy mode');

    // 8. Logout resets all v4 state cleanly
    v4.resetV4OnLogout();
    assert.equal(v4.cdtDiag.items.length, 0);
    assert.equal(v4.swasState.items.length, 0);
    assert.equal(v4.stockWatches.items.length, 0);
    assert.equal(v4.batchImportModal.text, '');
    assert.equal(v4.ramPolicyModal.policyJson, '');
    assert.equal(v4.ramAuditModal.keys.length, 0);
  } finally {
    globalThis.document = prevDoc;
    globalThis.URL = prevURL;
  }
});

test('template.html, app.js, v4-features.js & CSS: Vue compilation, backend action parity, privacy masking & 12-theme polish', () => {
  // 1. Vue 3 template compilation succeeds with zero errors
  const Vue = loadVueRuntime();
  const start = tpl.indexOf('<div id="app"');
  const end = tpl.lastIndexOf('<script src=');
  const compileErrors = [];
  const compiled = Vue.compile(tpl.slice(start, end), { decodeEntities: (s) => s, onError: (e) => compileErrors.push(e) });
  assert.equal(compileErrors.length, 0, `Vue.compile errors: ${compileErrors.map((e) => e.message).join('; ')}`);
  assert.equal(typeof compiled, 'function');

  // 2. Script loading order: v4-features.js loaded before app.js
  assert.ok(tpl.includes('static/js/v4-features.js?v=__ASSET_VERSION__'));
  assert.ok(tpl.indexOf('static/js/v4-features.js') < tpl.indexOf('static/js/app.js'));

  // 3. Exact backend action parity across all 30 v4 actions
  const combinedJs = appJs + '\n' + v4Js;
  const requiredActions = [
    'get_cdt_diagnostics', 'open_cdt_service',
    'list_swas_instances', 'sync_swas_instances', 'control_swas_instance', 'save_swas_guard',
    'list_swas_firewall', 'add_swas_firewall', 'delete_swas_firewall',
    'modify_instance_spec', 'list_instance_disks', 'resize_instance_disk',
    'list_key_pairs', 'create_key_pair', 'import_key_pair', 'attach_key_pair', 'detach_key_pair',
    'list_self_images', 'create_custom_image', 'copy_custom_image', 'delete_custom_image',
    'save_account_v4_policy',
    'list_stock_watches', 'save_stock_watch', 'delete_stock_watch', 'check_stock_watch_now',
    'generate_ram_policy', 'audit_ram_access_keys', 'batch_import_accounts', 'export_diagnostics'
  ];
  for (const act of requiredActions) {
    assert.ok(combinedJs.includes(act), `frontend must wire exact Go backend action: ${act}`);
  }

  // 4. All 10 UI capability groups & privacy guards present in template.html
  // (1) Dual-Stack IPv6, PayByBandwidth stacked label in fleet table & badge in cards/drawer, A/AAAA/BOTH DDNS
  assert.ok(tpl.includes('i.publicIpv6') && tpl.includes('label="公网 IPv6 已打码"'));
  assert.ok(tpl.includes("i.internetChargeType==='PayByBandwidth'") && tpl.includes('固定带宽'));
  assert.ok(!tpl.includes('v4-mini-pill'), 'fleet table .band-cell must use stacked <small> instead of overflowing inline pill');
  assert.ok(tpl.includes('v-model="dnsForm.recordType"') && tpl.includes("rec.recordType || 'A'"));
  assert.ok(tpl.includes('rec.lastIpv6') && tpl.includes('label="解析 IPv6 已打码"'));
  // (2) CDT Diagnostics card
  assert.ok(tpl.includes('刷新 CDT 诊断') && tpl.includes('已开通 CDT') && tpl.includes('未开通 CDT · 请核对计费') && tpl.includes('!item.known') && tpl.includes('item.pending') && tpl.includes('一键开通 CDT'));
  // (3) SWAS sub-view inside Instances tab (topbar untouched) & no unsupported ALL protocol
  assert.ok(tpl.includes('ECS 云服务器') && tpl.includes('轻量应用服务器 (SWAS'));
  assert.ok(tpl.includes('class="swas-toolbar"') && !tpl.includes("swasFwModal.form.protocol==='ALL'"));
  assert.ok(tpl.includes('syncSWASInstancesNow') && tpl.includes('saveSWASGuard(sw)') && tpl.includes('openSWASFirewallModal(sw)'));
  assert.ok(tpl.includes('label="轻量实例名称已打码"') && tpl.includes('label="轻量公网 IP 已打码"'));
  // (4) opsModal 4 new tabs
  for (const tabLabel of ['升降配与扩容', 'SSH 密钥对', '自定义镜像', '周期与带宽计划']) {
    assert.ok(tpl.includes(tabLabel), `opsModal must include tab: ${tabLabel}`);
  }
  assert.ok(tpl.includes('downloadCreatedPrivateKey') && tpl.includes('label="密钥指纹已打码"'));
  // (5) Stock Watch Radar sub-view in Automation tab
  assert.ok(tpl.includes("rotationSubView==='radar'") && tpl.includes('库存/低价雷达') && tpl.includes('checkStockWatchNow(sw)'));
  // (6) RAM Policy Generator & AK Audit
  assert.ok(tpl.includes('RAM 权限生成器') && tpl.includes('AK 体检') && tpl.includes('≥180 天建议轮换'));
  // (7) Daily Cost Spike Auto-Protection
  assert.ok(tpl.includes('v-model="preferences.cost_guard_action"') && tpl.includes('throttle_5m') && tpl.includes('stop_charging'));
  assert.ok(tpl.includes('v-model="preferences.cost_guard_daily_usd"') && tpl.includes('formatCnyApprox(preferences.cost_guard_daily_usd, \'USD\')'));
  assert.ok(tpl.includes('v-model="preferences.cost_guard_daily_cny"'));
  // (8) Batch Import (8-column CSV without ignored threshold), Sanitized Diagnostics Bundle & Prometheus /metrics
  assert.ok(tpl.includes('openBatchImportModal') && tpl.includes('fillBatchImportTemplate'));
  assert.ok(tpl.includes('remark,siteType,regionId,accessKeyId,accessKeySecret,maxTraffic,balanceAlert,monthlyBudgetLimit'));
  assert.ok(!tpl.includes('maxTraffic,threshold,balanceAlert'));
  assert.ok(tpl.includes('data-share-safe :disabled="diagnosticsExporting" @click="exportDiagnosticsBundle"') && tpl.includes('导出脱敏诊断包'));
  assert.ok(tpl.includes('Prometheus 指标采集 (GET /metrics)') && tpl.includes('label="Prometheus 抓取配置与域名已打码"'));
  // (9) Non-CDT & PayByBandwidth Orphan Audit rendering & read-only gating
  assert.ok(tpl.includes('orphanKindMeta(it.kind).label') && tpl.includes('canCleanupOrphanItem(it)'));

  // 5. CSS styling present across app.css & themes.css (12 themes + mobile)
  for (const sel of ['.v4-subview-bar', '.addr-cell .ip.ip-v6', '.cdt-region-chip', '.swas-toolbar', '.swas-toolbar .select', '.swas-guard-row', '.ops-tab-bar', '.v4-cost-guard-box', '.v4-ram-module-grid']) {
    assert.ok(appCss.includes(sel), `app.css must define ${sel}`);
  }
  for (const sel of ['.addr-cell .ip.ip-v6', '.cdt-region-chip', ':root[data-style="shadcn"] .v4-ram-module-card', ':root[data-style="tech"] .v6-badge']) {
    assert.ok(themesCss.includes(sel), `themes.css must style ${sel} for 12-theme parity`);
  }
});
