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

test('account save with accountsOverride does not mutate live config.Accounts before server confirmation', async () => {
  const liveAcc = { groupKey: 'g1', AccessKeyId: 'AK1', regionId: 'cn-hongkong', billing: { enabled: true, balance: 99.5 } };
  const config = { value: { Accounts: [liveAcc], traffic_threshold: 95 } };
  const configBaseline = { value: API.buildSettingsSnapshot(config.value) };
  let liveDuringSave = null;
  let postedBody = null;
  await API.persistConfig({
    config,
    configBaseline,
    accountsOverride: [{ groupKey: 'g1', AccessKeyId: 'AK1', regionId: 'cn-hongkong', remark: 'renamed' }],
    validateAccounts: (list) => list.length === 1 && list[0].remark === 'renamed',
    fetchImpl: async (_url, options) => {
      liveDuringSave = config.value.Accounts[0].billing?.balance;
      postedBody = JSON.parse(options.body);
      return { ok: true, json: async () => ({ success: true }) };
    },
    fetchConfig: async () => {
      config.value = { Accounts: [{ ...liveAcc, remark: 'renamed' }], traffic_threshold: 95 };
    },
    fetchStatusData: async () => {},
    fetchAllInstances: async () => {},
    openAlert: () => {},
    scope: 'accounts'
  });
  assert.equal(liveDuringSave, 99.5, 'live config.Accounts must keep billing fields intact during save');
  assert.equal(postedBody.Accounts[0].remark, 'renamed');
  assert.equal(config.value.Accounts[0].remark, 'renamed');
  assert.equal(config.value.Accounts[0].billing.balance, 99.5);
});
