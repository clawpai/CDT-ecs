(function (root, factory) {
  const api = factory(root);
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.ECSCharts = api;
})(typeof globalThis !== 'undefined' ? globalThis : this, function (root) {
  'use strict';

  const instances = new WeakMap();
  const pending = new WeakMap();

  const clearPending = (el) => {
    const p = el && pending.get(el);
    if (!p) return;
    p.ro?.disconnect();
    pending.delete(el);
  };

  // ECharts' canvas cannot resolve CSS variables itself. Read the semantic
  // colours once per update, outside the tooltip and resize paths.
  const stylePalette = (el, dark, style) => {
    const classic = style === 'classic';
    const css = root.getComputedStyle?.(el);
    const token = (key, fallback) => css?.getPropertyValue('--' + key).trim() || fallback;
    const first = token('chart-stroke', dark ? '#ffb278' : '#e26f32');
    const end = token('chart-end', first);
    const straight = ['minimal','flat','cyber','tech'].includes(style);
    return {
      text: token('ink-muted', dark ? '#c4c7e4' : '#766261'),
      ink: token('ink', dark ? '#fff5ee' : '#362a30'),
      grid: classic ? (dark ? '#3b3e5b' : '#eee5dd') : dark ? '#ffffff1d' : '#23375520',
      tooltipBg: classic ? (dark ? '#282a46' : '#fffdf9') : (dark ? '#16181f' : '#ffffff'),
      line: first === end ? first : { type:'linear', x:0, y:0, x2:1, y2:0, colorStops:[{offset:0,color:first},{offset:1,color:end}] },
      fillTop: classic ? (dark ? '#ffac6f54' : '#ffb07764') : first + (dark ? '59' : '35'),
      fillBottom: style === 'flat' ? 'flat' : first + '00',
      point: token('chart-dot', first),
      smooth: straight ? 0 : classic ? .16 : .25,
      width: style === 'flat' ? 3 : classic ? 2.8 : 2.25,
      symbol: style === 'inkgold' ? 'diamond' : straight ? 'rect' : 'circle',
      symbolSize: 6, splitType: straight || style === 'apple' ? 'solid' : 'dashed'
    };
  };

  const ensureChart = (el) => {
    if (!el || !root.echarts) return null;
    const entry = instances.get(el);
    if (entry && !entry.chart.isDisposed()) return entry.chart;
    const chart = root.echarts.init(el);
    const ro = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(() => { if (!chart.isDisposed()) chart.resize(); }) : null;
    ro?.observe(el);
    instances.set(el, { chart, ro });
    return chart;
  };

  const dispose = (el) => {
    clearPending(el);
    const entry = el && instances.get(el);
    if (!entry) return;
    entry.ro?.disconnect();
    if (!entry.chart.isDisposed()) entry.chart.dispose();
    instances.delete(el);
  };

  const renderTrafficTrend = (el, points, mode = '24h', isDark = true, uiStyle = '', markers = []) => {
    if (!el) return;
    if (!el.clientWidth || !el.clientHeight) {
      if (typeof ResizeObserver !== 'undefined') {
        const existing = pending.get(el);
        const args = [points, mode, isDark, uiStyle, markers];
        if (existing) {
          existing.args = args;
        } else {
          const rec = { args, ro: null };
          rec.ro = new ResizeObserver(() => {
            if (!el.clientWidth || !el.clientHeight) return;
            const latest = pending.get(el);
            clearPending(el);
            if (latest) renderTrafficTrend(el, ...latest.args);
          });
          pending.set(el, rec);
          rec.ro.observe(el);
        }
      }
      return;
    }
    clearPending(el);
    const chart = ensureChart(el);
    if (!chart) return;
    const resolved = uiStyle || root.document?.documentElement?.getAttribute('data-style') || 'classic';
    const c = stylePalette(el, isDark, resolved);
    const list = Array.isArray(points) ? points : [];
    const labels = list.map((p) => (mode === '24h' ? p.time : (p.date || '').slice(5)));
    const values = list.map((p) => (p.value == null ? null : Number.isFinite(Number(p.value)) ? Number(Number(p.value).toFixed(3)) : null));
    const areaColor = c.fillBottom === 'flat'
      ? c.fillTop
      : { type: 'linear', x: 0, y: 0, x2: 0, y2: 1, colorStops: [{ offset: 0, color: c.fillTop }, { offset: 1, color: c.fillBottom }] };

    // Reserve a label row above the data. Nearby events keep their line
    // and stay in the event list even if both captions would not fit.
    const occupied = [];
    const marks = markers.map(mark => {
      const col = mark.xAxis / Math.max(1,values.length - 1);
      const width = Math.max(0,el.clientWidth-88);
      const span = mark.name.length*12+12;
      const left = col*width - (col>.83 ? span : col<.17 ? 0 : span/2);
      const show = width>=span && !occupied.some(([a,b])=>left<b+6 && left+span+6>a);
      if(show)occupied.push([left,left+span]);
      return {...mark,label:{show,align:col>.83?'right':col<.17?'left':'center'}};
    });
    chart.setOption({
      animation: !root.matchMedia?.('(prefers-reduced-motion: reduce)').matches && !root.document?.querySelector('.no-motion'),
      animationDuration: resolved === 'cyber' ? 220 : 380,
      animationDurationUpdate: 280,
      animationEasing: 'cubicOut',
      grid: { left: 8, right: 19, top: marks.length ? 28 : 16, bottom: 5, containLabel: true },
      xAxis: { type: 'category', data: labels, boundaryGap: false, axisLine: { show: resolved === 'minimal' || resolved === 'shadcn', lineStyle: { color: c.grid } }, axisTick: { show: false }, axisLabel: { color: c.text, fontSize: 11, hideOverlap: true, margin: 12 } },
      yAxis: { type: 'value', scale: true, splitNumber: 4, axisLabel: { color: c.text, fontSize: 11, formatter: '{value} GB' }, splitLine: { lineStyle: { color: c.grid, type: c.splitType } } },
      tooltip: {
        trigger: 'axis', confine: true, renderMode: 'richText',
        backgroundColor: c.tooltipBg, borderColor: c.grid, borderWidth: 1,
        axisPointer: { type: 'line', lineStyle: { color: c.point, width: 1, opacity: 0.55, type: resolved === 'minimal' ? 'solid' : 'dashed' } },
        textStyle: { color: c.ink, fontSize: 12, fontFamily: resolved === 'shadcn' ? 'Inter, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif' : undefined },
        valueFormatter: (v) => (v == null ? '—' : v + ' GB')
      },
      series: [{
        id:'traffic',
        markLine:{silent:true,animation:false,symbol:'none',lineStyle:{color:c.point,opacity:.85,type:'dashed'},
          label:{show:true,formatter:'{b}',position:'end',rotate:0,distance:7,color:c.ink,fontSize:11,fontWeight:600},data:marks},
        name: '本月累计出站', type: 'line', data: values, showSymbol: values.length < 9,
        smooth: c.smooth, symbol: c.symbol, symbolSize: c.symbolSize,
        emphasis: { scale: 1.35 },
        lineStyle: { width: c.width, color: c.line, cap: 'round', join: 'round' },
        itemStyle: { color: c.point },
        areaStyle: { color: areaColor }
      }]
    }, { notMerge: false });
  };

  return { renderTrafficTrend, dispose };
});
