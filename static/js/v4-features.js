(function (root, factory) {
  const mod = factory(root);
  if (typeof module === 'object' && module.exports) module.exports = mod;
  else root.ECSV4Features = mod;
})(typeof globalThis !== 'undefined' ? globalThis : this, function (root) {
  'use strict';

  const SWAS_FIREWALL_PROTOCOLS = ['TCP', 'UDP', 'TCP+UDP', 'ICMP'];

  const DNS_RECORD_TYPES = [
    { value: 'A', label: 'A (IPv4)' },
    { value: 'AAAA', label: 'AAAA (IPv6)' },
    { value: 'BOTH', label: 'BOTH (双栈 A+AAAA)' }
  ];

  const BATCH_IMPORT_CSV_TEMPLATE = [
    'remark,siteType,regionId,accessKeyId,accessKeySecret,maxTraffic,balanceAlert,monthlyBudgetLimit',
    '香港主力国际号,international,cn-hongkong,LTAI5tExampleKey001,YourSecretKey001,200,2,0.5',
    '新加坡备用号,international,ap-southeast-1,LTAI5tExampleKey002,YourSecretKey002,200,5,1.0',
    '深圳国内号,china,cn-shenzhen,LTAI5tExampleKey003,YourSecretKey003,20,50,100'
  ].join('\n');

  const BATCH_IMPORT_JSON_TEMPLATE = JSON.stringify([
    {
      remark: '香港主力国际号',
      siteType: 'international',
      regionId: 'cn-hongkong',
      accessKeyId: 'LTAI5tExampleKey001',
      accessKeySecret: 'YourSecretKey001',
      maxTraffic: 200,
      balanceAlert: 2,
      monthlyBudgetLimit: 0.5,
      colorTag: 'sky',
      note: '主力出口节点'
    },
    {
      remark: '深圳国内号',
      siteType: 'china',
      regionId: 'cn-shenzhen',
      accessKeyId: 'LTAI5tExampleKey002',
      accessKeySecret: 'YourSecretKey002',
      maxTraffic: 20,
      balanceAlert: 50,
      monthlyBudgetLimit: 100,
      colorTag: 'emerald'
    }
  ], null, 2);

  const ORPHAN_KIND_META = {
    idle_eip: { label: '闲置 EIP', cls: 'tag-cutoff' },
    unattached_disk: { label: '未挂载云盘', cls: 'tag-warn' },
    old_snapshot: { label: '孤儿快照', cls: 'tag-warn' },
    keep_charging_stopped: { label: '普通停机扣费', cls: 'tag-cutoff' },
    non_cdt_traffic: { label: '未开 CDT 高危', cls: 'tag-cutoff' },
    pay_by_bandwidth: { label: '固定带宽计费', cls: 'tag-warn' }
  };

  function orphanKindMeta(kind) {
    return ORPHAN_KIND_META[kind] || { label: String(kind || '未知'), cls: 'tag-warn' };
  }

  function canCleanupOrphanItem(item) {
    if (!item || typeof item !== 'object') return false;
    if (item.canCleanup === false || item.canDelete === false) return false;
    return !!item.canCleanup;
  }

  function swasUsagePercent(sw) {
    if (!sw) return 0;
    const total = Number(sw.trafficTotalGb) || 0;
    const used = Number(sw.trafficUsedGb) || 0;
    if (total <= 0) return 0;
    return Math.max(0, Math.min(999, (used / total) * 100));
  }

  function formatSwasSpec(sw) {
    if (!sw) return '—';
    const cpu = Number(sw.cpu) || 0;
    const mem = Number(sw.memoryGb) || 0;
    const disk = Number(sw.diskGb) || 0;
    const bw = Number(sw.bandwidthMbps) || 0;
    const memStr = Number.isInteger(mem) ? String(mem) : mem.toFixed(1);
    return `${cpu}核 / ${memStr} GB / ${disk} GB / ${bw} Mbps`;
  }

  function normalizeResetDay(val) {
    const n = Math.trunc(Number(val));
    if (!Number.isFinite(n) || n < 1 || n > 28) return 1;
    return n;
  }

  function validHHMM2359(raw) {
    const v = String(raw || '').trim();
    const m = /^(\d{1,2}):(\d{2})$/.exec(v);
    if (!m) return null;
    const h = Number(m[1]);
    const min = Number(m[2]);
    if (h < 0 || h > 23 || min < 0 || min > 59) return null;
    return `${String(h).padStart(2, '0')}:${String(min).padStart(2, '0')}`;
  }

  function validateV4PolicyForm(form) {
    const day = Number(form?.trafficResetDay);
    if (!Number.isInteger(day) || day < 1 || day > 28) {
      return { ok: false, error: '流量重置日必须在 1 到 28 之间' };
    }
    const enabled = !!form?.bwScheduleEnabled;
    let lowStart = String(form?.bwScheduleLowStart || '').trim();
    let lowEnd = String(form?.bwScheduleLowEnd || '').trim();
    const lowMbps = Number(form?.bwScheduleLowMbps ?? 0);
    const normalMbps = Number(form?.bwScheduleNormalMbps ?? 0);

    if (!Number.isInteger(lowMbps) || !Number.isInteger(normalMbps)) return {ok:false, error:'带宽须为整数'};
    if (enabled) {
      const s = validHHMM2359(lowStart);
      const e = validHHMM2359(lowEnd);
      if (!s || !e) {
        return { ok: false, error: '分时带宽起止时间必须为 HH:MM（00:00–23:59）' };
      }
      if (s === e) {
        return { ok: false, error: '分时带宽低谷开始与结束时间不能相同' };
      }
      if (lowMbps < 1 || lowMbps > 500 || normalMbps < 1 || normalMbps > 500) {
        return { ok: false, error: '开启分时带宽时，低谷与常规带宽必须在 1 到 500 Mbps 之间' };
      }
      lowStart = s;
      lowEnd = e;
    } else {
      if (lowStart) {
        const s = validHHMM2359(lowStart);
        if (!s) return { ok: false, error: '低谷开始时间格式无效，应为 HH:MM' };
        lowStart = s;
      }
      if (lowEnd) {
        const e = validHHMM2359(lowEnd);
        if (!e) return { ok: false, error: '低谷结束时间格式无效，应为 HH:MM' };
        lowEnd = e;
      }
      if (lowMbps < 0 || lowMbps > 1000 || normalMbps < 0 || normalMbps > 1000) {
        return { ok: false, error: '带宽值必须在 0 到 1000 Mbps 之间' };
      }
    }
    return {
      ok: true,
      payload: {
        trafficResetDay: day,
        bwScheduleEnabled: enabled,
        bwScheduleLowStart: lowStart,
        bwScheduleLowEnd: lowEnd,
        bwScheduleLowMbps: lowMbps,
        bwScheduleNormalMbps: normalMbps
      }
    };
  }

  function parseBatchImportInput(mode, rawText, overwrite) {
    const text = String(rawText || '').trim();
    if (!text) {
      return { ok: false, error: mode === 'json' ? '请粘贴 JSON 数组内容' : '请粘贴 CSV 文本内容' };
    }
    if (mode === 'json') {
      let parsed;
      try {
        parsed = JSON.parse(text);
      } catch (e) {
        return { ok: false, error: 'JSON 解析失败，请检查语法格式' };
      }
      if (!Array.isArray(parsed) || !parsed.length) {
        return { ok: false, error: 'JSON 顶层必须为非空数组 ([{ ... }])' };
      }
      return { ok: true, payload: { items: parsed, overwrite: !!overwrite } };
    }
    return { ok: true, payload: { csv: text, overwrite: !!overwrite } };
  }

  function buildPrometheusScrapeConfig(origin, apiKey) {
    let scheme = 'https';
    let host = 'ecs.example.com';
    try {
      const u = new URL(origin || 'https://ecs.example.com');
      scheme = u.protocol === 'http:' ? 'http' : 'https';
      host = u.host || host;
    } catch (_) {}
    const token = apiKey || 'ecsk_你的API密钥';
    return [
      'scrape_configs:',
      "  - job_name: 'ecs-controller'",
      "    metrics_path: '/metrics'",
      `    scheme: '${scheme}'`,
      '    authorization:',
      "      type: 'Bearer'",
      `      credentials: '${token}'`,
      '    static_configs:',
      `      - targets: ['${host}']`
    ].join('\n');
  }

  function triggerBlobDownload(blob, filename) {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = filename;
    a.click();
    const timer = setTimeout(() => URL.revokeObjectURL(a.href), 15000);
    if (timer && typeof timer.unref === 'function') timer.unref();
  }

  function setup(deps) {
    const {
      API,
      Vue,
      loggedIn,
      privacy,
      config,
      instances,
      opsModal,
      opsModalInst,
      notifyToast,
      askConfirm,
      fetchConfig,
      fetchStatusData,
      fetchOverviewCharts,
      regionName,
      siteDefaultCurrency,
      copyText
    } = deps;
    const { ref, reactive, computed, watch } = Vue;

    // Monotonic sequence counters for every async v4 request
    let cdtDiagSeq = 0;
    let swasSeq = 0, swasSyncSeq = 0, swasSession = 0;
    let swasFwSeq = 0;
    let opsDisksSeq = 0;
    let opsKpSeq = 0;
    let opsImgSeq = 0;
    let stockWatchSeq = 0;
    let ramPolicySeq = 0;
    let ramAuditSeq = 0;

    // --- 2. CDT Service Status & Per-Region Traffic Breakdown ---
    const cdtDiag = reactive({
      loading: false,
      loaded: false,
      items: [],
      queriedAt: 0,
      error: '',
      openingKey: ''
    });

    const loadCDTDiagnostics = async (refresh = false) => {
      if (!loggedIn.value) return;
      const seq = ++cdtDiagSeq;
      cdtDiag.loading = true;
      cdtDiag.error = '';
      try {
        const params = refresh ? { refresh: '1' } : {};
        const res = await API.getJSON('get_cdt_diagnostics', params);
        if (seq !== cdtDiagSeq || !loggedIn.value) return;
        cdtDiag.items = Array.isArray(res.items) ? res.items : (Array.isArray(res.data) ? res.data : []);
        cdtDiag.queriedAt = res.queriedAt || Math.floor(Date.now() / 1000);
        cdtDiag.loaded = true;
        if (refresh) notifyToast('CDT 服务状态与地域流量已刷新', 'success', 2400);
      } catch (err) {
        if (seq === cdtDiagSeq && loggedIn.value) {
          cdtDiag.error = err.message || '读取 CDT 诊断失败';
          if (refresh) notifyToast(cdtDiag.error, 'error');
        }
      } finally {
        if (seq === cdtDiagSeq) cdtDiag.loading = false;
      }
    };

    const openCDTServiceForOwner = async (item) => {
      if (!item?.groupKey || cdtDiag.openingKey || item.pending || item.known !== true || item.enabled !== false) return;
      const label = privacy.value ? '所选账号' : (item.remark || item.groupKey);
      const ok = await askConfirm({
        title: '确认一键开通阿里云 CDT 服务',
        message: `即将为「${label}」提交开通云数据传输 (CDT) 服务。\n\n开通后，账号下按量公网流量将自动接入 CDT 免费额度（非中国内地 200 GB/月、中国内地 20 GB/月），避免普通按量高价流量费。开通本身免费，超出免费额度按 CDT 阶梯价计费。`,
        confirmText: '确认开通 CDT',
        danger: false
      });
      if (!ok.ok) return;
      cdtDiag.openingKey = item.groupKey;
      try {
        const res = await API.postJSON('open_cdt_service', { groupKey: item.groupKey });
        notifyToast(res.pending ? '已提交，等待状态复核' : (res.message || 'CDT 服务开通请求已提交'), res.pending ? 'warning' : 'success', 4000);
        await loadCDTDiagnostics(false);
      } catch (err) {
        notifyToast(err.message || '开通 CDT 失败', 'error');
        await loadCDTDiagnostics(false);
      } finally {
        cdtDiag.openingKey = '';
      }
    };

    // --- 3. SWAS (Simple Application Server) Sub-View & Firewall ---
    const instancesSubView = ref('ecs');
    const swasState = reactive({
      loading: false,
      syncing: false,
      loaded: false,
      items: [],
      warnings: [], scopes: [],
      error: '',
      selectedAccountIdx: '',
      regionId: '',
      busyIds: {}
    });
    const swasGuardDraft = reactive({});

    const resetSwasDraft = (sw) => {
      const threshold = Number(sw.thresholdPercent);
      const value = threshold >= 10 && threshold <= 100 ? threshold : 95;
      swasGuardDraft[sw.id] = {
        instanceId: sw.instanceId, thresholdPercent: value, autoStopEnabled: !!sw.autoStopEnabled,
        baseThreshold: value, baseEnabled: !!sw.autoStopEnabled, conflict: false
      };
    };
    const syncSwasDrafts = (list) => {
      const ids = new Set(list.map(sw => sw.id));
      for (const sw of list) {
        const d = swasGuardDraft[sw.id];
        if (d && d.instanceId === sw.instanceId &&
          (d.baseThreshold !== d.thresholdPercent || d.baseEnabled !== d.autoStopEnabled)) {
          d.conflict = d.baseThreshold !== Number(sw.thresholdPercent) || d.baseEnabled !== !!sw.autoStopEnabled;
        } else resetSwasDraft(sw);
      }
      for (const id of Object.keys(swasGuardDraft)) if (!ids.has(Number(id))) delete swasGuardDraft[id];
    };

    const swasAccountOptions = computed(() => {
      const accs = config.value?.Accounts || [];
      return accs.map((a, idx) => ({
        idx: String(idx),
        groupKey: a.groupKey || '',
        regionId: a.regionId || '',
        label: privacy.value
          ? `账号 #${idx + 1} (${a.siteType === 'international' ? '国际站' : '中国站'} · ${regionName(a.regionId)})`
          : `${a.remark || ('账号 ' + (idx + 1))} (${a.siteType === 'international' ? '国际站' : '中国站'} · ${regionName(a.regionId)})`
      }));
    });

    const loadSWASInstances = async () => {
      if (!loggedIn.value) return;
      const seq = ++swasSeq;
      swasState.loading = true;
      swasState.error = '';
      try {
        const res = await API.getJSON('list_swas_instances');
        if (seq !== swasSeq || !loggedIn.value) return;
        const list = Array.isArray(res.items) ? res.items : (Array.isArray(res.data) ? res.data : []);
        swasState.items = list;
        syncSwasDrafts(list);
        swasState.loaded = true;
      } catch (err) {
        if (seq === swasSeq && loggedIn.value) {
          swasState.error = err.message || '读取轻量应用服务器失败';
        }
      } finally {
        if (seq === swasSeq) swasState.loading = false;
      }
    };

    const setInstancesSubView = (view) => {
      const next = view === 'swas' ? 'swas' : 'ecs';
      instancesSubView.value = next;
      if (next === 'swas' && loggedIn.value && !swasState.loaded) {
        loadSWASInstances().catch(() => {});
      }
    };

    const syncSWASInstancesNow = async () => {
      if (!loggedIn.value || swasState.syncing || Object.values(swasState.busyIds).some(Boolean)) return;
      const seq = ++swasSyncSeq;
      swasState.syncing = true;
      swasState.error = '';
      swasState.warnings = [];
      try {
        const payload = {};
        if (swasState.selectedAccountIdx !== '') {
          const opt = swasAccountOptions.value[Number(swasState.selectedAccountIdx)];
          if (opt?.groupKey) payload.groupKey = opt.groupKey;
        }
        if (swasState.regionId && swasState.regionId.trim()) {
          payload.regionId = swasState.regionId.trim();
        }
        const res = await API.postJSON('sync_swas_instances', payload);
        if (seq !== swasSyncSeq || !loggedIn.value) return;
        const list = Array.isArray(res.items) ? res.items : (Array.isArray(res.data) ? res.data : []);
        // A completed remote sync supersedes any older SQLite list request.
        swasSeq++;
        swasState.loading = false;
        swasState.scopes = [...new Set(res.regions || [])];
        swasState.items = list;
        syncSwasDrafts(list);
        swasState.warnings = Array.isArray(res.warnings) ? res.warnings : [];
        swasState.loaded = true;
        notifyToast(`已同步轻量应用服务器（共 ${list.length} 台）`, swasState.warnings.length ? 'warning' : 'success');
      } catch (err) {
        if (seq === swasSyncSeq && loggedIn.value) {
          swasState.error = err.message || '同步轻量应用服务器失败';
          notifyToast(swasState.error, 'error');
        }
      } finally {
        if (seq === swasSyncSeq) swasState.syncing = false;
      }
    };

    const controlSWASInstance = async (sw, op) => {
      if (!sw?.id || swasState.syncing || swasState.busyIds[sw.id]) return;
      const session = swasSession;
      const opText = op === 'start' ? '开机' : op === 'stop' ? '停机' : '重启';
      if (op !== 'start') {
        const name = privacy.value ? '该轻量实例' : (sw.instanceName || sw.instanceId);
        const ok = await askConfirm({
          title: `确认${opText}轻量应用服务器`,
          message: `确定对「${name}」(${regionName(sw.regionId)}) 执行${opText}操作？`,
          confirmText: `确认${opText}`,
          danger: op === 'stop'
        });
        if (!ok.ok) return;
      }
      if (session !== swasSession || !loggedIn.value || swasState.syncing || swasState.busyIds[sw.id]) return;
      swasState.busyIds[sw.id] = true;
      try {
        const res = await API.postJSON('control_swas_instance', { id: sw.id, op });
        if (session !== swasSession || !loggedIn.value) return;
        swasSeq++;
        swasState.loading = false;
        const row = swasState.items.find(i => i.id === sw.id && i.instanceId === sw.instanceId);
        if (res.status && row) row.status = res.status;
        notifyToast(res.message || `轻量服务器${opText}指令已提交`, 'success');
      } catch (err) {
        notifyToast(err.message || `轻量服务器${opText}失败`, 'error');
      } finally {
        if (session === swasSession) delete swasState.busyIds[sw.id];
      }
    };

    const saveSWASGuard = async (sw) => {
      const d = swasGuardDraft[sw?.id];
      const key = 'guard-' + sw?.id;
      if (!d || d.conflict || swasState.syncing || swasState.busyIds[key]) return;
      const threshold = Number(d.thresholdPercent), enabled = !!d.autoStopEnabled;
      if (!Number.isFinite(threshold) || threshold < 10 || threshold > 100) {
        notifyToast('流量保护阈值必须在 10 到 100 之间', 'warning');
        return;
      }
      const session = swasSession;
      swasState.busyIds[key] = true;
      try {
        const res = await API.postJSON('save_swas_guard', {
          id: sw.id, thresholdPercent: threshold, autoStopEnabled: enabled,
          expectedThreshold: d.baseThreshold, expectedEnabled: d.baseEnabled
        });
        if (!loggedIn.value || session !== swasSession) return;
        const row = swasState.items.find(item => item.id === sw.id && item.instanceId === sw.instanceId);
        if (!row) return;
        swasSeq++;
        swasState.loading = false;
        Object.assign(row, { thresholdPercent: res.data?.thresholdPercent ?? threshold, autoStopEnabled: res.data?.autoStopEnabled ?? enabled });
        resetSwasDraft(row);
        notifyToast(res.message || '轻量流量保护阈值已保存', 'success');
      } catch (err) {
        if (session === swasSession && loggedIn.value) {
          notifyToast(err.message || '保存轻量流量保护失败', 'error');
          await loadSWASInstances();
        }
      } finally {
        if (session === swasSession) delete swasState.busyIds[key];
      }
    };

    const swasFwModal = reactive({
      open: false,
      inst: null,
      loading: false,
      busy: false,
      rules: [],
      error: '',
      form: {
        protocol: 'TCP',
        port: '443',
        sourceCidr: '0.0.0.0/0',
        remark: ''
      }
    });

    const loadSWASFirewallRules = async () => {
      if (!swasFwModal.inst?.id) return;
      const seq = ++swasFwSeq;
      const targetId = swasFwModal.inst.id;
      swasFwModal.loading = true;
      swasFwModal.error = '';
      try {
        const res = await API.getJSON('list_swas_firewall', { id: String(targetId) });
        if (seq !== swasFwSeq || !swasFwModal.open || swasFwModal.inst?.id !== targetId) return;
        swasFwModal.rules = Array.isArray(res.rules) ? res.rules : (Array.isArray(res.data) ? res.data : []);
      } catch (err) {
        if (seq === swasFwSeq && swasFwModal.open && swasFwModal.inst?.id === targetId) {
          swasFwModal.error = err.message || '查询轻量防火墙规则失败';
        }
      } finally {
        if (seq === swasFwSeq) swasFwModal.loading = false;
      }
    };

    const openSWASFirewallModal = async (sw) => {
      if (!sw?.id) return;
      swasFwSeq++;
      swasFwModal.inst = sw;
      swasFwModal.rules = [];
      swasFwModal.error = '';
      swasFwModal.busy = false;
      Object.assign(swasFwModal.form, { protocol: 'TCP', port: '443', sourceCidr: '0.0.0.0/0', remark: '' });
      swasFwModal.open = true;
      await loadSWASFirewallRules();
    };

    const closeSWASFirewallModal = () => {
      swasFwSeq++;
      swasFwModal.open = false;
      swasFwModal.loading = false;
      swasFwModal.inst = null;
      swasFwModal.rules = [];
    };

    const addSWASFirewallRule = async () => {
      if (!swasFwModal.inst?.id || swasFwModal.busy) return;
      const proto = swasFwModal.form.protocol || 'TCP';
      const needsPort = proto !== 'ICMP';
      const port = needsPort ? String(swasFwModal.form.port || '').trim() : '-1/-1';
      if (needsPort && !port) {
        notifyToast('请输入端口或端口范围（例如 443 或 8000/8080）', 'warning');
        return;
      }
      swasFwModal.busy = true;
      try {
        const res = await API.postJSON('add_swas_firewall', {
          id: swasFwModal.inst.id,
          protocol: proto,
          port,
          sourceCidr: String(swasFwModal.form.sourceCidr || '').trim() || '0.0.0.0/0',
          remark: String(swasFwModal.form.remark || '').trim()
        });
        swasFwModal.form.remark = '';
        notifyToast(res.message || '轻量防火墙规则已添加', 'success');
        await loadSWASFirewallRules();
      } catch (err) {
        notifyToast(err.message || '添加轻量防火墙规则失败', 'error');
      } finally {
        swasFwModal.busy = false;
      }
    };

    const deleteSWASFirewallRule = async (rule) => {
      if (!swasFwModal.inst?.id || !rule?.ruleId || swasFwModal.busy) return;
      const ok = await askConfirm({
        title: '确认删除轻量防火墙规则',
        message: `确定删除规则 ${rule.ruleProtocol} ${rule.port} (${rule.sourceCidrIp || '0.0.0.0/0'})？`,
        confirmText: '确认删除',
        danger: true
      });
      if (!ok.ok) return;
      swasFwModal.busy = true;
      try {
        const res = await API.postJSON('delete_swas_firewall', {
          id: swasFwModal.inst.id,
          ruleId: rule.ruleId
        });
        notifyToast(res.message || '轻量防火墙规则已删除', 'success');
        await loadSWASFirewallRules();
      } catch (err) {
        notifyToast(err.message || '删除防火墙规则失败', 'error');
      } finally {
        swasFwModal.busy = false;
      }
    };

    // --- 4. ECS v4 Lifecycle Ops (inside existing opsModal) ---
    const opsV4 = reactive({
      // Spec & Disk resize
      spec: { kind: 'type', instanceType: '', bandwidthOut: '' },
      loadingDisks: false,
      disks: [],
      diskResize: { diskId: '', newSize: 40, type: 'online', partitionVerified: false },
      // KeyPairs
      loadingKeyPairs: false,
      keyPairs: [],
      createKpName: '',
      createdPrivateKey: '',
      createdKeyName: '',
      importKp: { name: '', publicKeyBody: '' },
      // Custom Images
      loadingImages: false,
      images: [],
      createImg: { imageName: '', description: '' },
      copyTargetId: '',
      copyImg: { destRegionId: '', destImageName: '' },
      // Reset day & Bandwidth schedule
      policy: {
        trafficResetDay: 1,
        bwScheduleEnabled: false,
        bwScheduleLowStart: '01:00',
        bwScheduleLowEnd: '07:00',
        bwScheduleLowMbps: 5,
        bwScheduleNormalMbps: 100
      }
    });

    const clearCreatedPrivateKey = () => {
      opsV4.createdPrivateKey = '';
      opsV4.createdKeyName = '';
    };

    const syncOpsV4ForInstance = (inst) => {
      opsDisksSeq++;
      opsKpSeq++;
      opsImgSeq++;
      opsV4.loadingDisks = false;
      opsV4.loadingKeyPairs = false;
      opsV4.loadingImages = false;
      opsV4.disks = [];
      opsV4.keyPairs = [];
      opsV4.images = [];
      opsV4.spec.kind = 'type';
      opsV4.spec.instanceType = '';
      opsV4.spec.bandwidthOut = '';
      opsV4.policy.restoreNormal = false;
      opsV4.diskResize.partitionVerified = false;
      opsV4.diskResize.diskId = '';
      opsV4.diskResize.newSize = 40;
      opsV4.diskResize.type = 'online';
      opsV4.createKpName = '';
      clearCreatedPrivateKey();
      opsV4.importKp.name = '';
      opsV4.importKp.publicKeyBody = '';
      opsV4.createImg.imageName = '';
      opsV4.createImg.description = '';
      opsV4.copyTargetId = '';
      opsV4.copyImg.destRegionId = '';
      opsV4.copyImg.destImageName = '';
      opsV4.policy.trafficResetDay = normalizeResetDay(inst?.trafficResetDay || 1);
      opsV4.policy.bwScheduleEnabled = !!inst?.bwScheduleEnabled;
      opsV4.policy.bwScheduleLowStart = inst?.bwScheduleLowStart || '01:00';
      opsV4.policy.bwScheduleLowEnd = inst?.bwScheduleLowEnd || '07:00';
      opsV4.policy.bwScheduleLowMbps = Number(inst?.bwScheduleLowMbps) > 0 ? Number(inst.bwScheduleLowMbps) : 5;
      opsV4.policy.bwScheduleNormalMbps = Number(inst?.bwScheduleNormalMbps) > 0
        ? Number(inst.bwScheduleNormalMbps)
        : (Number(inst?.internetMaxBandwidthOut) > 0 ? Number(inst.internetMaxBandwidthOut) : 100);
    };

    // Immediately wipe one-time private key when opsModal closes or switches tab or privacy turns on
    watch(() => opsModal.open, (isOpen) => {
      if (!isOpen) {
        opsDisksSeq++;
        opsKpSeq++;
        opsImgSeq++;
        opsV4.loadingDisks = false;
        opsV4.loadingKeyPairs = false;
        opsV4.loadingImages = false;
        clearCreatedPrivateKey();
        opsV4.importKp.publicKeyBody = '';
        opsV4.copyTargetId = '';
      }
    });
    watch(() => opsModal.tab, (tab) => {
      if (tab !== 'keypair') clearCreatedPrivateKey();
    });
    watch(privacy, (p) => {
      if (p) clearCreatedPrivateKey();
    });

    const loadOpsDisks = async () => {
      const inst = opsModalInst.value;
      if (!inst?.id) return;
      const seq = ++opsDisksSeq;
      const targetId = inst.id;
      opsV4.loadingDisks = true;
      try {
        const res = await API.getJSON('list_instance_disks', { accountId: String(targetId) });
        if (seq !== opsDisksSeq || !opsModal.open || opsModal.instId !== targetId) return;
        const disks = Array.isArray(res.disks) ? res.disks : (Array.isArray(res.data) ? res.data : []);
        opsV4.disks = disks;
        if (disks.length && !disks.some((d) => d.diskId === opsV4.diskResize.diskId)) {
          opsV4.diskResize.diskId = disks[0].diskId;
          opsV4.diskResize.newSize = Math.max(20, (Number(disks[0].sizeGib) || 20) + 10);
        }
      } catch (err) {
        if (seq === opsDisksSeq && opsModal.open && opsModal.instId === targetId) {
          notifyToast(err.message || '读取云盘列表失败', 'error');
        }
      } finally {
        if (seq === opsDisksSeq) opsV4.loadingDisks = false;
      }
    };

    const onSelectResizeDisk = () => {
      const disk = opsV4.disks.find((d) => d.diskId === opsV4.diskResize.diskId);
      if (disk) {
        const cur = Number(disk.sizeGib) || 20;
        if ((Number(opsV4.diskResize.newSize) || 0) <= cur) {
          opsV4.diskResize.newSize = cur + 10;
        }
      }
    };

    const selectedDisk = computed(() => opsV4.disks.find(d => d.diskId === opsV4.diskResize.diskId));
    watch(() => opsV4.diskResize.diskId, () => {
      opsV4.diskResize.partitionVerified = false;
      if (selectedDisk.value?.online === false) opsV4.diskResize.type = 'offline';
    });

    const submitModifyInstanceSpec = async () => {
      const inst = opsModalInst.value;
      if (!inst?.id || opsModal.busy) return;
      const byType = opsV4.spec.kind === 'type';
      const targetType = byType ? String(opsV4.spec.instanceType || '').trim() : '';
      const bwOut = byType || opsV4.spec.bandwidthOut === '' ? null : Number(opsV4.spec.bandwidthOut);
      if (inst.instanceChargeType === 'PrePaid') return notifyToast('仅适用于按量实例', 'warning');
      if (byType && (!targetType || inst.status !== 'Stopped')) return notifyToast('请填写目标规格，先自行停机再变配', 'warning');
      if (!byType && (!Number.isInteger(bwOut) || bwOut < 0 || bwOut > 100 || inst.publicIpMode === 'eip')) {
        return notifyToast('普通公网出带宽须为 0–100 Mbps 的整数，EIP 请使用带宽调控', 'warning');
      }
      const ok = await askConfirm({
        title: '确认变更按量实例规格',
        message: `目标实例：${inst.instanceId}\n目标规格：${targetType || '保持不变'}\n公网出带宽：${bwOut !== null ? (bwOut === 0 ? '0 Mbps（可能中断公网）' : bwOut + ' Mbps') : '保持不变'}\n\n提示：阿里云按量实例升降配通常要求实例处于已停机 (Stopped) 状态，变配后按新规格计费。`,
        confirmText: '确认提交变配',
        danger: true
      });
      if (!ok.ok) return;
      opsModal.busy = true;
      try {
        const payload = { accountId: inst.id, instanceType: targetType };
        if (bwOut !== null) payload.bandwidthOut = bwOut;
        const res = await API.postJSON('modify_instance_spec', payload);
        notifyToast(res.message || '实例变配请求已提交', 'success', 4500);
        await fetchStatusData();
      } catch (err) {
        notifyToast(err.message || '变更实例规格失败', 'error');
      } finally {
        opsModal.busy = false;
      }
    };

    const submitResizeInstanceDisk = async () => {
      const inst = opsModalInst.value;
      if (!inst?.id || opsModal.busy) return;
      const diskId = String(opsV4.diskResize.diskId || '').trim();
      const newSize = Number(opsV4.diskResize.newSize);
      const rType = opsV4.diskResize.type === 'offline' ? 'offline' : 'online';
      if (!diskId) {
        notifyToast('请选择需要扩容的云盘', 'warning');
        return;
      }
      const curDisk = opsV4.disks.find((d) => d.diskId === diskId);
      if (curDisk && curDisk.sizeGib > 0 && newSize <= curDisk.sizeGib) {
        notifyToast(`目标容量 (${newSize} GiB) 必须大于当前容量 (${curDisk.sizeGib} GiB)`, 'warning');
        return;
      }
      if (!curDisk?.maxGib || !Number.isInteger(newSize) || newSize < curDisk.minGib || newSize > curDisk.maxGib || (rType === 'online' && !curDisk.online)) {
        return notifyToast('请按当前云盘用途、性能层与限制选择容量和扩容方式', 'warning');
      }
      const partitionVerified = !!opsV4.diskResize.partitionVerified;
      if (newSize > 2048 && !partitionVerified) return notifyToast('请先确认分区格式支持超过 2 TiB', 'warning');
      const ok = await askConfirm({
        title: '确认扩容实例云盘',
        message: `云盘：${diskId}${curDisk ? (' (' + curDisk.sizeGib + ' GiB → ' + newSize + ' GiB)') : (' → ' + newSize + ' GiB')}\n扩容模式：${rType === 'online' ? '在线扩容 (online)' : '离线扩容 (offline，需重启生效)'}\n\n风险提醒：云盘容量仅支持扩容不支持缩容，强烈建议先在「防失误快照」中创建临时快照！`,
        confirmText: '确认扩容',
        danger: true
      });
      if (!ok.ok) return;
      opsModal.busy = true;
      try {
        const res = await API.postJSON('resize_instance_disk', {
          accountId: inst.id,
          diskId,
          newSize, partitionVerified,
          type: rType
        });
        notifyToast(res.message || '云盘扩容请求已提交', 'success', 4500);
        await loadOpsDisks();
      } catch (err) {
        notifyToast(err.message || '云盘扩容失败', 'error');
      } finally {
        opsModal.busy = false;
      }
    };

    const loadOpsKeyPairs = async () => {
      const inst = opsModalInst.value;
      if (!inst?.groupKey) return;
      const seq = ++opsKpSeq;
      const targetId = inst.id;
      opsV4.loadingKeyPairs = true;
      try {
        const res = await API.getJSON('list_key_pairs', { groupKey: inst.groupKey, regionId: inst.regionId || '' });
        if (seq !== opsKpSeq || !opsModal.open || opsModal.instId !== targetId) return;
        opsV4.keyPairs = Array.isArray(res.keyPairs) ? res.keyPairs : (Array.isArray(res.data) ? res.data : []);
      } catch (err) {
        if (seq === opsKpSeq && opsModal.open && opsModal.instId === targetId) {
          notifyToast(err.message || '查询 SSH 密钥对失败', 'error');
        }
      } finally {
        if (seq === opsKpSeq) opsV4.loadingKeyPairs = false;
      }
    };

    const createKeyPairNow = async () => {
      const inst = opsModalInst.value;
      const name = String(opsV4.createKpName || '').trim();
      if (!inst?.groupKey || opsModal.busy) return;
      if (!name) {
        notifyToast('请输入新 SSH 密钥对名称', 'warning');
        return;
      }
      opsModal.busy = true;
      try {
        const res = await API.postJSON('create_key_pair', {
          groupKey: inst.groupKey,
          regionId: inst.regionId || '',
          name
        });
        opsV4.createKpName = '';
        opsV4.createdKeyName = res.keyPair?.name || name;
        opsV4.createdPrivateKey = res.privateKeyBody || '';
        notifyToast(res.message || 'SSH 密钥对已创建，请立即下载或复制私钥', 'success', 6000);
        await loadOpsKeyPairs();
      } catch (err) {
        notifyToast(err.message || '创建 SSH 密钥对失败', 'error');
      } finally {
        opsModal.busy = false;
      }
    };

    const downloadCreatedPrivateKey = () => {
      if (privacy.value || !opsV4.createdPrivateKey) return;
      const safeName = (opsV4.createdKeyName || 'ecs-keypair').replace(/[^A-Za-z0-9._-]/g, '_');
      const blob = new Blob([opsV4.createdPrivateKey], { type: 'application/x-pem-file;charset=utf-8' });
      triggerBlobDownload(blob, `${safeName}.pem`);
      notifyToast(`已下载 ${safeName}.pem，请妥善保管并执行 chmod 600`, 'success', 3500);
    };

    const importKeyPairNow = async () => {
      const inst = opsModalInst.value;
      const name = String(opsV4.importKp.name || '').trim();
      const publicKeyBody = String(opsV4.importKp.publicKeyBody || '').trim();
      if (!inst?.groupKey || opsModal.busy) return;
      if (!name || !publicKeyBody) {
        notifyToast('请填写密钥对名称与 SSH 公钥内容', 'warning');
        return;
      }
      opsModal.busy = true;
      try {
        const res = await API.postJSON('import_key_pair', {
          groupKey: inst.groupKey,
          regionId: inst.regionId || '',
          name,
          publicKeyBody
        });
        opsV4.importKp.name = '';
        opsV4.importKp.publicKeyBody = '';
        notifyToast(res.message || 'SSH 公钥已导入', 'success');
        await loadOpsKeyPairs();
      } catch (err) {
        notifyToast(err.message || '导入 SSH 公钥失败', 'error');
      } finally {
        opsModal.busy = false;
      }
    };

    const attachKeyPairNow = async (kp) => {
      const inst = opsModalInst.value;
      if (!inst?.id || !kp?.name || opsModal.busy) return;
      opsModal.busy = true;
      try {
        const res = await API.postJSON('attach_key_pair', { accountId: inst.id, name: kp.name });
        notifyToast(res.message || 'SSH 密钥对已绑定（重启实例生效）', 'success', 4000);
      } catch (err) {
        notifyToast(err.message || '绑定 SSH 密钥对失败', 'error');
      } finally {
        opsModal.busy = false;
      }
    };

    const detachKeyPairNow = async (kp) => {
      const inst = opsModalInst.value;
      if (!inst?.id || !kp?.name || opsModal.busy) return;
      const ok = await askConfirm({
        title: '确认解绑 SSH 密钥对',
        message: `确定将密钥对「${kp.name}」从当前实例 ${inst.instanceId} 解绑？`,
        confirmText: '确认解绑',
        danger: true
      });
      if (!ok.ok) return;
      opsModal.busy = true;
      try {
        const res = await API.postJSON('detach_key_pair', { accountId: inst.id, name: kp.name });
        notifyToast(res.message || 'SSH 密钥对已解绑', 'success', 3500);
      } catch (err) {
        notifyToast(err.message || '解绑 SSH 密钥对失败', 'error');
      } finally {
        opsModal.busy = false;
      }
    };

    const loadOpsSelfImages = async () => {
      const inst = opsModalInst.value;
      if (!inst?.groupKey) return;
      const seq = ++opsImgSeq;
      const targetId = inst.id;
      opsV4.loadingImages = true;
      try {
        const res = await API.getJSON('list_self_images', { groupKey: inst.groupKey, regionId: inst.regionId || '' });
        if (seq !== opsImgSeq || !opsModal.open || opsModal.instId !== targetId) return;
        opsV4.images = Array.isArray(res.images) ? res.images : (Array.isArray(res.data) ? res.data : []);
      } catch (err) {
        if (seq === opsImgSeq && opsModal.open && opsModal.instId === targetId) {
          notifyToast(err.message || '查询自定义镜像失败', 'error');
        }
      } finally {
        if (seq === opsImgSeq) opsV4.loadingImages = false;
      }
    };

    const createCustomImageNow = async () => {
      const inst = opsModalInst.value;
      if (!inst?.id || opsModal.busy) return;
      opsModal.busy = true;
      try {
        const res = await API.postJSON('create_custom_image', {
          accountId: inst.id,
          imageName: String(opsV4.createImg.imageName || '').trim(),
          description: String(opsV4.createImg.description || '').trim()
        });
        opsV4.createImg.imageName = '';
        opsV4.createImg.description = '';
        notifyToast(res.message || `自定义镜像创建已提交 (${res.imageId || ''})`, 'success', 4500);
        await loadOpsSelfImages();
      } catch (err) {
        notifyToast(err.message || '创建自定义镜像失败', 'error');
      } finally {
        opsModal.busy = false;
      }
    };

    const toggleCopyCustomImage = (img) => {
      if (opsV4.copyTargetId === img.imageId) {
        opsV4.copyTargetId = '';
        return;
      }
      opsV4.copyTargetId = img.imageId;
      opsV4.copyImg.destRegionId = '';
      opsV4.copyImg.destImageName = img.imageName ? `${img.imageName}-copy` : '';
    };

    const submitCopyCustomImage = async (img) => {
      const inst = opsModalInst.value;
      if (!inst?.groupKey || !img?.imageId || opsModal.busy) return;
      const destRegionId = String(opsV4.copyImg.destRegionId || '').trim();
      if (!destRegionId) {
        notifyToast('请选择目标地域', 'warning');
        return;
      }
      if (destRegionId === inst.regionId) {
        notifyToast('目标地域不能与当前源地域相同', 'warning');
        return;
      }
      opsModal.busy = true;
      try {
        const res = await API.postJSON('copy_custom_image', {
          groupKey: inst.groupKey,
          regionId: inst.regionId || '',
          imageId: img.imageId,
          destRegionId,
          destImageName: String(opsV4.copyImg.destImageName || '').trim()
        });
        opsV4.copyTargetId = '';
        notifyToast(res.message || `已提交跨区复制至 ${regionName(destRegionId)}`, 'success', 4500);
      } catch (err) {
        notifyToast(err.message || '跨区复制镜像失败', 'error');
      } finally {
        opsModal.busy = false;
      }
    };

    const deleteCustomImageNow = async (img) => {
      const inst = opsModalInst.value;
      if (!inst?.groupKey || !img?.imageId || opsModal.busy) return;
      const ok = await askConfirm({
        title: '确认删除自定义镜像',
        message: `确定永久删除自定义镜像「${img.imageName || img.imageId}」(${img.imageId})？删除后无法恢复。`,
        confirmText: '确认删除镜像',
        danger: true,
        extraCheckboxLabel: '强制删除（即使仍有实例引用该镜像）',
        extraCheckboxDefault: false
      });
      if (!ok.ok) return;
      const force = !!(ok && (ok.extra ?? ok.extraCheckbox));
      opsModal.busy = true;
      try {
        const res = await API.postJSON('delete_custom_image', {
          groupKey: inst.groupKey,
          regionId: inst.regionId || '',
          imageId: img.imageId,
          force
        });
        notifyToast(res.message || '自定义镜像已删除', 'success');
        await loadOpsSelfImages();
      } catch (err) {
        notifyToast(err.message || '删除自定义镜像失败', 'error');
      } finally {
        opsModal.busy = false;
      }
    };

    const saveAccountV4PolicyNow = async () => {
      const inst = opsModalInst.value;
      if (!inst?.id || opsModal.busy) return;
      const check = validateV4PolicyForm(opsV4.policy);
      if (!check.ok) {
        notifyToast(check.error, 'warning');
        return;
      }
      const limit = Number(inst.bandwidthLimit) || (inst.publicIpMode === 'eip' ? 200 : 100);
      if (check.payload.bwScheduleEnabled && Math.max(check.payload.bwScheduleLowMbps, check.payload.bwScheduleNormalMbps) > limit) {
        return notifyToast('本实例带宽上限为 ' + limit + ' Mbps', 'warning');
      }
      const restoreNormal = !!(inst.bwScheduleActive && !check.payload.bwScheduleEnabled && opsV4.policy.restoreNormal);
      if (restoreNormal) {
        const answer = await askConfirm({title:'关闭分时并恢复带宽',message:'将提交恢复至 ' + inst.bwScheduleNormalMbps + ' Mbps，可能改变费用。',danger:true,confirmText:'确认恢复'});
        if (!answer.ok) return;
      }
      opsModal.busy = true;
      try {
        const res = await API.postJSON('save_account_v4_policy', {
          accountId: inst.id,
          restoreNormal, ...check.payload
        });
        notifyToast(res.message || '实例流量周期与分时带宽策略已保存', 'success');
        await fetchStatusData();
      } catch (err) {
        notifyToast(err.message || '保存策略失败', 'error');
      } finally {
        opsModal.busy = false;
      }
    };

    // --- 5. Spot & Hot Stock/Price Active Radar Watches ---
    const stockWatches = reactive({
      loading: false,
      loaded: false,
      items: [],
      checkingId: 0,
      liveResults: {}
    });

    const stockWatchModal = reactive({
      open: false,
      busy: false,
      form: {
        id: 0,
        groupKey: '',
        regionId: 'cn-hongkong',
        zoneId: '',
        instanceType: 'ecs.e-c1m1.large',
        spotStrategy: 'SpotAsPriceGo',
        maxHourlyPrice: 0,
        alertOnStock: true,
        cooldownMinutes: 60,
        enabled: true
      }
    });

    const stockWatchCurrency = computed(() => {
      const acc = (config.value?.Accounts || []).find((a) => a.groupKey === stockWatchModal.form.groupKey);
      return siteDefaultCurrency(acc?.siteType || 'international');
    });

    const loadStockWatches = async () => {
      if (!loggedIn.value) return;
      const seq = ++stockWatchSeq;
      stockWatches.loading = true;
      try {
        const res = await API.getJSON('list_stock_watches');
        if (seq !== stockWatchSeq || !loggedIn.value) return;
        stockWatches.items = Array.isArray(res.items) ? res.items : (Array.isArray(res.data) ? res.data : []);
        stockWatches.loaded = true;
      } catch (_) {
        // silent on background tab load
      } finally {
        if (seq === stockWatchSeq) stockWatches.loading = false;
      }
    };

    const openStockWatchModal = (rule = null) => {
      const firstAcc = (config.value?.Accounts || [])[0];
      if (rule) {
        Object.assign(stockWatchModal.form, {
          id: rule.id || 0,
          groupKey: rule.groupKey || firstAcc?.groupKey || '',
          regionId: rule.regionId || firstAcc?.regionId || 'cn-hongkong',
          zoneId: rule.zoneId || '',
          instanceType: rule.instanceType || 'ecs.e-c1m1.large',
          spotStrategy: rule.spotStrategy || 'SpotAsPriceGo',
          maxHourlyPrice: Number(rule.maxHourlyPrice) || 0,
          alertOnStock: rule.alertOnStock !== false,
          cooldownMinutes: Number(rule.cooldownMinutes) || 60,
          enabled: rule.enabled !== false
        });
      } else {
        Object.assign(stockWatchModal.form, {
          id: 0,
          groupKey: firstAcc?.groupKey || '',
          regionId: firstAcc?.regionId || 'cn-hongkong',
          zoneId: '',
          instanceType: 'ecs.e-c1m1.large',
          spotStrategy: 'SpotAsPriceGo',
          maxHourlyPrice: 0,
          alertOnStock: true,
          cooldownMinutes: 60,
          enabled: true
        });
      }
      stockWatchModal.busy = false;
      stockWatchModal.open = true;
    };

    const onStockWatchAccountChange = () => {
      const acc = (config.value?.Accounts || []).find((a) => a.groupKey === stockWatchModal.form.groupKey);
      if (acc?.regionId) stockWatchModal.form.regionId = acc.regionId;
    };

    const saveStockWatchNow = async () => {
      if (stockWatchModal.busy) return;
      const f = stockWatchModal.form;
      if (!f.groupKey) { notifyToast('请选择阿里云账号组', 'warning'); return; }
      if (!String(f.regionId || '').trim()) { notifyToast('请填写地域 ID', 'warning'); return; }
      if (!String(f.instanceType || '').trim()) { notifyToast('请填写目标实例规格', 'warning'); return; }
      const maxPrice = Number(f.maxHourlyPrice) || 0;
      if (maxPrice < 0) { notifyToast('最高小时价格不能为负数', 'warning'); return; }
      const cd = Math.trunc(Number(f.cooldownMinutes) || 60);
      if (cd < 5 || cd > 1440) { notifyToast('告警冷却时间必须在 5 到 1440 分钟之间', 'warning'); return; }

      stockWatchModal.busy = true;
      try {
        await API.postJSON('save_stock_watch', {
          id: f.id || 0,
          groupKey: f.groupKey,
          regionId: String(f.regionId).trim(),
          zoneId: String(f.zoneId || '').trim(),
          instanceType: String(f.instanceType).trim(),
          spotStrategy: f.spotStrategy || 'SpotAsPriceGo',
          maxHourlyPrice: maxPrice,
          currency: stockWatchCurrency.value,
          alertOnStock: !!f.alertOnStock,
          cooldownMinutes: cd,
          enabled: !!f.enabled
        });
        stockWatchModal.open = false;
        notifyToast(f.id ? '库存/低价雷达规则已更新' : '库存/低价雷达规则已创建', 'success');
        await loadStockWatches();
      } catch (err) {
        notifyToast(err.message || '保存雷达规则失败', 'error');
      } finally {
        stockWatchModal.busy = false;
      }
    };

    const checkStockWatchNow = async (rule) => {
      if (!rule?.id || stockWatches.checkingId) return;
      stockWatches.checkingId = rule.id;
      try {
        const res = await API.postJSON('check_stock_watch_now', { id: rule.id });
        stockWatches.liveResults[rule.id] = res;
        if (res.data) {
          const idx = stockWatches.items.findIndex((x) => x.id === rule.id);
          if (idx >= 0) stockWatches.items[idx] = res.data;
        }
        const statusMsg = res.inStock
          ? `检测到有货（${(res.availableZones || []).length} 个可用区）${res.hasSpotPrice ? ` · 最低现价 ${res.spotPrice} ${res.currency || ''}/h` : ''}`
          : res.status==='Unknown' ? '未返回目标规格明细，库存待确认' : '当前暂未检测到可用库存';
        notifyToast(statusMsg, res.inStock ? 'success' : 'info', 4000);
      } catch (err) {
        notifyToast(err.message || '检测库存失败', 'error');
      } finally {
        stockWatches.checkingId = 0;
      }
    };

    const deleteStockWatchNow = async (rule) => {
      if (!rule?.id) return;
      const ok = await askConfirm({
        title: '删除库存/低价雷达规则',
        message: `确定删除监控规则：${regionName(rule.regionId)} · ${rule.instanceType}？`,
        confirmText: '确认删除',
        danger: true
      });
      if (!ok.ok) return;
      try {
        await API.postJSON('delete_stock_watch', { id: rule.id });
        delete stockWatches.liveResults[rule.id];
        stockWatches.items = stockWatches.items.filter((x) => x.id !== rule.id);
        notifyToast('监控规则已删除', 'success');
      } catch (err) {
        notifyToast(err.message || '删除雷达规则失败', 'error');
      }
    };

    // --- 6. RAM Minimum-Privilege Policy Generator & AK Security Audit ---
    const ramPolicyModal = reactive({
      open: false, loading: false, modules: ['readonly'], catalog: [], presets: {},
      accountUid: '', regions: '', policyJson: '', error: '', unscoped: [], acknowledged: false
    });
    const RAM_POLICY_MODULES = computed(() => ramPolicyModal.catalog);
    const invalidateRAMPolicy = () => {
      ramPolicySeq++;
      Object.assign(ramPolicyModal, { loading: false, policyJson: '', error: '', unscoped: [], acknowledged: false });
    };
    // Synchronous invalidation also prevents a late response from restoring old privileges.
    watch(() => [ramPolicyModal.modules.join(','), ramPolicyModal.accountUid, ramPolicyModal.regions, ramPolicyModal.open],
      invalidateRAMPolicy, { flush: 'sync' });

    const generateRAMPolicyNow = async () => {
      invalidateRAMPolicy();
      const seq = ramPolicySeq;
      const modules = [...ramPolicyModal.modules];
      ramPolicyModal.loading = true;
      try {
        const res = await API.postJSON('generate_ram_policy', {
          modules, accountUid: ramPolicyModal.accountUid.trim(), regions: ramPolicyModal.regions.trim()
        });
        if (seq !== ramPolicySeq || !ramPolicyModal.open || !loggedIn.value) return;
        if (!res.policyJson || !Array.isArray(res.catalog) || !res.presets ||
            JSON.stringify(res.modules) !== JSON.stringify(modules)) {
          throw new Error('返回的权限与选择不一致，请刷新页面后重试');
        }
        ramPolicyModal.catalog = res.catalog;
        ramPolicyModal.presets = res.presets;
        ramPolicyModal.unscoped = res.unscopedActions || [];
        ramPolicyModal.policyJson = res.policyJson;
      } catch (err) {
        if (seq === ramPolicySeq) ramPolicyModal.error = err.message || '生成 RAM 策略失败';
      } finally {
        if (seq === ramPolicySeq) ramPolicyModal.loading = false;
      }
    };

    const openRAMPolicyModal = async (presetModules = null) => {
      if (Array.isArray(presetModules) && presetModules.length) ramPolicyModal.modules = [...presetModules];
      ramPolicyModal.open = true;
      await generateRAMPolicyNow();
    };

    const toggleRAMPolicyModule = (modId) => {
      const mods = ramPolicyModal.modules;
      if (mods.includes(modId) && mods.length === 1) return;
      ramPolicyModal.modules = mods.includes(modId) ? mods.filter(id => id !== modId) : [...mods, modId];
      return generateRAMPolicyNow();
    };

    const selectRAMPolicyPreset = async (preset) => {
      const ids = ramPolicyModal.presets[preset];
      if (!ids) return;
      ramPolicyModal.modules = [...ids];
      await generateRAMPolicyNow();
    };

    const ramAuditModal = reactive({
      open: false,
      loading: false,
      groupKey: '',
      remark: '',
      userName: '',
      permissionDenied: false,
      message: '',
      keys: [],
      error: ''
    });

    const runRAMAuditNow = async () => {
      if (!ramAuditModal.groupKey) return;
      const seq = ++ramAuditSeq;
      ramAuditModal.loading = true;
      ramAuditModal.error = '';
      ramAuditModal.permissionDenied = false;
      ramAuditModal.message = '';
      try {
        const res = await API.postJSON('audit_ram_access_keys', {
          groupKey: ramAuditModal.groupKey,
          userName: String(ramAuditModal.userName || '').trim()
        });
        if (seq !== ramAuditSeq || !ramAuditModal.open) return;
        ramAuditModal.permissionDenied = !!res.permissionDenied;
        ramAuditModal.message = res.message || '';
        ramAuditModal.keys = Array.isArray(res.keys) ? res.keys : (Array.isArray(res.data) ? res.data : []);
      } catch (err) {
        if (seq === ramAuditSeq && ramAuditModal.open) {
          ramAuditModal.error = err.message || 'AK 安全体检失败';
        }
      } finally {
        if (seq === ramAuditSeq) ramAuditModal.loading = false;
      }
    };

    const openRAMAuditModal = async (acc) => {
      if (!acc?.groupKey) return;
      ramAuditSeq++;
      ramAuditModal.groupKey = acc.groupKey;
      ramAuditModal.remark = acc.remark || acc.AccessKeyId || '';
      ramAuditModal.userName = '';
      ramAuditModal.permissionDenied = false;
      ramAuditModal.message = '';
      ramAuditModal.keys = [];
      ramAuditModal.error = '';
      ramAuditModal.open = true;
      await runRAMAuditNow();
    };

    const jumpToRAMPolicyForAudit = async () => {
      ramAuditModal.open = false;
      await openRAMPolicyModal(['ram_audit']);
    };

    // --- 8. Multi-Account Batch Import, Diagnostics Bundle & Prometheus ---
    const batchImportModal = reactive({
      open: false,
      mode: 'csv',
      text: '',
      overwrite: false,
      busy: false,
      result: null,
      error: ''
    });

    const openBatchImportModal = () => {
      batchImportModal.mode = 'csv';
      batchImportModal.text = '';
      batchImportModal.overwrite = false;
      batchImportModal.busy = false;
      batchImportModal.result = null;
      batchImportModal.error = '';
      batchImportModal.open = true;
    };

    const fillBatchImportTemplate = () => {
      batchImportModal.text = batchImportModal.mode === 'json' ? BATCH_IMPORT_JSON_TEMPLATE : BATCH_IMPORT_CSV_TEMPLATE;
      batchImportModal.result = null;
      batchImportModal.error = '';
    };

    const submitBatchImport = async () => {
      if (batchImportModal.busy) return;
      const parsed = parseBatchImportInput(batchImportModal.mode, batchImportModal.text, batchImportModal.overwrite);
      if (!parsed.ok) {
        batchImportModal.error = parsed.error;
        notifyToast(parsed.error, 'warning');
        return;
      }
      batchImportModal.busy = true;
      batchImportModal.error = '';
      batchImportModal.result = null;
      try {
        const res = await API.postJSON('batch_import_accounts', parsed.payload);
        batchImportModal.result = {
          added: Number(res.added) || 0,
          updated: Number(res.updated) || 0,
          skipped: Number(res.skipped) || 0,
          errors: Array.isArray(res.errors) ? res.errors : []
        };
        const msg = `导入完成：新增 ${batchImportModal.result.added} / 更新 ${batchImportModal.result.updated} / 跳过 ${batchImportModal.result.skipped}`;
        notifyToast(msg, batchImportModal.result.errors.length ? 'warning' : 'success', 4500);
        if (batchImportModal.result.added > 0 || batchImportModal.result.updated > 0) {
          await Promise.allSettled([fetchConfig(true), fetchStatusData(), fetchOverviewCharts()]);
        }
      } catch (err) {
        batchImportModal.error = err.message || '批量导入失败';
        notifyToast(batchImportModal.error, 'error');
      } finally {
        batchImportModal.busy = false;
      }
    };

    const diagnosticsExporting = ref(false);
    const exportDiagnosticsBundle = async () => {
      if (diagnosticsExporting.value) return;
      diagnosticsExporting.value = true;
      try {
        const res = await API.request('index.php?action=export_diagnostics', { method: 'GET' });
        if (!res.ok) {
          const err = await res.json().catch(() => ({}));
          throw new Error(err.error || err.message || '导出脱敏诊断包失败');
        }
        const blob = await res.blob();
        const cd = res.headers.get('Content-Disposition') || '';
        const m = cd.match(/filename="?([^"]+)"?/);
        const filename = m ? m[1] : 'ecs-controller-diagnostics.json';
        triggerBlobDownload(blob, filename);
        notifyToast('已导出脱敏诊断包（零密钥/零 IP/零域名）', 'success', true);
      } catch (err) {
        notifyToast(privacy.value ? '导出脱敏诊断包失败' : (err.message || '导出脱敏诊断包失败'), 'error', true);
      } finally {
        diagnosticsExporting.value = false;
      }
    };

    const closeV4Modals = () => {
      closeSWASFirewallModal();
      ramPolicySeq++;
      ramPolicyModal.open = false;
      ramPolicyModal.loading = false;
      ramAuditSeq++;
      ramAuditModal.open = false;
      ramAuditModal.loading = false;
      stockWatchModal.open = false;
      batchImportModal.open = false;
      batchImportModal.text = '';
      clearCreatedPrivateKey();
    };

    const resetV4OnLogout = () => {
      cdtDiagSeq++;
      swasSeq++; swasSyncSeq++; swasSession++;
      swasFwSeq++;
      opsDisksSeq++;
      opsKpSeq++;
      opsImgSeq++;
      stockWatchSeq++;
      ramPolicySeq++;
      ramAuditSeq++;
      Object.assign(cdtDiag, { loading: false, loaded: false, items: [], queriedAt: 0, error: '', openingKey: '' });
      instancesSubView.value = 'ecs';
      Object.assign(swasState, { loading: false, syncing: false, loaded: false, items: [], warnings: [], scopes: [], error: '', selectedAccountIdx: '', regionId: '' });
      for (const k of Object.keys(swasState.busyIds)) delete swasState.busyIds[k];
      for (const k of Object.keys(swasGuardDraft)) delete swasGuardDraft[k];
      Object.assign(stockWatches, { loading: false, loaded: false, items: [], checkingId: 0 });
      for (const k of Object.keys(stockWatches.liveResults)) delete stockWatches.liveResults[k];
      syncOpsV4ForInstance(null);
      ramPolicyModal.modules = ['readonly'];
      ramPolicyModal.accountUid = '';
      ramPolicyModal.regions = '';
      ramPolicyModal.policyJson = '';
      ramAuditModal.userName = '';
      ramAuditModal.groupKey = '';
      ramAuditModal.remark = '';
      ramAuditModal.keys = [];
      batchImportModal.result = null;
      batchImportModal.error = '';
      closeV4Modals();
    };

    return {
      // Constants & pure formatters
      RAM_POLICY_MODULES,
      SWAS_FIREWALL_PROTOCOLS,
      DNS_RECORD_TYPES,
      orphanKindMeta,
      canCleanupOrphanItem,
      swasUsagePercent,
      formatSwasSpec,
      buildPrometheusScrapeConfig,
      // CDT Diagnostics
      cdtDiag,
      loadCDTDiagnostics,
      openCDTServiceForOwner,
      // SWAS & Firewall
      instancesSubView,
      setInstancesSubView,
      swasState,
      swasGuardDraft,
      swasAccountOptions,
      loadSWASInstances,
      syncSWASInstancesNow,
      controlSWASInstance,
      saveSWASGuard, resetSwasDraft,
      swasFwModal,
      openSWASFirewallModal,
      closeSWASFirewallModal,
      loadSWASFirewallRules,
      addSWASFirewallRule,
      deleteSWASFirewallRule,
      // Ops v4 tabs
      opsV4,
      syncOpsV4ForInstance,
      clearCreatedPrivateKey,
      loadOpsDisks,
      onSelectResizeDisk,
      submitModifyInstanceSpec, selectedDisk,
      submitResizeInstanceDisk,
      loadOpsKeyPairs,
      createKeyPairNow,
      downloadCreatedPrivateKey,
      importKeyPairNow,
      attachKeyPairNow,
      detachKeyPairNow,
      loadOpsSelfImages,
      createCustomImageNow,
      toggleCopyCustomImage,
      submitCopyCustomImage,
      deleteCustomImageNow,
      saveAccountV4PolicyNow,
      // Stock Watch Radar
      stockWatches,
      stockWatchModal,
      stockWatchCurrency,
      loadStockWatches,
      openStockWatchModal,
      onStockWatchAccountChange,
      saveStockWatchNow,
      checkStockWatchNow,
      deleteStockWatchNow,
      // RAM Policy & AK Audit
      ramPolicyModal,
      openRAMPolicyModal,
      toggleRAMPolicyModule,
      selectRAMPolicyPreset,
      generateRAMPolicyNow,
      ramAuditModal,
      openRAMAuditModal,
      runRAMAuditNow,
      jumpToRAMPolicyForAudit,
      // Batch Import & Diagnostics
      batchImportModal,
      openBatchImportModal,
      fillBatchImportTemplate,
      submitBatchImport,
      diagnosticsExporting,
      exportDiagnosticsBundle,
      // Lifecycle
      closeV4Modals,
      resetV4OnLogout
    };
  }

  return {
    SWAS_FIREWALL_PROTOCOLS,
    DNS_RECORD_TYPES,
    BATCH_IMPORT_CSV_TEMPLATE,
    BATCH_IMPORT_JSON_TEMPLATE,
    orphanKindMeta,
    canCleanupOrphanItem,
    swasUsagePercent,
    formatSwasSpec,
    normalizeResetDay,
    validHHMM2359,
    validateV4PolicyForm,
    parseBatchImportInput,
    buildPrometheusScrapeConfig,
    setup
  };
});
