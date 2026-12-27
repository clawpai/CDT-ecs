(function (root, factory) {
  const api = factory(root);
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.ECSThemes = api;
})(typeof globalThis !== 'undefined' ? globalThis : this, function (root) {
  'use strict';

  // Keep saved preference IDs stable across artwork revisions.
  const theme = (id, name, short, tag, desc, swatches) => ({
    id, name, short, tag, desc, swatches,
    logo: `static/img/themes/${id}/logo.webp`, hero: `static/img/themes/${id}/hero.webp`, preview: `static/img/themes/${id}/hero-preview.webp`
  });
  const THEMES = [
    { id: 'classic', name: '经典暖系', short: '经典', tag: 'Cozy Warm',     desc: '晨光里的热可可与月夜游戏时光', logo: 'static/img/umaru-avatar.webp', hero: 'static/img/umaru-day.webp', preview: 'static/img/umaru-day-preview.webp', swatches: ['#FFF8F1', '#FFB36B', '#AC461E', '#157055'] },
    theme('minimal', '日照构成', '极简', 'Solstice', '朱砂球、蓝拱门与几何日影', ['#f2e1ce', '#b2341e', '#8fbaff', '#78dbc0']),
    theme('tech', '轨道通信', '科技', 'Uplink', '卫星掠过地球，海岸亮起信标', ['#02152c', '#68d8ff', '#ffaa63', '#73e9bc']),
    theme('flat', '晴空邮局', '扁平', 'Air Mail', '柠黄邮机穿过夏日积云', ['#8fd2f7', '#143e88', '#ff9972', '#76dbbf']),
    theme('apple', '云端玻璃', '苹果', 'Cloud Glass', '磨砂水晶云与虹彩折光', ['#d3e0f5', '#1656c2', '#c5a6ff', '#67dfb1']),
    theme('aurora', '极光山居', '极光', 'Polar Lake', '极光下的暖灯木屋与雪山倒影', ['#0f0b31', '#7ef9d0', '#fba7af', '#72f1cb']),
    theme('cyber', '夜驰霓城', '赛博', 'After Hours', '霓虹都市、雨夜与跑车尾灯', ['#200b34', '#ff6183', '#b79aff', '#56e5ea']),
    theme('inkgold', '金池锦鲤', '黑金', 'Koi Atelier', '黑漆金箔、双锦鲤与金色涟漪', ['#0d0b0a', '#ecc06e', '#f2a29d', '#8cd2b2']),
    theme('botanical', '竹影白鹤', '林境', 'Bamboo Grove', '工笔白鹤、竹影与朱日', ['#eef2e4', '#236445', '#f2a584', '#80d8e0']),
    theme('oceanic', '鲸落深蓝', '深海', 'Blue Passage', '深海里并肩洄游的座头鲸', ['#022545', '#57e7d8', '#ff98a4', '#8bbdff']),
    theme('sakura', '春日富士', '和风', 'Hanami', '木版画中的富士、鸟居与落樱', ['#fdebea', '#a92d51', '#9dc5ff', '#83dbb4']),
    theme('shadcn', 'Shadcn UI', 'Shadcn', 'Zinc & Jade', '石墨机架、翡翠晶体与电路', ['#e5e5e7', '#047650', '#5ad3a3', '#a3baff'])
  ];

  const VALID_IDS = new Set(THEMES.map((t) => t.id));
  const normalizeStyle = (v) => (VALID_IDS.has(v) ? v : 'classic');
  const getThemeMeta = (v) => THEMES.find((t) => t.id === normalizeStyle(v)) || THEMES[0];


  // Small line icons share a 24-unit grid. The second stroke carries each
  // theme's accent; controls on solid buttons always use the button foreground.
  const paths = {
    dashboard: ['M3 3h7v10H3zM14 3h7v5h-7zM14 12h7v9h-7z', 'M3 17h7v4H3z'],
    instances: ['M3 4h18v6H3zM3 14h18v6H3z', 'M6 7h2m-2 10h2'],
    accounts: ['M20 8V6H5a2 2 0 0 0-2 2v10q0 2 2 2h15V9H5M4 6l13-3v3', 'M21 12h-6v5h6z'],
    rotation: ['M4 11a8 8 0 0 1 14-4l2 2V4M20 9h-5','M20 13a8 8 0 0 1-14 4l-2-2v5M4 15h5'],
    logs: ['M5 3h14v18H5zM9 8h6m-6 4h6','M9 16h3'],
    settings: ['M3 6h4m4 0h10M3 12h10m4 0h4M3 18h5m4 0h9','M7 4h4v4H7zm6 6h4v4h-4zm-5 6h4v4H8z'],
    list: ['M8 5h13M8 12h13M8 19h13','M3 5h.8M3 12h.8M3 19h.8'],
    pool: ['M4 6q8-6 16 0v12q-8 6-16 0zM4 6q8 6 16 0','M4 12q8 6 16 0'],
    about: ['M12 2a10 10 0 1 0 .01 0','M12 11v6m0-10v.5'],
    trend: ['M3 4v16h18','M6 15l5-6 4 3 6-7m-5 0h5v5'],
    today: ['M4 5h16v15H4zM8 3v4m8-4v4M4 10h16','M9 15l2 2 4-4'],
    yesterday: ['M4 9a9 9 0 1 1 0 7M4 4v5h5','M12 7v6l3 2'],
    protect: ['M12 2 4 5v6q0 7 8 11 8-4 8-11V5z','M8 12l3 3 5-6'],
    cup: ['M4 6h13v6a6 6 0 0 1-6 6h-1a6 6 0 0 1-6-6zM17 7q8 3 0 7M3 21h16','M8 2v1m5-1v1'],
    cost: ['M12 2a10 10 0 1 0 .01 0','M8 8l4 4 4-4M8 13h8m-8 3h8m-4-4v6'],
    balance: ['M12 3v17m-5 0h10M3 7l18-2','M6 7l-4 8q4 3 8 0zM18 6l-4 8q4 3 8 0z'],
    automation: ['M4 4h6v6H4zm10 10h6v6h-6z','M14 7h3v3M10 17H7v-3'],
    ddns: ['M12 2a10 10 0 1 0 .01 0M2 12h20','M12 2q-9 10 0 20 9-10 0-20z'],
    notify: ['M4 17q2-2 2-7a6 6 0 0 1 12 0q0 5 2 7z','M10 20q2 3 4 0M12 2v2'],
    apikeys: ['M8 7a5 5 0 1 0 .01 0m5 5h9','M20 12v4m-4-4v2'],
    security: ['M4 10h16v11H4zM7 10V7a5 5 0 0 1 10 0v3','M12 14v3'],
    brand: ['M3 4h18v16H3zM3 17l6-6 4 4 3-3 5 5','M15 7a1.5 1.5 0 1 0 .01 0'],
    privacy: ['M3 8q9 12 18 0','M6 12l-2 3m6-1-1 4m5-4 1 4m3-6 2 3'],
    reveal: ['M2 12q10-15 20 0-10 15-20 0z','M12 9a3 3 0 1 0 .01 0'],
    sun: ['M12 7a5 5 0 1 0 .01 0','M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1 1m12 12 1 1M5 19l1-1M18 6l1-1'],
    moon: ['M11 3a9 9 0 1 0 10 10A8 8 0 0 1 11 3z','M18 3v5m-2.5-2.5h5'],
    system: ['M3 4h18v13H3zM8 21h8m-4-4v4','M7 13h4'],
    search: ['M10.5 3a7.5 7.5 0 1 0 .01 0','M16 16l5 5'],
    logout: ['M10 3H4v18h6','M9 12h12m-5-5 5 5-5 5'],
    add: ['M4 12h16M12 4v16'], create: ['M4 4h16v16H4z','M12 8v8M8 12h8'], edit: ['M4 16 17 3l4 4L8 20l-5 1z','M14 6l4 4'],
    save: ['M4 12l5 5L20 6'], remove: ['M4 6h16M9 6V3h6v3M6 6l1 15h10l1-15','M10 10v7m4-7v7'],
    copy: ['M8 8h12v13H8z','M4 16V3h11'], close: ['M5 5l14 14M5 19 19 5'],
    up: ['M12 20V4M5 11l7-7 7 7'], down: ['M12 4v16M5 13l7 7 7-7'],
    back: ['M21 12H3m7-7-7 7 7 7'], next: ['M3 12h18m-7-7 7 7-7 7'],
    sync: ['M4 10V5h5M4 10a8 8 0 0 1 15-2M20 14v5h-5m5-5a8 8 0 0 1-15 2'],
    swap: ['M3 8h17l-4-4','M21 16H4l4 4'], send: ['M2 10 22 2l-8 20-3-9z','M11 13 22 2'],
    power: ['M6 6a9 9 0 1 0 12 0','M12 2v10'], stop: ['M5 5h14v14H5z'],
    download: ['M4 16v4h16v-4','M12 3v12m-5-5 5 5 5-5'], upload: ['M4 16v4h16v-4','M12 15V3m-5 5 5-5 5 5'],
    help: ['M12 2a10 10 0 1 0 .01 0','M9 9a3 3 0 1 1 5 2l-2 2v1m0 3v.3'],
    label: ['M3 3h9l9 9-9 9-9-9z','M8 7a1 1 0 1 0 .01 0'],
    speed: ['M3 18a10 10 0 1 1 18 0H3','M12 14l5-6'],
    star: ['M12 2q1 9 10 10-9 1-10 10Q11 13 2 12q9-1 10-10z'],
    theme: ['M12 3a9 9 0 1 0 .01 0','M12 3a9 9 0 0 1 0 18V3'],
    palette: ['M3 3h7v7H3zm0 11h7v7H3zm11 0h7v7h-7z','M17.5 3a3.5 3.5 0 1 0 .01 0']
  };
  const accents = {
    minimal: 'M17 2h5v5h-5z', tech: 'M1 8V1h7v2H3v5zM23 16v7h-7v-2h5v-5z',
    flat: 'M2 2h20v20H2z', apple: 'M4 4Q12-1 20 4Q25 12 20 20Q12 25 4 20Q-1 12 4 4',
    aurora: 'M19 0Q19 5 24 5Q19 5 19 10Q19 5 14 5Q19 5 19 0',
    cyber: 'M15 23l4-6h2l-4 6zm4 0 4-6h1l-3 6z',
    inkgold: 'M12 0 24 12 12 24 0 12z', botanical: 'M16 7Q15 1 24 1Q23 8 16 7',
    oceanic: 'M1 20q5-4 11-1t11-1v3q-5 4-11 1T1 23z',
    sakura: 'M18 6Q16 3 19 1Q21 3 18 6Q21 2 23 5Q23 8 18 6Q21 8 18 11Q15 9 18 6Q13 7 14 4Q15 2 18 6'
  };
  function renderIconByTheme(h, rawStyle, name, isNav) {
    const style = normalizeStyle(rawStyle);
    const angular = ['tech','minimal','cyber'].includes(style);
    const children = [];
    if (isNav && accents[style]) {
      const tile = ['flat','apple','inkgold'].includes(style);
      children.push(h('path', { d: accents[style], stroke: 'none', fill: 'var(--icon-accent)', opacity: tile ? .19 : .95 }));
    }
    const parts = Object.hasOwn(paths, name) ? paths[name] : paths.star;
    children.push(...parts.map((d,i)=>h('path', {
      d, fill: 'none', stroke: i ? 'var(--icon-detail, currentColor)' : 'currentColor',
      'stroke-linecap': angular ? 'square' : 'round', 'stroke-linejoin': angular ? 'miter' : 'round',
      'stroke-width': style === 'flat' ? 2.3 : style === 'inkgold' ? 1.55 : 1.85,
      transform: isNav && accents[style] ? 'translate(2.4 2.4) scale(.8)' : undefined
    })));
    return h('svg', { viewBox:'0 0 24 24', class:'theme-svg theme-svg-'+style, focusable:'false', 'aria-hidden':'true' }, children);
  }
  function renderSticker(h, style, name) {
    return h('span', {
      class: ['sticker', 'theme-sticker', 'theme-sticker-' + normalizeStyle(style), 'sticker-' + (name || 'star')],
      'aria-hidden': 'true'
    }, [renderIconByTheme(h, style, name, false)]);
  }

  const NavIconComponent = {
    props: { name: String, theme: String },
    render() { return renderIconByTheme(root.Vue.h, this.theme, this.name, true); }
  };

  /* Circular Iris View-Transition & Transition-Suppression Helper */
  let activeVT = null;
  function motionAllowed() {
    if (!root.document) return false;
    if (root.document.querySelector('#app.no-motion')) return false;
    if (root.matchMedia && root.matchMedia('(prefers-reduced-motion: reduce)').matches) return false;
    return true;
  }

  // Only the latest switch can release the transition guard. A skipped
  // transition may still receive its update callback after the next click.
  let revision = 0;
  function runThemeTransition(applyFn, ev) {
    const doc = root.document;
    if (!doc) return applyFn();
    const html = doc.documentElement;
    const id = ++revision;
    activeVT?.skipTransition?.();
    activeVT = null;
    html.setAttribute('data-vt-switching', '');
    const release = () => {
      if (revision !== id) return;
      activeVT = null;
      html.removeAttribute('data-vt-switching');
    };
    let applied = false;
    const commit = () => {
      if (applied || revision !== id) return;
      applied = true;
      return applyFn();
    };
    const instant = () => {
      try { commit(); } finally {
        if (doc.hidden || !root.requestAnimationFrame) release();
        else root.requestAnimationFrame(() => root.requestAnimationFrame(release));
      }
    };
    if (!ev || !doc.startViewTransition || !motionAllowed() || doc.visibilityState === 'hidden') return instant();
    const w = root.innerWidth || 1280, h = root.innerHeight || 800;
    let x = ev.clientX, y = ev.clientY;
    if (!x && !y && ev.currentTarget?.getBoundingClientRect) {
      const rect = ev.currentTarget.getBoundingClientRect();
      x = rect.left + rect.width / 2;
      y = rect.top + rect.height / 2;
    }
    if (!Number.isFinite(x) || !Number.isFinite(y)) { x = w - 56; y = 32; }
    const radius = Math.ceil(Math.hypot(Math.max(x, w - x), Math.max(y, h - y)));
    html.style.setProperty('--vt-x', Math.round(x) + 'px');
    html.style.setProperty('--vt-y', Math.round(y) + 'px');
    html.style.setProperty('--vt-r', radius + 'px');
    try {
      activeVT = doc.startViewTransition(commit);
      activeVT.ready?.catch(() => {}); // Skipping rejects ready, even for a valid update.
      activeVT.finished.then(release, release);
    } catch (err) {
      if (applied) { release(); throw err; }
      instant();
    }
  }

  // Decorative layers live inside the illustration only. CSS controls their
  // motion, so there is no full-screen canvas or permanent animation loop.
  const Scene = {
    props: { theme: String },
    render() {
      const h = root.Vue.h;
      return h('span', { class: 'theme-scene', 'aria-hidden': 'true', key: this.theme },
        [h('i'), h('i'), h('i')]);
    }
  };

  return { THEMES, normalizeStyle, getThemeMeta, renderSticker, renderIconByTheme, NavIconComponent, Scene, runThemeTransition };
});
