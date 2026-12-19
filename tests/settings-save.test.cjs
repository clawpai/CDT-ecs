'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const API = require('../static/js/api.js');

function fixture(scope) {
  const state = {
    Accounts: [{ groupKey: 'g' }],
    traffic_threshold: 87,
    admin_password: '',
    Notification: { password: '********', telegram: { token: '', chat_id: '' } },
    Ddns: { cloudflare: { token: '********' } }
  };
  const config = { value: state };
  const configBaseline = { value: 'previous-dirty-baseline' };
  const calls = [];
  const notices = [];
  const persist = (message, persistScope) => API.persistConfig({
    config,
    configBaseline,
    validateAccounts: () => { calls.push('validate'); return true; },
    fetchImpl: async (url, options) => {
      calls.push(JSON.parse(options.body));
      return {
        ok: true,
        json: async () => ({
          success: true,
          warnings: scope === 'warning' ? ['账号配置已保存，但实例同步失败'] : []
        })
      };
    },
    fetchConfig: async () => {
      calls.push('fetchConfig');
      config.value = { ...state, traffic_threshold: 95, Accounts: [{ groupKey: 'canonical' }] };
      configBaseline.value = 'server-clean';
    },
    fetchStatusData: async () => calls.push('status'),
    fetchAllInstances: async () => calls.push('instances'),
    openAlert: (...v) => notices.push(v),
    message,
    scope: persistScope
  });
  return { persist, config, baseline: configBaseline, calls, notices };
}

test('system settings payload excludes Accounts and never reloads instances', async () => {
  const f = fixture();
  await f.persist();
  const body = f.calls.find((v) => typeof v === 'object');
  assert.equal(body.save_scope, 'settings');
  assert.ok(!('Accounts' in body));
  assert.ok(!f.calls.includes('status'));
  assert.ok(!f.calls.includes('fetchConfig'));
  assert.equal(f.notices[0][0], '系统设置已保存');
  assert.equal(f.config.value.Notification.telegram.token, '');
});

test('account save submits only Accounts and preserves unrelated dirty settings', async () => {
  const f = fixture('warning');
  await f.persist('账号已保存', 'accounts');
  const body = f.calls.find((v) => typeof v === 'object');
  assert.deepEqual(Object.keys(body).sort(), ['Accounts', 'save_scope']);
  assert.equal(f.config.value.traffic_threshold, 87);
  assert.equal(f.baseline.value, 'previous-dirty-baseline');
  assert.equal(f.notices[0][1], 'info');
  assert.match(f.notices[0][0], /同步失败/);
});

test('newly saved secret is masked without restoring an explicitly cleared value', async () => {
  const f = fixture();
  f.config.value.Notification.telegram.token = 'new-dummy-token';
  await f.persist();
  assert.equal(f.config.value.Notification.telegram.token, '********');
  assert.ok(!f.baseline.value.includes('new-dummy-token'));
});

test('settings save syncs server-clamped fields when syncSettings is provided without reloading instances', async () => {
  const config = {
    value: {
      Accounts: [{ groupKey: 'g1' }],
      probe_offline_seconds: 10,
      bill_spike_pct: 50,
      Notification: { telegram: { token: 'secret-tok', confirm_ttl: 5 } }
    }
  };
  const configBaseline = { value: 'dirty' };
  const calls = [];
  await API.persistConfig({
    config,
    configBaseline,
    fetchImpl: async () => {
      calls.push('save_config');
      return { ok: true, json: async () => ({ success: true }) };
    },
    syncSettings: async () => {
      calls.push('syncSettings');
      config.value = {
        Accounts: [{ groupKey: 'g1' }],
        probe_offline_seconds: 300,
        bill_spike_pct: 120,
        Notification: { telegram: { token: '********', confirm_ttl: 30 } }
      };
      configBaseline.value = API.buildSettingsSnapshot(config.value);
    },
    fetchStatusData: async () => calls.push('status'),
    fetchAllInstances: async () => calls.push('instances'),
    openAlert: () => {},
    scope: 'settings'
  });
  assert.deepEqual(calls, ['save_config', 'syncSettings']);
  assert.equal(config.value.probe_offline_seconds, 300);
  assert.equal(config.value.bill_spike_pct, 120);
  assert.equal(config.value.Notification.telegram.confirm_ttl, 30);
  assert.equal(API.buildSettingsSnapshot(config.value), configBaseline.value);
});
