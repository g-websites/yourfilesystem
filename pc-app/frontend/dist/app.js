/* 只为你管理 · 桌面端（版本号由后端 appVersion 注入，界面不写死） */
(function () {
  'use strict';

  /* ---------------- icons ---------------- */
  const ICONS = {
    grid: '<rect x="3" y="3" width="7" height="7" rx="1.6"/><rect x="14" y="3" width="7" height="7" rx="1.6"/><rect x="3" y="14" width="7" height="7" rx="1.6"/><rect x="14" y="14" width="7" height="7" rx="1.6"/>',
    table: '<rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M3 9.5h18M9 9.5V20"/>',
    image: '<rect x="3" y="4" width="18" height="16" rx="2.5"/><circle cx="8.6" cy="9.6" r="1.5"/><path d="M21 15.5l-4.6-4.6L7 20"/>',
    video: '<rect x="3" y="5" width="18" height="14" rx="2.5"/><path d="M10 9.5l5 2.5-5 2.5z"/>',
    audio: '<path d="M9 17V6l10-2v11"/><circle cx="6.5" cy="17.5" r="2.5"/><circle cx="16.5" cy="15.5" r="2.5"/>',
    doc: '<path d="M6 3h7l5 5v13H6z"/><path d="M13 3v5h5"/><path d="M9 13h6M9 17h4"/>',
    other: '<path d="M6 3h7l5 5v13H6z"/><path d="M13 3v5h5"/>',
    cloud: '<path d="M7 18h9.5a3.5 3.5 0 0 0 .3-7 5.2 5.2 0 0 0-10-1.2A3.9 3.9 0 0 0 7 18z"/><path d="M12 11v6M9.5 13.5L12 11l2.5 2.5"/>',
    folder: '<path d="M3 7.5A2.5 2.5 0 0 1 5.5 5H9l2 2.2h7.5A2.5 2.5 0 0 1 21 9.7v7.8A2.5 2.5 0 0 1 18.5 20h-13A2.5 2.5 0 0 1 3 17.5z"/>',
    search: '<circle cx="11" cy="11" r="6.5"/><path d="M16 16l4.5 4.5"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    close: '<path d="M6 6l12 12M18 6L6 18"/>',
    check: '<path d="M5 12.5l4.5 4.5L19 7"/>',
    external: '<path d="M14 4h6v6"/><path d="M20 4l-8.5 8.5"/><path d="M19 14v4.5A1.5 1.5 0 0 1 17.5 20h-11A1.5 1.5 0 0 1 5 18.5v-11A1.5 1.5 0 0 1 6.5 6H11"/>',
    trash: '<path d="M4 7h16"/><path d="M9 7V5h6v2"/><path d="M6.5 7l.8 12.2A1.8 1.8 0 0 0 9.1 21h5.8a1.8 1.8 0 0 0 1.8-1.8L17.5 7"/><path d="M10 11v6M14 11v6"/>',
    refresh: '<path d="M20 12a8 8 0 1 1-2.4-5.7"/><path d="M20 4v4.5h-4.5"/>',
    more: '<circle cx="5" cy="12" r="1.3"/><circle cx="12" cy="12" r="1.3"/><circle cx="19" cy="12" r="1.3"/>',
    play: '<path d="M8 5l11 7-11 7z" fill="currentColor" stroke="none"/>',
    link: '<path d="M10 14a4 4 0 0 0 5.6 0l3-3a4 4 0 0 0-5.6-5.6l-1.4 1.4"/><path d="M14 10a4 4 0 0 0-5.6 0l-3 3A4 4 0 0 0 11 18.6l1.4-1.4"/>',
    qr: '<rect x="3" y="3" width="7" height="7" rx="1.2"/><rect x="14" y="3" width="7" height="7" rx="1.2"/><rect x="3" y="14" width="7" height="7" rx="1.2"/><path d="M14 14h3v3h-3zM18 18h3v3h-3z"/>',
    inbox: '<path d="M4 13l2.5-7h11L20 13"/><path d="M4 13v5a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-5h-5l-1.5 2h-3L9 13z"/>',
    pencil: '<path d="M4 20h4L20 8l-4-4L4 16z"/><path d="M14 6l4 4"/>',
    info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7.6v.1"/>',
    copy: '<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h8"/>',
    upload: '<path d="M12 17V5"/><path d="M7 10l5-5 5 5"/><path d="M4 19h16"/>',
    left: '<path d="M15 5l-7 7 7 7"/>',
    chev: '<path d="M9 6l6 6-6 6"/>',
    layers: '<path d="M12 3l8.5 4.5L12 12 3.5 7.5z"/><path d="M3.5 12.5L12 17l8.5-4.5"/><path d="M3.5 17L12 21.5 20.5 17"/>',
    subfolder: '<path d="M3 7.5A2.5 2.5 0 0 1 5.5 5H9l2 2.2h7.5A2.5 2.5 0 0 1 21 9.7v7.8A2.5 2.5 0 0 1 18.5 20h-13A2.5 2.5 0 0 1 3 17.5z"/><path d="M8.6 13.6h6.8"/>',
    sort: '<path d="M8 6v12M5 15l3 3 3-3"/><path d="M16 18V6M13 9l3-3 3 3"/>',
    gear: '<circle cx="12" cy="12" r="3.1"/><path d="M19.4 15a1.6 1.6 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.6 1.6 0 0 0-1.8-.3 1.6 1.6 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.6 1.6 0 0 0-1-1.5 1.6 1.6 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.6 1.6 0 0 0 .3-1.8 1.6 1.6 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.6 1.6 0 0 0 1.5-1 1.6 1.6 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.6 1.6 0 0 0 1.8.3H9a1.6 1.6 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.6 1.6 0 0 0 1 1.5 1.6 1.6 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.6 1.6 0 0 0-.3 1.8V9a1.6 1.6 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.6 1.6 0 0 0-1.5 1z"/>',
    phone: '<rect x="7" y="2.6" width="10" height="18.8" rx="2.4"/><path d="M10.6 18.4h2.8"/>',
    eye: '<path d="M2.5 12s3.6-6.5 9.5-6.5S21.5 12 21.5 12s-3.6 6.5-9.5 6.5S2.5 12 2.5 12z"/><circle cx="12" cy="12" r="2.8"/>',
    eyeOff: '<path d="M3 3l18 18"/><path d="M10.4 6.2A9.6 9.6 0 0 1 12 5.5c5.9 0 9.5 6.5 9.5 6.5a16.6 16.6 0 0 1-3.1 3.9"/><path d="M6.7 6.9C4.1 8.7 2.5 12 2.5 12s3.6 6.5 9.5 6.5c1.7 0 3.2-.5 4.5-1.3"/><path d="M9.9 9.9a3 3 0 0 0 4.2 4.2"/>',
    shield: '<path d="M12 3l7 3v5.5c0 4.4-2.9 8.1-7 9.5-4.1-1.4-7-5.1-7-9.5V6z"/><path d="M9 12l2.2 2.2L15 10.5"/>',
    plug: '<path d="M9 3v5M15 3v5"/><path d="M6 8h12v3.5a6 6 0 0 1-12 0z"/><path d="M12 17.5V21"/>',
    download: '<path d="M12 4v11"/><path d="M7.5 11.5L12 16l4.5-4.5"/><path d="M4 20h16"/>',
    heart: '<path d="M12 20s-7-4.4-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 10c0 5.6-7 10-7 10z"/>'
  };

  // 统一弹窗（设置与工具）的左侧垂直 tab：顺序固定
  const HUB_TABS = [
    { id: 'settings', label: '设置', icon: 'gear' },
    { id: 'license', label: '授权', icon: 'shield' },
    { id: 'mobile', label: '手机APP', icon: 'phone' },
    { id: 'plugins', label: '插件', icon: 'plug' },
    { id: 'download', label: '下载器', icon: 'download' },
    { id: 'junk', label: '垃圾清理', icon: 'trash' },
    { id: 'follow', label: '关注我', icon: 'heart' },
    { id: 'about', label: '关于', icon: 'info' }
  ];

  function icon(name, size, cls) {
    const body = ICONS[name] || ICONS.other;
    return '<svg class="' + (cls || '') + '" viewBox="0 0 24 24" width="' + (size || 18) + '" height="' + (size || 18) +
      '" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">' + body + '</svg>';
  }

  /* ---------------- helpers ---------------- */
  const el = (id) => document.getElementById(id);
  const esc = (s) => String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

  function fmtSize(n) {
    n = Number(n) || 0;
    if (n < 1024) return n + ' B';
    if (n < 1024 * 1024) return (n / 1024).toFixed(1) + ' KB';
    if (n < 1024 * 1024 * 1024) return (n / 1024 / 1024).toFixed(1) + ' MB';
    return (n / 1024 / 1024 / 1024).toFixed(2) + ' GB';
  }

  function pad(n) { return n < 10 ? '0' + n : '' + n; }

  function fmtDate(ts) {
    if (!ts) return '—';
    const d = new Date(ts * 1000);
    const now = new Date();
    if (d.toDateString() === now.toDateString()) return '今天 ' + pad(d.getHours()) + ':' + pad(d.getMinutes());
    if (d.getFullYear() === now.getFullYear()) return (d.getMonth() + 1) + '月' + d.getDate() + '日';
    return d.getFullYear() + '/' + pad(d.getMonth() + 1) + '/' + pad(d.getDate());
  }

  function fmtDateTime(ts) {
    if (!ts) return '—';
    const d = new Date(ts * 1000);
    return d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate()) + ' ' + pad(d.getHours()) + ':' + pad(d.getMinutes());
  }

  function fmtNum(n) { return (n || 0).toLocaleString('zh-CN'); }

  // 剩余时间：秒 → 「26 秒 / 3 分 12 秒 / 1 小时 5 分」
  function fmtEta(s) {
    s = Math.max(0, Math.round(Number(s) || 0));
    if (s < 60) return s + ' 秒';
    if (s < 3600) {
      const m = Math.floor(s / 60);
      const r = s % 60;
      return r ? m + ' 分 ' + r + ' 秒' : m + ' 分';
    }
    const h = Math.floor(s / 3600);
    const m = Math.round((s % 3600) / 60);
    return m ? h + ' 小时 ' + m + ' 分' : h + ' 小时';
  }

  const KIND_LABEL = { image: '图片', video: '视频', audio: '音频', doc: '文档', other: '其他' };

  /* ---------------- state ---------------- */
  const S = {
    boot: null,
    view: { scope: 'folders', id: 0 },
    // 在文件夹里往下钻到哪一层（相对根目录，如 "a/b"），以及这一层的子文件夹
    subPath: '',
    subs: [],
    kind: 'all',
    keyword: '',
    sort: 'mtime_desc',
    layout: localStorage.getItem('ofy-layout') || 'grid',
    files: [],
    total: 0,
    page: 0,
    pageSize: 60,
    loading: false,
    selection: new Set(),
    lastClickId: 0,
    renaming: false,
    detail: null,
    scanning: {},
    collapsed: new Set(),
    modal: null,
    pickCats: new Set(),
    up: { dirId: 0, timer: null, received: 0 },
    // 重复文件页：data = ListDuplicates 的返回；progress 只在比对哈希时显示
    dup: { data: null, loading: false, progress: '' }
  };

  /* ---------------- api ---------------- */
  function waitBackend() {
    return new Promise((resolve, reject) => {
      let tries = 0;
      const tick = () => {
        if (window.go && window.go.main && window.go.main.App) return resolve();
        if (++tries > 100) return reject(new Error('后端连接超时'));
        setTimeout(tick, 60);
      };
      tick();
    });
  }

  function api(name, ...args) {
    if (!window.go || !window.go.main || !window.go.main.App) {
      return Promise.reject(new Error('后端未就绪'));
    }
    // Wails 把 Go 的 error 以「字符串」reject 回来，调用处都在用 e.message，
    // 这里统一包成 Error，别让后端写好的中文提示丢掉、只剩一句「添加失败」。
    const wrap = (e) => {
      if (e instanceof Error) return e;
      if (typeof e === 'string') return new Error(e);
      if (e && typeof e.message === 'string') return new Error(e.message);
      return new Error(String(e));
    };
    try {
      return Promise.resolve(window.go.main.App[name](...args)).catch((e) => { throw wrap(e); });
    } catch (e) {
      return Promise.reject(wrap(e));
    }
  }

  /* ---------------- toast ---------------- */
  function toast(msg, type) {
    const box = el('toasts');
    if (!box) return;
    const t = document.createElement('div');
    t.className = 'toast ' + (type || '');
    const ic = type === 'err' ? 'info' : (type === 'ok' ? 'check' : 'info');
    t.innerHTML = '<span class="ti">' + icon(ic, 14) + '</span><span>' + esc(msg) + '</span>';
    box.appendChild(t);
    setTimeout(() => {
      t.style.opacity = '0';
      t.style.transform = 'translateY(4px)';
      t.style.transition = 'opacity .2s,transform .2s';
      setTimeout(() => t.remove(), 220);
    }, type === 'err' ? 4200 : 2600);
  }

  /* ---------------- boot ---------------- */
  // 页面禁止缩放：Ctrl+滚轮、触摸板 / 触屏捏合、Ctrl +/-/0 一律拦掉。
  // 界面是按 100% 排的，被缩放过一次就再也对不齐，还容易点到别的元素。
  function lockZoom() {
    const stop = (e) => { if (e.cancelable) e.preventDefault(); };
    // Ctrl / Cmd + 滚轮（触摸板捏合在 Chromium 里也是这条路）
    window.addEventListener('wheel', (e) => {
      if (e.ctrlKey || e.metaKey) stop(e);
    }, { passive: false });
    // 多指触摸 / 捏合
    window.addEventListener('touchmove', (e) => {
      if (e.touches && e.touches.length > 1) stop(e);
    }, { passive: false });
    window.addEventListener('touchstart', (e) => {
      if (e.touches && e.touches.length > 1) stop(e);
    }, { passive: false });
    // macOS 风格的捏合手势事件（万一命中）
    ['gesturestart', 'gesturechange', 'gestureend'].forEach((t) => {
      window.addEventListener(t, stop, { passive: false });
    });
    // Ctrl + 加号 / 减号 / 0
    window.addEventListener('keydown', (e) => {
      if (!(e.ctrlKey || e.metaKey)) return;
      if (e.key === '+' || e.key === '-' || e.key === '=' || e.key === '_' || e.key === '0') {
        stop(e);
      }
    }, { capture: true });
    // 双击放大（触屏）
    window.addEventListener('dblclick', (e) => {
      if (e.ctrlKey) stop(e);
    }, { passive: false });
  }

  lockZoom();

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', boot);
  } else {
    boot();
  }

  async function boot() {
    el('searchIcon').innerHTML = icon('search', 15);
    el('layoutGrid').innerHTML = icon('grid', 15);
    el('layoutTable').innerHTML = icon('table', 15);
    el('backBtn').innerHTML = icon('left', 15);
    el('uploadBtn').innerHTML = icon('qr', 14) + ' 扫码上传';
    bindEvents();
    try {
      await waitBackend();
      S.boot = await api('GetBootstrap');
    } catch (e) {
      el('content').innerHTML = '<div class="empty"><div class="ico">' + icon('info', 26) + '</div><h3>无法连接后台</h3><p>' +
        esc(e.message) + '</p></div>';
      return;
    }
    syncSettings();
    if (S.boot.settings && S.boot.settings.dataDirMsg) toast(S.boot.settings.dataDirMsg, 'err');
    applyLayout();
    renderSidebar();
    renderFilter();
    updateStorage();
    await loadView();
    listenEvents();
    updateStatus();
    applyHash();
    // 离线授权：未授权先弹一次授权页，之后每 1 分钟检查，仍未授权就再弹
    initLicenseWatch();
    // 启动时不再主动弹插件面板：mpv 缺了也能播（自动转系统播放器），
    // ffmpeg 缺了只影响视频封面和 HEIC/TIFF 照片，等真的用到时在对应位置提醒。
  }

  // 支持 #folders / #table / #grid 直接进入对应视图（便于分享与快速切换）
  function applyHash() {
    const h = (location.hash || '').replace('#', '').toLowerCase();
    if (h === 'home' || h === 'folders') setView('folders', 0);
    else if (h === 'table' || h === 'grid') {
      S.layout = h;
      localStorage.setItem('ofy-layout', h);
      applyLayout();
      renderContent();
    }
  }

  function listenEvents() {
    const rt = window.runtime;
    if (!rt || !rt.EventsOn) return;
    // 窗口左上角系统菜单里的「设置…」（由后端 sysmenu_windows.go 发出）
    // 自动弹授权窗口超过 30 次或未授权满 10 分钟后：授权页锁定，不能关闭，也不能打开其他弹窗
    rt.EventsOn('menu:openSettings', () => { if (!licenseLockActive()) settingsModal(); });
    rt.EventsOn('menu:openAbout', () => { if (!licenseLockActive()) aboutModal(); });
    rt.EventsOn('menu:openPlugins', () => { if (!licenseLockActive()) pluginsModal(); });
    rt.EventsOn('menu:openMobile', () => { if (!licenseLockActive()) mobileModal(); });
    rt.EventsOn('menu:openLicense', () => { licenseModal(); });
    rt.EventsOn('menu:openDownload', () => { if (!licenseLockActive()) downloadModal(); });
    rt.EventsOn('menu:openJunk', () => { if (!licenseLockActive()) junkModal(); });
    rt.EventsOn('menu:openFollow', () => { if (!licenseLockActive()) followModal('wechat'); });
    // 手机配对成功：提示连接成功，但不关闭连接页面——原地刷新配对码和已连接设备列表
    rt.EventsOn('mobile:paired', (d) => {
      S.mobileShowPair = false;
      S.mobileDevTab = 0; // 新配对的设备排在最前，自动切到它
      toast((d && d.message) || '手机连接成功', 'ok');
      if (modalIs('mobile')) mobileModal();
    });
    // 手机心跳（上线 / 定时轮询 / 退出）：弹窗开着时立刻刷新在线状态，不用等下一轮轮询
    rt.EventsOn('mobile:heartbeat', () => {
      if (modalIs('mobile')) refreshMobileLive();
    });
    // 兼容旧事件名：就算收到也统一打开合并后的「关注我」页
    rt.EventsOn('menu:openWechat', () => { if (!licenseLockActive()) followModal('wechat'); });
    rt.EventsOn('menu:openXhs', () => { if (!licenseLockActive()) followModal('xhs'); });
    rt.EventsOn('menu:openDouyin', () => { if (!licenseLockActive()) followModal('douyin'); });

    // 插件安装进度：直接写进插件面板里的进度条，不用整块重绘
    rt.EventsOn('plugin:progress', (d) => {
      if (!d || !d.id) return;
      const bar = document.getElementById('plg-' + d.id + '-bar');
      const msg = document.getElementById('plg-' + d.id + '-msg');
      if (bar) {
        const wrap = bar.closest('.plg-prog');
        if (wrap) wrap.classList.remove('hidden');
        const pct = Math.max(0, Math.min(100, Number(d.percent) || 0));
        bar.style.width = pct + '%';
      }
      if (msg) {
        const text = d.error ? d.error : ((d.phase || '') + (d.message ? ' · ' + d.message : ''));
        msg.textContent = text;
        msg.classList.toggle('err', !!d.error);
      }
    });
    rt.EventsOn('plugin:changed', () => {
      refreshPlugins();
      // mpv / ffmpeg 装好后，设置面板和预览按钮的可用状态也得跟着变
      refreshBootstrap();
    });

    // 下载任务进度：只更新那一条，别整块重画（会打断正在滚动的历史列表）
    rt.EventsOn('download:progress', (t) => {
      if (!t || !t.id) return;
      const st = dlState();
      const i = (st.history || []).findIndex((x) => x.id === t.id);
      if (i >= 0) st.history[i] = t; else st.history.unshift(t);
      if (!modalIs('download')) return;
      const row = document.querySelector('[data-dlid="' + t.id + '"]');
      if (row) row.outerHTML = dlItemHTML(t);
      else renderDlHistory();
    });

    // 垃圾清理的扫描 / 清理进度：只改顶部那根进度条，不动列表、不重画页面
    rt.EventsOn('junk:progress', (p) => {
      if (!p || !modalIs('junk') || !S.junk) return;
      if (!S.junk.busy) return; // 已经结束的进度事件直接忽略
      junkSetProg(p.action || S.junk.busy, p.done || 0, p.total || 0, p.name || '', p.bytes || 0, p.files || 0);
    });

    rt.EventsOn('thumbs:ready', (ids) => {
      if (!Array.isArray(ids)) return;
      ids.forEach((id) => {
        const f = S.files.find((x) => x.id === id);
        if (f) f.thumbStatus = 'ready';
        const ver = f ? f.mtime : Date.now();
        document.querySelectorAll('[data-thumb="' + id + '"]').forEach((box) => {
          let img = box.querySelector('img');
          if (!img) {
            img = document.createElement('img');
            img.dataset.fid = id;
            img.loading = 'lazy';
            img.onerror = function () { this.remove(); };
            box.insertBefore(img, box.firstChild);
          }
          img.src = '/thumb/' + id + '?v=' + ver;
          // 缩略图到了就把占位图标摘掉，避免两层叠着
          const ph = box.querySelector('.ph');
          if (ph) ph.remove();
        });
      });
    });

    rt.EventsOn('files:changed', () => scheduleReload());
    rt.EventsOn('dirs:changed', () => refreshBootstrap());
    rt.EventsOn('settings:changed', () => refreshBootstrap());

    // 重复文件：扫描/删除之后刷新角标；停留在重复页时重新拉一次清单
    rt.EventsOn('dups:changed', () => {
      refreshBootstrap();
      if (isDups()) loadDups();
    });
    rt.EventsOn('dups:progress', (p) => {
      if (!p || !isDups()) return;
      S.dup.progress = (p.phase === 'start')
        ? '正在比对大小相同的文件…'
        : ('正在比对 ' + fmtNum(p.done) + ' / ' + fmtNum(p.total) + ' 个候选文件…');
      const box = el('dupProg');
      if (box) box.textContent = S.dup.progress;
    });

    // 电脑端导入时撞上内容一模一样的文件：已自动跳过，提示一下
    rt.EventsOn('import:skipped', (p) => {
      if (!p || !p.count) return;
      toast('已跳过 ' + p.count + ' 个内容完全相同的文件（文件夹里已经有了）', 'ok');
    });

    rt.EventsOn('upload:received', (item) => {
      if (!item) return;
      if (S.boot) S.boot.stats.uploads = (S.boot.stats.uploads || 0) + 1;
      toast('收到手机文件：' + item.name + (S.up.dirId ? '（' + dirName(S.up.dirId) + '）' : ''), 'ok');
      if (S.up.dirId && item.dirId === S.up.dirId) {
        S.up.received += 1;
        const box = el('upRecv');
        if (box) box.textContent = '服务运行中 · 已接收 ' + fmtNum(S.up.received) + ' 个文件';
      }
      if (S.view.scope === 'dir' && (!item.dirId || item.dirId === S.view.id)) scheduleReload(500);
      if (S.view.scope === 'folders') refreshBootstrap();
      updateStatus();
    });

    rt.EventsOn('scan:start', (p) => {
      if (!p) return;
      S.scanning[p.dirId] = '准备建档…';
      startScanWatch();
      if (S.view.scope === 'folders') renderContent();
      updateStatus();
    });
    rt.EventsOn('scan:progress', (p) => {
      if (!p) return;
      S.scanning[p.dirId] = '已建档 ' + fmtNum(p.count) + ' 个文件';
      updateStatus();
    });
    rt.EventsOn('scan:done', (p) => {
      if (!p) return;
      delete S.scanning[p.dirId];
      const name = dirName(p.dirId);
      if (p.error) toast('「' + name + '」建档失败：' + p.error, 'err');
      else toast('「' + name + '」建档完成，共 ' + fmtNum(p.count) + ' 个文件', 'ok');
      refreshBootstrap();
      if (S.view.scope === 'dir' && S.view.id === p.dirId) loadFiles(true);
      updateStatus();
    });

    rt.EventsOn('app:fatal', (msg) => toast('初始化失败：' + msg, 'err'));
  }

  let reloadTimer = null;
  function scheduleReload(delay) {
    clearTimeout(reloadTimer);
    reloadTimer = setTimeout(() => {
      refreshBootstrap();
      if (isDups()) loadDups();
      else if (S.view.scope !== 'folders') loadFiles(true);
    }, delay || 700);
  }

  function dirName(id) {
    if (!S.boot) return '';
    const d = S.boot.dirs.find((x) => x.id === id);
    return d ? d.name : '文件夹';
  }

  /* ---------------- bootstrap refresh ---------------- */
  async function refreshBootstrap() {
    try {
      S.boot = await api('GetBootstrap');
      syncScanning();
      syncSettings();
      renderSidebar();
      renderFilter();
      updateStorage();
      updateStatus();
      if (S.view.scope === 'folders') renderContent();
    } catch (e) { /* ignore */ }
  }

  // 「正在建档」以**后端为准**。扫描只有几十毫秒（比如 51 个文件）时，
  // scan:done 事件可能比界面自己写「准备建档…」还早，界面就会永久停在建档态；
  // 这里每次拿 bootstrap 都按后端的 scanning 字段重算一遍，再留一个轮询兜底。
  function syncScanning() {
    if (!S.boot) return;
    const live = new Set();
    (S.boot.dirs || []).forEach((d) => { if (d.scanning) live.add(d.id); });
    live.forEach((id) => { if (!S.scanning[id]) S.scanning[id] = '正在建档…'; });
    Object.keys(S.scanning).forEach((k) => {
      if (!live.has(Number(k))) delete S.scanning[k];
    });
    if (live.size) startScanWatch();
  }

  let scanWatchTimer = null;
  function startScanWatch() {
    if (scanWatchTimer) return;
    scanWatchTimer = setInterval(async () => {
      const ids = Object.keys(S.scanning).map(Number);
      if (!ids.length) {
        clearInterval(scanWatchTimer);
        scanWatchTimer = null;
        return;
      }
      let changed = false;
      for (const id of ids) {
        let on = false;
        try { on = await api('GetScanState', id); } catch (e) { continue; }
        if (!on && S.scanning[id] !== undefined) {
          delete S.scanning[id];
          changed = true;
        }
      }
      if (!changed) return;
      await refreshBootstrap();
      updateStatus();
      if (S.view.scope === 'dir' && S.scanning[S.view.id] === undefined) loadFiles(true);
      else renderContent();
    }, 1500);
  }

  /* ---------------- sidebar ---------------- */
  function categoryChildren(parentID) {
    return S.boot.categories.filter((c) => (c.parentId || 0) === parentID);
  }

  // 顶层分类：parent 为 0，或上级已不存在（避免脏数据让分类"消失"）
  function rootCategories() {
    const ids = new Set(S.boot.categories.map((c) => c.id));
    return S.boot.categories.filter((c) => {
      const p = c.parentId || 0;
      return p === 0 || !ids.has(p);
    });
  }

  // 拼接 "父 / 子" 形式的完整路径，便于在抽屉里区分同名分类
  function catPathLabel(id) {
    const map = {};
    S.boot.categories.forEach((c) => { map[c.id] = c; });
    const parts = [];
    let cur = map[id];
    let guard = 0;
    while (cur && guard++ < 20) {
      parts.unshift(cur.name);
      cur = map[cur.parentId] || null;
    }
    return parts.join(' / ');
  }

  function treeNodeHTML(c, depth) {
    const kids = categoryChildren(c.id);
    const open = !S.collapsed.has(c.id);
    const active = S.view.scope === 'category' && S.view.id === c.id;
    const chev = '<button class="tree-chev' + (open ? ' open' : '') + (kids.length ? '' : ' empty') + '"' +
      ' data-act="toggle-branch" data-id="' + c.id + '" title="展开/收起" tabindex="-1">' + icon('chev', 11) + '</button>';
    const acts = '<span class="acts">' +
      (depth === 0 ? '<button data-act="new-subcategory" data-id="' + c.id + '" title="新建子分类">' + icon('plus', 12) + '</button>' : '') +
      '<button data-act="edit-category" data-id="' + c.id + '" title="重命名">' + icon('pencil', 12) + '</button>' +
      '<button data-act="remove-category" data-id="' + c.id + '" title="删除分类">' + icon('trash', 12) + '</button>' +
      '</span>';
    // 缩进和箭头都交给 CSS 按 --depth 算：箭头绝对定位不占位，
    // 所以同一层的图标永远在同一条竖线上（有没有子分类都一样）。
    // 分类不靠颜色区分：一级是文件夹，二级是带横线的子文件夹。
    let html = '<div class="nav-item cat-node ' + (depth > 0 ? 'sub ' : '') + (active ? 'active ' : '') + '"' +
      ' data-scope="category" data-id="' + c.id + '" data-depth="' + depth + '" style="--depth:' + depth + '">' +
      chev +
      '<span class="node-ico">' + icon(depth > 0 ? 'subfolder' : 'folder', depth > 0 ? 12 : 15) + '</span>' +
      '<span class="label" title="' + esc(catPathLabel(c.id)) + '">' + esc(c.name) + '</span>' +
      '<span class="count">' + fmtNum(c.count) + '</span>' + acts +
      '</div>';
    if (kids.length && open) {
      kids.forEach((k) => { html += treeNodeHTML(k, depth + 1); });
    }
    return html;
  }

  function renderSidebar() {
    if (!S.boot) return;
    const roots = rootCategories();
    let html = '<div class="nav-group"><div class="nav-group-title"><span>分类</span>' +
      '<span class="drag-hint">' + icon('plus', 9) + '松手加入分类</span>' +
      '<button class="mini" data-act="new-category" title="新建分类">' + icon('plus', 13) + '</button></div>';
    if (!roots.length) {
      html += '<div class="nav-item" style="color:#a6adbb;cursor:default;font-size:12px"><span class="label">还没有分类，点 + 新建</span></div>';
    }
    roots.forEach((c) => { html += treeNodeHTML(c, 0); });
    html += '</div>';
    el('nav').innerHTML = html;
  }

  function updateStorage() {
    if (!S.boot) return;
    const ver = S.boot.settings.version || '—';
    el('brandVer').textContent = 'v' + ver;
  }

  /* ---------------- filter bar ---------------- */
  function renderFilter() {
    const b = S.boot;
    const show = S.view.scope === 'dir' || S.view.scope === 'category' || S.view.scope === 'all';
    if (!show) { el('filterbar').innerHTML = ''; el('filterbar').style.display = 'none'; return; }
    const showN = S.view.scope === 'all';
    const kinds = [
      ['all', '全部', b.stats.total],
      ['image', '图片', b.stats.images],
      ['video', '视频', b.stats.videos],
      ['audio', '音频', b.stats.audios],
      ['doc', '文档', b.stats.docs],
      ['other', '其他', b.stats.others]
    ];
    let html = kinds.map(([k, label, n]) =>
      '<button class="chip-filter ' + (S.kind === k ? 'active' : '') + '" data-act="kind" data-kind="' + k + '">' +
      label + (showN ? '<span class="n">' + fmtNum(n) + '</span>' : '') + '</button>').join('');
    el('filterbar').innerHTML = html;
    el('filterbar').style.display = 'flex';
  }

  /* ---------------- layout ---------------- */
  function applyLayout() {
    document.querySelectorAll('#layoutToggle button').forEach((b) => {
      b.classList.toggle('active', b.dataset.layout === S.layout);
    });
  }

  /* ---------------- files load ---------------- */
  let loadSeq = 0;

  function isFolders() { return S.view.scope === 'folders'; }
  function isDups() { return S.view.scope === 'dups'; }

  async function loadView(reset) {
    if (!S.boot) return;
    if (isFolders()) {
      try { S.boot = await api('GetBootstrap'); } catch (e) { /* ignore */ }
      renderSidebar();
      updateStorage();
      renderContent();
      return;
    }
    if (isDups()) { await loadDups(); return; }
    await loadFiles(reset);
  }

  // 重复文件页：打开时才让后端给「大小撞车」的候选补算 MD5，
  // 没撞过大小的文件一律不读盘，几万个文件也不会因为进这个页面就卡住。
  async function loadDups() {
    if (!S.boot || !S.view.id) return;
    const dirId = S.view.id;
    S.dup.loading = true;
    S.dup.progress = '';
    S.dup.data = null;
    S.files = [];
    S.total = 0;
    S.selection.clear();
    renderContent(true);
    try {
      const res = await api('ListDuplicates', dirId);
      if (S.view.scope !== 'dups' || S.view.id !== dirId) return;
      S.dup.loading = false;
      S.dup.data = res;
      S.files = [];
      (res.groups || []).forEach((g) => (g.files || []).forEach((f) => S.files.push(f)));
      S.total = S.files.length;
      renderContent();
    } catch (e) {
      if (S.view.scope !== 'dups' || S.view.id !== dirId) return;
      S.dup.loading = false;
      S.dup.data = { groups: [], totalFiles: 0, redundant: 0, wastedBytes: 0, error: (e && e.message) || '比对失败' };
      toast('比对失败：' + ((e && e.message) || '未知原因'), 'err');
      renderContent();
    }
  }

  async function loadFiles(reset) {
    if (!S.boot) return;
    if (isFolders() || isDups()) return;
    const seq = ++loadSeq;
    const isDir = S.view.scope === 'dir';
    const dirId = S.view.id;
    const sub = S.subPath || '';
    if (reset) {
      S.page = 0;
      S.total = 0;
      S.files = [];
      S.selection.clear();
      S.loading = true;
      if (isDir) loadSubDirs(seq, dirId, sub);
      else S.subs = [];
      renderContent(true);
    }
    const q = {
      scope: S.view.scope,
      categoryId: S.view.scope === 'category' ? S.view.id : 0,
      dirId: isDir ? S.view.id : 0,
      subPath: isDir ? sub : '',
      kind: S.kind,
      keyword: S.keyword,
      sort: S.sort,
      page: reset ? 1 : S.page + 1,
      pageSize: S.pageSize,
      includeMissing: false
    };
    try {
      const res = await api('ListFiles', q);
      if (seq !== loadSeq) return;
      S.files = reset ? res.items : S.files.concat(res.items);
      S.total = res.total;
      S.page = res.page;
      S.loading = false;
      renderContent();
    } catch (e) {
      if (seq !== loadSeq) return;
      S.loading = false;
      toast('加载失败：' + e.message, 'err');
      renderContent();
    }
  }

  // 这一层有哪些子文件夹（直接读磁盘，空文件夹也列出来），用于一层一层往下钻
  async function loadSubDirs(seq, dirId, sub) {
    try {
      const list = await api('ListSubDirs', dirId, sub);
      if (seq !== loadSeq || S.view.scope !== 'dir' || S.view.id !== dirId || S.subPath !== sub) return;
      S.subs = Array.isArray(list) ? list : [];
      renderContent();
    } catch (e) {
      if (seq !== loadSeq) return;
      S.subs = [];
    }
  }

  function updateHeader() {
    const info = viewInfo();
    el('viewTitle').textContent = info.title;
    const sel = S.selection.size ? ' · 已选 ' + S.selection.size + ' 项' : '';
    el('viewSub').textContent = info.sub + sel;
    const folders = isFolders();
    const dups = isDups();
    const plain = folders || dups; // 这两个页面没有筛选/排序/布局
    el('sort').style.display = plain ? 'none' : '';
    el('layoutToggle').style.display = plain ? 'none' : '';
    el('search').parentNode.style.display = plain ? 'none' : '';
    el('backBtn').style.display = folders ? 'none' : 'flex';
    // 扫码上传总是落在文件夹根目录：钻到子文件夹里时不显示，避免传错地方
    el('uploadBtn').style.display = (S.view.scope === 'dir' && !S.subPath) ? 'inline-flex' : 'none';
    // 「重复文件」只出现在文件夹页；有重复时带个数字角标，没有就只是个入口
    const dupBtn = el('dupBtn');
    if (dupBtn) {
      const show = S.view.scope === 'dir';
      dupBtn.style.display = show ? 'inline-flex' : 'none';
      if (show) {
        const d = S.boot ? S.boot.dirs.find((x) => x.id === S.view.id) : null;
        const n = d ? d.dupFiles || 0 : 0;
        dupBtn.innerHTML = '重复文件' + (n > 0 ? '<span class="nb">' + fmtNum(n) + '</span>' : '');
        dupBtn.classList.toggle('has-dup', n > 0);
      }
    }
  }

  function viewInfo() {
    if (!S.boot) return { title: '…', sub: '' };
    const total = fmtNum(S.total);
    if (S.view.scope === 'folders') {
      const dirs = S.boot.dirs.length;
      const files = S.boot.stats.total;
      return {
        title: '文件夹',
        sub: dirs + ' 个文件夹 · 共 ' + fmtNum(files) + ' 个文件'
      };
    }
    if (S.view.scope === 'dups') {
      const d = S.boot.dirs.find((x) => x.id === S.view.id);
      const data = S.dup.data;
      let sub = '「' + (d ? d.name : '文件夹') + '」里内容完全相同的文件';
      if (data && data.groups) {
        sub = '「' + (data.dirName || (d ? d.name : '文件夹')) + '」· ' + fmtNum(data.groups.length) + ' 组重复 · 多余 ' +
          fmtNum(data.redundant) + ' 个 · 可释放 ' + fmtSize(data.wastedBytes);
      }
      return { title: '重复文件', sub: sub };
    }
    if (S.view.scope === 'category') {
      const c = S.boot.categories.find((x) => x.id === S.view.id);
      const kids = categoryChildren(S.view.id).length;
      return {
        title: c ? c.name : '分类',
        sub: '共 ' + total + ' 个文件' + (kids ? '（含 ' + kids + ' 个子分类）' : '')
      };
    }
    if (S.view.scope === 'dir') {
      const d = S.boot.dirs.find((x) => x.id === S.view.id);
      const parts = S.subPath ? S.subPath.split('/').filter(Boolean) : [];
      const title = parts.length ? parts[parts.length - 1] : (d ? d.name : '文件夹');
      let sub = '共 ' + total + ' 个文件';
      if (S.keyword) {
        sub = '在「' + (d ? d.name : '文件夹') + '」整个目录里搜索到 ' + total + ' 个文件';
      } else if (!parts.length) {
        sub += '（这一层 ' + total + ' 个' + (S.subs.length ? ' · ' + S.subs.length + ' 个子文件夹' : '') + '）';
      } else {
        sub += '（这一层）';
      }
      return { title: title, sub: sub + ' · ' + (d ? d.path : '') };
    }
    if (S.view.scope === 'all') return { title: '全部文件', sub: '共 ' + total + ' 个文件' };
    return { title: '只为你管理', sub: '' };
  }

  /* ---------------- render ---------------- */
  function renderContent(skeleton) {
    const c = el('content');
    const top = c.scrollTop;
    if (skeleton && isDups()) {
      c.innerHTML = '<div class="empty dup-loading"><div class="ico"><span class="spin big"></span></div>' +
        '<h3>正在比对重复文件</h3><p id="dupProg">只比对大小相同的文件，其余文件不会读盘，稍等一下…</p></div>';
    } else if (skeleton && !isFolders()) {
      c.innerHTML = '<div class="grid">' + Array.from({ length: 8 }).map(() =>
        '<div class="card"><div class="thumb skeleton"></div><div class="meta"><div class="skeleton" style="height:11px;width:72%;border-radius:4px"></div>' +
        '<div class="skeleton" style="height:9px;width:44%;border-radius:4px;margin-top:8px"></div></div></div>').join('') + '</div>';
    } else {
      c.innerHTML = buildContent();
      c.scrollTop = top;
    }
    updateHeader();
    updateStatus();
  }

  function buildContent() {
    if (isFolders()) return foldersHTML();
    if (isDups()) return dupsHTML();
    const isDir = S.view.scope === 'dir';
    // 文件列表上方：层级路径 + 这一层的子文件夹（有文件夹就先看文件夹）
    const head = isDir ? (subCrumbsHTML() + subDirsHTML()) : '';
    if (!S.files.length) {
      // 这一层没有文件但有子文件夹时，不要显示「这里是空的」
      if (showSubDirs()) return head;
      return head + emptyHTML();
    }
    let html = head;
    html += S.layout === 'grid' ? gridHTML(S.files) : tableHTML(S.files);
    if (S.files.length < S.total) {
      html += '<div class="more"><button class="btn" data-act="more">加载更多（还有 ' + fmtNum(S.total - S.files.length) + ' 个）</button></div>';
    }
    return html;
  }

  // 「文件夹名 / 子文件夹 / 孙子文件夹」，每一段都能点回去
  function subCrumbsHTML() {
    if (!S.subPath) return '';
    const d = S.boot ? S.boot.dirs.find((x) => x.id === S.view.id) : null;
    const parts = S.subPath.split('/').filter(Boolean);
    let acc = '';
    let html = '<div class="crumbs">' +
      '<button class="crumb" data-goto="sub" data-rel="" title="回到「' + esc(d ? d.name : '文件夹') + '」根目录">' +
      icon('folder', 12) + '<span>' + esc(d ? d.name : '文件夹') + '</span></button>';
    parts.forEach((p, i) => {
      acc = acc ? acc + '/' + p : p;
      html += '<span class="crumb-sep">' + icon('chev', 10) + '</span>';
      html += (i === parts.length - 1)
        ? '<span class="crumb cur">' + esc(p) + '</span>'
        : '<button class="crumb" data-goto="sub" data-rel="' + esc(acc) + '">' + esc(p) + '</button>';
    });
    return html + '</div>';
  }

  // 当前这一层的子文件夹：点一下就钻进去。
  // 正在搜索或按类型筛选时不显示，免得跟结果混在一起。
  function showSubDirs() {
    return S.view.scope === 'dir' && !!S.subs.length && !S.keyword && (!S.kind || S.kind === 'all');
  }

  function subDirsHTML() {
    if (!showSubDirs()) return '';
    return '<div class="sub-folders">' + S.subs.map((s) =>
      '<button class="sub-folder" data-goto="sub" data-rel="' + esc(s.rel) + '" title="' + esc(s.rel) + '">' +
        '<span class="sf-ico">' + icon('folder', 16) + '</span>' +
        '<span class="sf-name">' + esc(s.name) + '</span>' +
        '<span class="sf-count">' + (s.count ? fmtNum(s.count) + ' 个文件 · ' + fmtSize(s.totalSize || 0) : '空文件夹') + '</span>' +
      '</button>').join('') + '</div>';
  }

  // 钻进某个子文件夹（rel 为空 = 回到这个文件夹的根目录）
  function gotoSub(rel) {
    const next = rel || '';
    if (next === S.subPath) return;
    S.subPath = next;
    S.subs = [];
    S.selection.clear();
    S.kind = 'all';
    S.keyword = '';
    el('search').value = '';
    S.viewSwitchedAt = Date.now();
    renderFilter();
    loadFiles(true);
  }

  function thumbHTML(f, size) {
    const hasThumb = (f.kind === 'image' || f.kind === 'video') && f.thumbStatus === 'ready';
    // 还没生成缩略图时先放类型图标占位，生成好之后由 thumbs:ready 事件替换成图片
    const ph = hasThumb ? '' : '<div class="ph">' + icon(f.kind === 'doc' ? 'doc' : f.kind, size || 26) + '</div>';
    const img = hasThumb
      ? '<img data-fid="' + f.id + '" src="/thumb/' + f.id + '?v=' + f.mtime + '" loading="lazy" draggable="false" onerror="this.remove()">'
      : '';
    return ph + img;
  }

  function catChips(cats, max) {
    if (!cats || !cats.length) return '';
    const m = max || 2;
    const shown = cats.slice(0, m).map((c) =>
      '<span class="chip"><span class="node-ico">' + icon((c.parentId || 0) ? 'subfolder' : 'folder', 11) + '</span>' + esc(c.name) + '</span>').join('');
    const more = cats.length > m ? '<span class="chip more">+' + (cats.length - m) + '</span>' : '';
    return '<div class="chips">' + shown + more + '</div>';
  }

  function cardHTML(f) {
    const selected = S.selection.has(f.id);
    const isVideo = f.kind === 'video';
    return '<div class="card ' + (selected ? 'selected' : '') + '" data-id="' + f.id + '" draggable="true">' +
      '<div class="thumb" data-thumb="' + f.id + '">' +
        thumbHTML(f, 26) +
        (isVideo ? '<div class="play"><span>' + icon('play', 15) + '</span></div>' : '') +
        '<span class="badge">' + esc(f.ext || 'file') + '</span>' +
        (f.dup ? '<span class="badge dup" title="这个文件夹里还有 ' + (f.dupCount - 1) + ' 个内容完全相同的副本">重复 ' + f.dupCount + '</span>' : '') +
        (f.source === 'upload' ? '<span class="badge up">手机</span>' : '') +
        '<button class="check" data-act="select" title="选择">' + icon('check', 11) + '</button>' +
      '</div>' +
      '<div class="meta">' +
        '<div class="name" title="' + esc(f.name) + '">' + esc(f.name) + '</div>' +
        '<div class="sub"><span>' + fmtSize(f.size) + '</span><i>·</i><span>' + fmtDate(f.mtime) + '</span></div>' +
        catChips(f.categories, 2) +
      '</div>' +
      // 就地操作：鼠标移上去或选中时出现，不用先跑到底部批量条
      '<div class="card-acts">' +
        '<button data-act="file-cat" title="加入分类">' + icon('plus', 12) + '</button>' +
        '<button data-act="file-reveal" title="打开所在文件夹">' + icon('folder', 12) + '</button>' +
        '<button data-act="file-delete" title="删除文件（从磁盘永久删除）">' + icon('trash', 12) + '</button>' +
      '</div></div>';
  }

  function gridHTML(items) {
    return '<div class="grid">' + items.map(cardHTML).join('') + '</div>';
  }

  function tableHTML(items) {
    const allSelected = items.length > 0 && items.every((f) => S.selection.has(f.id));
    const rows = items.map((f) => {
      const selected = S.selection.has(f.id);
      const relDir = (f.relPath || '').includes('/') ? f.relPath.slice(0, f.relPath.lastIndexOf('/')) : '';
      const loc = f.source === 'upload' ? '手机上传' : ((f.dirName || '本地') + (relDir ? ' / ' + relDir : ''));
      return '<tr class="' + (selected ? 'selected' : '') + '" data-id="' + f.id + '" draggable="true">' +
        '<td class="col-check"><span class="check-box" data-act="select">' + icon('check', 10) + '</span></td>' +
        '<td><div class="fname"><div class="fthumb" data-thumb="' + f.id + '">' + thumbHTML(f, 16) + '</div>' +
          '<div style="min-width:0"><div class="t" title="' + esc(f.name) + '">' + esc(f.name) + '</div>' +
          '<div class="path" title="' + esc(f.absPath) + '">' + esc(loc) +
            (f.dup ? ' · <span class="chip dup" title="这个文件夹里还有 ' + (f.dupCount - 1) + ' 个内容完全相同的副本">重复 ' + f.dupCount + '</span>' : '') +
          '</div></div></div></td>' +
        '<td class="muted">' + (KIND_LABEL[f.kind] || '其他') + (f.ext ? ' · ' + esc(f.ext) : '') + '</td>' +
        '<td class="muted">' + fmtSize(f.size) + '</td>' +
        '<td class="muted">' + fmtDateTime(f.mtime) + '</td>' +
        '<td>' + (f.categories && f.categories.length
          ? f.categories.slice(0, 2).map((c) => '<span class="chip"><span class="node-ico">' + icon((c.parentId || 0) ? 'subfolder' : 'folder', 11) + '</span>' + esc(c.name) + '</span>').join(' ')
          : '<span class="muted">—</span>') + '</td>' +
        '<td><div class="row-actions">' +
          '<button data-act="file-cat" title="加入分类">' + icon('plus', 14) + '</button>' +
          '<button data-act="open" title="打开文件">' + icon('external', 14) + '</button>' +
          '<button data-act="reveal" title="打开所在文件夹">' + icon('folder', 14) + '</button>' +
          '<button data-act="delete" title="删除文件（从磁盘永久删除）">' + icon('trash', 14) + '</button>' +
        '</div></td></tr>';
    }).join('');
    return '<div class="tbl-card"><table class="tbl"><thead><tr>' +
      '<th class="col-check"><span class="check-box all' + (allSelected ? ' on' : '') + '" data-act="select-all-toggle" title="全选本页 / 取消全选">' +
        icon('check', 10) + '</span></th><th>名称</th><th style="width:110px">类型</th><th style="width:96px">大小</th>' +
      '<th style="width:146px">修改时间</th><th style="width:150px">分类</th><th style="width:126px"></th>' +
      '</tr></thead><tbody>' + rows + '</tbody></table></div>';
  }

  /* ---------------- duplicate files page ---------------- */
  function dupRowHTML(f) {
    return '<div class="dup-row" data-id="' + f.id + '">' +
      '<span class="dr-ico">' + icon(f.kind || 'file', 15) + '</span>' +
      '<div class="dr-main">' +
        '<div class="dr-name" title="' + esc(f.name) + '">' + esc(f.name) + '</div>' +
        '<div class="dr-path" title="' + esc(f.absPath) + '">' + esc(f.absPath) + '</div>' +
      '</div>' +
      '<span class="dr-size">' + fmtSize(f.size) + '</span>' +
      '<span class="dr-time">' + fmtDateTime(f.mtime) + '</span>' +
      '<button class="btn sm ghost" data-act="dup-reveal" data-id="' + f.id + '" title="在资源管理器中显示">' + icon('folder', 13) + '</button>' +
      '<button class="btn sm danger" data-act="dup-del" data-id="' + f.id + '">' + icon('trash', 12) + ' 删除</button>' +
    '</div>';
  }

  function dupGroupHTML(g) {
    const first = g.files[0];
    return '<section class="dup-group">' +
      '<div class="dg-head">' +
        '<span class="dg-ico">' + icon(g.kind || 'file', 17) + '</span>' +
        '<div class="dg-main">' +
          '<div class="dg-title" title="' + esc(first.name) + '">' + esc(first.name) + '</div>' +
          '<div class="dg-sub">' + fmtSize(g.size) + ' · 共 ' + g.files.length + ' 个副本 · MD5 ' + esc((g.md5 || '').slice(0, 10)) + '…</div>' +
        '</div>' +
        '<span class="dg-tip">留一份，删掉其余的</span>' +
      '</div>' +
      '<div class="dup-rows">' + g.files.map(dupRowHTML).join('') + '</div>' +
    '</section>';
  }

  function dupsHTML() {
    const data = S.dup.data;
    if (S.dup.loading || !data) {
      return '<div class="empty dup-loading"><div class="ico"><span class="spin big"></span></div>' +
        '<h3>正在比对重复文件</h3><p id="dupProg">' + esc(S.dup.progress || '只比对大小相同的文件，其余文件不会读盘，稍等一下…') + '</p></div>';
    }
    if (data.error) {
      return '<div class="empty"><div class="ico">' + icon('info', 26) + '</div><h3>比对没成功</h3><p>' + esc(data.error) + '</p>' +
        '<button class="btn" data-act="dup-rescan">' + icon('refresh', 13) + ' 重试</button></div>';
    }
    const head = '<div class="dup-sum">' +
      '<div class="ds-item"><b>' + fmtNum((data.groups || []).length) + '</b><span>组重复</span></div>' +
      '<div class="ds-item"><b>' + fmtNum(data.redundant) + '</b><span>多余副本</span></div>' +
      '<div class="ds-item"><b>' + fmtSize(data.wastedBytes) + '</b><span>可释放空间</span></div>' +
      '<span class="grow"></span>' +
      '<button class="btn sm" data-act="dup-rescan">' + icon('refresh', 13) + ' 重新比对</button>' +
      '</div>';
    if (!data.groups || !data.groups.length) {
      return head + '<div class="empty"><div class="ico">' + icon('check', 26) + '</div><h3>没有内容重复的文件</h3>' +
        '<p>这个文件夹里每个文件都是独一份的。新放进来的文件重新扫描后会自动再比一遍。</p></div>';
    }
    return head + '<div class="dup-groups">' + data.groups.map(dupGroupHTML).join('') + '</div>';
  }

  function emptyHTML() {
    let title = '这里还没有文件';
    let desc = '进入任意文件夹后，用手机扫码把文件传进来。';
    let actions = '';
    if (S.view.scope === 'dir') {
      const d = S.boot.dirs.find((x) => x.id === S.view.id);
      if (d && d.missing) {
        title = '文件夹已不可访问';
        desc = '「' + d.path + '」可能已被移动或删除，可以重新指定或取消管理。';
      } else if (S.scanning[S.view.id]) {
        title = '正在建档…';
        desc = '正在扫描文件夹中的文件，图片和视频的缩略图会在后台陆续生成。';
      } else if (S.kind !== 'all' || S.keyword) {
        title = '没有匹配的文件';
        desc = '换个关键词或切换类型试试。';
        actions = '<button class="btn" data-act="clear-filter">清除筛选条件</button>';
      } else {
        // 深层子文件夹里没有文件时，别让人以为可以「传到这里」（上传总是落在文件夹根目录）
        const inSub = !!S.subPath;
        title = inSub ? '这一层没有文件' : '这个文件夹还是空的';
        desc = inSub
          ? '文件可能在别的子文件夹里，点上面的路径可以逐层回去看。'
          : '用手机扫码上传，或把文件放进这个文件夹后重新扫描。';
        actions = inSub
          ? '<button class="btn" data-goto="sub" data-rel="">回到「' + esc((S.boot.dirs.find((x) => x.id === S.view.id) || {}).name || '文件夹') + '」根目录</button>'
          : ('<button class="btn primary" data-act="upload-dir" data-id="' + S.view.id + '">' + icon('qr', 13) + ' 手机扫码上传</button>' +
            '<button class="btn" data-act="rescan" data-id="' + S.view.id + '">' + icon('refresh', 13) + ' 重新扫描</button>');
      }
    } else if (S.view.scope === 'category') {
      title = '这个分类还是空的';
      desc = '在文件上勾选后点「加入分类」，就能把文件归到这个分类下。';
      actions = '<button class="btn" data-act="goto-folders">去看文件夹</button>';
    } else if (S.view.scope === 'all') {
      if (S.kind !== 'all' || S.keyword) {
        title = '没有匹配的文件';
        desc = '换个关键词或切换类型试试。';
        actions = '<button class="btn" data-act="clear-filter">清除筛选条件</button>';
      }
    }
    return '<div class="empty"><div class="ico">' + icon('inbox', 26) + '</div><h3>' + esc(title) + '</h3><p>' + esc(desc) + '</p>' + actions + '</div>';
  }

  /* ---------------- folders overview ---------------- */
  function folderCardHTML(d) {
    const scanning = !!S.scanning[d.id];
    const kindLabel = d.kind === 'created' ? '新建' : '接管';
    return '<div class="dir-card' + (d.missing ? ' dead' : '') + (scanning ? ' scanning' : '') + '" data-goto="dir" data-id="' + d.id + '">' +
      '<div class="dc-top">' +
        '<span class="dc-ico">' + icon(d.missing ? 'info' : 'folder', 17) + '</span>' +
        '<span class="dc-name" title="' + esc(d.name) + '">' + esc(d.name) + '</span>' +
        '<span class="dc-kind ' + (d.kind === 'created' ? 'created' : '') + '">' + kindLabel + '</span>' +
        (d.dupFiles > 0 ? '<span class="dc-dup" title="这个文件夹里有内容重复的文件，可以进去清理">有重复</span>' : '') +
        '<span class="dc-acts">' +
          '<button data-act="upload-dir" data-id="' + d.id + '" title="手机扫码上传到这个文件夹">' + icon('qr', 13) + '</button>' +
          '<button data-act="rescan-dir" data-id="' + d.id + '" title="重新扫描">' + icon('refresh', 13) + '</button>' +
          '<button data-act="remove-dir" data-id="' + d.id + '" title="取消管理">' + icon('trash', 13) + '</button>' +
        '</span>' +
      '</div>' +
      '<div class="dc-path" title="' + esc(d.path) + '">' + esc(d.path) + '</div>' +
      '<div class="dc-meta">' +
        (scanning ? '<span class="spin"></span> ' + esc(S.scanning[d.id] || '正在建档…')
          : (d.missing ? '<span class="warn">文件夹已不可访问</span>'
            : '<b>' + fmtNum(d.count) + '</b> 个文件' +
              (d.count ? '<i>·</i><b>' + fmtSize(d.totalSize) + '</b>' : ''))) +
      '</div>' +
    '</div>';
  }

  function foldersHTML() {
    const dirs = S.boot.dirs;
    if (!dirs.length) {
      // 还没管理任何本地目录：整块空白区居中，提示语在上、按钮在下
      return '<div class="home-cta">' +
        '<div class="hc-ico">' + icon('folder', 28) + '</div>' +
        '<p class="hc-tip">还没有管理本地目录，请点击下方按钮添加本地目录</p>' +
        '<button class="btn primary lg" data-act="new-dir">' + icon('plus', 15) + ' 管理本地目录</button>' +
      '</div>';
    }
    return '<div class="home">' +
      '<div class="home-bar"><button class="btn primary" data-act="new-dir">' + icon('plus', 13) + ' 管理本地目录</button></div>' +
      '<div class="dir-cards">' + dirs.map(folderCardHTML).join('') + '</div>' +
    '</div>';
  }

  /* ---------------- upload modal ---------------- */
  function stopUpPolling() {
    if (S.up.timer) { clearInterval(S.up.timer); S.up.timer = null; }
  }

  function uploadHintHTML(s) {
    if (!s.hint) return '';
    return '<div class="up-warn" id="upHint">' + icon('info', 14) + '<span>' + esc(s.hint) + '</span>' +
      '<button class="btn sm" data-mact="fix-firewall">放行防火墙</button></div>';
  }

  function uploadModalHTML(s) {
    const running = !!s.running;
    const qr = (running && s.qr)
      ? '<img src="' + s.qr + '" alt="手机扫码上传">'
      : '<div class="qr-empty">' + icon('qr', 34) + '<span>' + (s.error ? '服务未启动' : '正在启动…') + '</span></div>';
    const status = running
      ? ('服务运行中 · 已接收 ' + fmtNum(s.received) + ' 个文件')
      : (s.error ? ('服务未启动：' + s.error) : '正在启动上传服务…');
    return '<h3>手机扫码上传到「' + esc(s.target || '') + '」</h3>' +
      '<p class="desc">手机和电脑连同一个 Wi-Fi，扫码后从相册选照片、视频或文件，直接保存到这个文件夹里。</p>' +
      '<div class="up-modal">' +
        '<div class="qr-box">' + qr + '</div>' +
        '<div class="up-info">' +
          '<div class="path-box">' + esc(s.targetPath || '') + '</div>' +
          '<div class="status-line ' + (running ? '' : 'off') + '" id="upRecv">' + (running ? '<span class="pulse"></span>' : '') + esc(status) + '</div>' +
          '<div class="url-pill">' + icon('link', 13) + '<span>' + esc(s.url || '—') + '</span></div>' +
          uploadHintHTML(s) +
          '<div class="up-tips">' + icon('info', 13) + '<span>传输只在局域网内进行，不经过服务器；大文件请保持手机页面在前台。</span></div>' +
        '</div>' +
      '</div>' +
      '<div class="actions">' +
        (running ? '<button class="btn danger" data-mact="upload-stop">' + icon('close', 13) + ' 关闭上传服务</button>' : '') +
        '<button class="btn" data-mact="upload-refresh">' + icon('refresh', 13) + ' 刷新二维码</button>' +
        '<button class="btn" data-mact="upload-import">' + icon('upload', 13) + ' 从电脑添加</button>' +
        '<button class="btn" data-mact="upload-open">打开文件夹</button>' +
        '<span class="grow"></span>' +
        '<button class="btn primary" data-mact="close">完成</button>' +
      '</div>';
  }

  async function openUploadModal(dirID) {
    S.up.dirId = dirID;
    S.up.received = 0;
    try {
      const s = await api('StartUploadForDir', dirID);
      S.up.received = s.received || 0;
      S.modal = { type: 'upload', dirId: dirID };
      openModal(uploadModalHTML(s), 'wide');
      startUpPolling(dirID);
      // 服务是「点开才启动」的，状态栏得跟着刷新，才会出现「上传服务 已开启」这个可点关闭的入口
      refreshBootstrap();
    } catch (e) {
      toast(e.message || '二维码生成失败', 'err');
    }
  }

  function startUpPolling(dirID) {
    stopUpPolling();
    S.up.timer = setInterval(async () => {
      if (!S.modal || S.modal.type !== 'upload') { stopUpPolling(); return; }
      try {
        const s = await api('GetUploadSessionForDir', dirID);
        S.up.received = s.received || 0;
        const box = el('upRecv');
        if (box) box.innerHTML = (s.running ? '<span class="pulse"></span>' : '') +
          esc(s.running ? ('服务运行中 · 已接收 ' + fmtNum(s.received) + ' 个文件') : ('服务未启动：' + (s.error || '')));
        // 防火墙提示是后到的（服务起完才检测），这里补上或撤掉
        const old = el('upHint');
        if (s.hint && !old) {
          const info = box && box.parentElement;
          if (info) info.insertAdjacentHTML('beforeend', uploadHintHTML(s));
        } else if (!s.hint && old) {
          old.remove();
        }
      } catch (e) { /* ignore */ }
    }, 1600);
  }

  /* ---------------- view switching ---------------- */
  function setView(scope, id) {
    S.view = { scope: scope, id: id || 0 };
    S.subPath = '';
    S.subs = [];
    S.selection.clear();
    S.kind = 'all';
    S.keyword = '';
    el('search').value = '';
    // 双击文件夹进来的那一下，第二击会落到刚渲染出来的文件卡片上，
    // 顺手把文件选中、甚至把视频/音频拖进播放器。这里记个时间，短时间内忽略列表点击。
    S.viewSwitchedAt = Date.now();
    renderFilter();
    renderSidebar();
    loadView(true);
  }

  /* ---------------- selection ---------------- */
  // 只同步选中样式，不重建列表（保留滚动位置与已加载的缩略图）
  function renderSelection() {
    document.querySelectorAll('.card[data-id], .tbl tbody tr[data-id]').forEach((node) => {
      node.classList.toggle('selected', S.selection.has(Number(node.dataset.id)));
    });
  }

  // 选中变化后同步表头/标题栏（列表本身只切 class，操作按钮就在每张卡片/每一行上）
  function syncBulk() {
    const all = document.querySelector('.tbl thead .check-box.all');
    if (all) {
      const on = S.files.length > 0 && S.files.every((f) => S.selection.has(f.id));
      all.classList.toggle('on', on);
    }
    updateHeader();
  }

  function setSelection(ids) {
    S.selection.clear();
    (ids || []).forEach((id) => S.selection.add(id));
    renderSelection();
    syncBulk();
  }

  function toggleSelect(id) {
    if (S.selection.has(id)) S.selection.delete(id);
    else S.selection.add(id);
    S.lastClickId = id;
    renderSelection();
    syncBulk();
  }

  // 就地操作的作用目标：这个文件已在多选里，就对整批生效；否则只对它自己
  function targetsFor(id) {
    if (S.selection.has(id) && S.selection.size > 1) return Array.from(S.selection);
    return [id];
  }

  // Shift + 点击：选中上一次点击到这一次之间的所有文件
  function selectRange(id) {
    const ids = S.files.map((f) => f.id);
    const a = ids.indexOf(S.lastClickId);
    const b = ids.indexOf(id);
    if (a < 0 || b < 0) { setSelection([id]); S.lastClickId = id; return; }
    const from = Math.min(a, b);
    const to = Math.max(a, b);
    const next = new Set(ids.slice(from, to + 1));
    S.selection.forEach((x) => next.add(x));
    setSelection(Array.from(next));
  }

  /* ---------------- drag files onto category tree ---------------- */
  const DRAG_MIME = 'application/x-ofy-files';

  function dragNodesOf(target) {
    return target.closest('.card[data-id], .tbl tbody tr[data-id]');
  }

  // 拖一个文件时，若它已在多选集合里，就把整批一起带走
  function dragFileIDs(node) {
    const id = Number(node.dataset.id || 0);
    if (!id) return [];
    if (S.selection.has(id) && S.selection.size > 1) return Array.from(S.selection);
    return [id];
  }

  function clearDropHover() {
    document.querySelectorAll('.cat-node.drop-hover').forEach((n) => n.classList.remove('drop-hover'));
  }

  function endFileDrag() {
    S.dragIds = null;
    document.body.classList.remove('dragging-files');
    document.querySelectorAll('.dragging').forEach((n) => n.classList.remove('dragging'));
    clearDropHover();
  }

  function onDragStart(e) {
    const node = dragNodesOf(e.target);
    if (!node) return;
    // 勾选框、行内按钮上按下时不要启动拖拽
    if (e.target.closest('button, .check-box')) { e.preventDefault(); return; }
    const ids = dragFileIDs(node);
    if (!ids.length) { e.preventDefault(); return; }
    S.dragIds = ids;
    try {
      e.dataTransfer.setData(DRAG_MIME, JSON.stringify(ids));
      e.dataTransfer.setData('text/plain', ids.join(','));
    } catch (err) { /* 某些环境下拿不到 dataTransfer */ }
    e.dataTransfer.effectAllowed = 'copy';
    node.classList.add('dragging');
    document.body.classList.add('dragging-files');
  }

  function onDragOverTree(e) {
    const node = e.target.closest('.cat-node[data-scope="category"]');
    if (!node) return;
    // 必须阻止默认行为，浏览器才允许 drop
    e.preventDefault();
    e.dataTransfer.dropEffect = 'copy';
    if (!node.classList.contains('drop-hover')) {
      clearDropHover();
      node.classList.add('drop-hover');
    }
  }

  function onDragLeaveTree(e) {
    const node = e.target.closest('.cat-node[data-scope="category"]');
    if (!node) return;
    const to = e.relatedTarget;
    if (to && node.contains(to)) return;
    node.classList.remove('drop-hover');
  }

  async function dropOnCategory(node, e) {
    e.preventDefault();
    e.stopPropagation();
    const catID = Number(node.dataset.id || 0);
    let ids = S.dragIds;
    if (!ids || !ids.length) {
      try { ids = JSON.parse(e.dataTransfer.getData(DRAG_MIME) || '[]'); } catch (err) { ids = []; }
    }
    endFileDrag();
    ids = (ids || []).map(Number).filter((n) => n > 0);
    if (!catID || !ids.length || !S.boot) return;
    const cat = S.boot.categories.find((c) => c.id === catID);
    if (!cat) return;
    try {
      await api('AssignCategories', ids, [catID], 'add');
      toast('已加入「' + catPathLabel(catID) + '」' + (ids.length > 1 ? ' · ' + ids.length + ' 个文件' : ''), 'ok');
      S.selection.clear();
      await refreshBootstrap();
      if (S.view.scope !== 'folders') loadFiles(true);
    } catch (err) {
      toast(err.message || '加入分类失败', 'err');
    }
  }

  /* ---------------- 预览窗口（双击打开，方向键翻看） ---------------- */
  // 独立于详情抽屉：双击卡片/表格行打开一个大窗口，能最大化、能拖右下角改大小，
  // ←/→ 翻上一个下一个，F 铺满，Esc 关闭。文档统一走 /preview/<id> 的 iframe。
  const VKEY = 'ofy-viewer-size';
  const V = { ids: [], index: 0, max: false, open: false };

  function viewerSize() {
    try { return JSON.parse(localStorage.getItem(VKEY) || 'null'); } catch (e) { return null; }
  }

  function applyViewerSize() {
    const box = el('viewerBox');
    if (!box) return;
    if (V.max) { box.style.width = ''; box.style.height = ''; return; }
    const s = viewerSize();
    if (!s) { box.style.width = ''; box.style.height = ''; return; }
    box.style.width = Math.max(420, Math.min(s.w, window.innerWidth - 16)) + 'px';
    box.style.height = Math.max(320, Math.min(s.h, window.innerHeight - 16)) + 'px';
  }

  function setViewerMax(on) {
    V.max = !!on;
    el('viewer').classList.toggle('is-max', V.max);
    const b = el('viewerMax');
    if (b) {
      b.textContent = V.max ? '⤡' : '⛶';
      b.title = V.max ? '还原（也可以双击标题栏、按 F）' : '铺满窗口（也可以双击标题栏、按 F）';
    }
    applyViewerSize();
  }

  // 双击 = 第二次单击（打开）+ dblclick（再打开一次），这里挡掉 400ms 内的重复调用，
  // 不然视频会被要求起播两次
  let viewerOpenedId = 0, viewerOpenedAt = 0;

  // 能在这里预览的类型：图片、文档、音频、视频
  const VIEWABLE = { image: 1, doc: 1, audio: 1, video: 1 };

  function openViewer(id) {
    const nid = Number(id);
    if (V.open && viewerOpenedId === nid && Date.now() - viewerOpenedAt < 400) return;
    viewerOpenedId = nid;
    viewerOpenedAt = Date.now();
    const hit = S.files.find((f) => f.id === nid);
    // 音频、视频不弹中间页：双击直接起内置播放器窗口
    if (hit && !hit.missing && (hit.kind === 'video' || hit.kind === 'audio') && playInPlayer(hit)) {
      if (V.open) closeViewer();
      return;
    }
    // 预览不了的类型（压缩包、exe、其他杂项）：直接交给系统打开，
    // 没关联程序时 Windows 会弹「你要如何打开这个文件？」让你挑应用
    if (hit && !hit.missing && !VIEWABLE[hit.kind]) {
      openOrReveal('OpenFile', nid, '已交给系统打开');
      if (V.open) closeViewer();
      return;
    }
    const ids = S.files.map((f) => f.id);
    if (!ids.length) return;
    let idx = ids.indexOf(nid);
    if (idx < 0) idx = 0;
    V.ids = ids;
    V.index = idx;
    V.open = true;
    el('viewer').classList.add('open');
    document.body.classList.add('viewer-open');
    setViewerMax(V.max);
    showViewerAt(idx);
  }

  function closeViewer() {
    if (!V.open) return;
    V.open = false;
    el('viewer').classList.remove('open');
    document.body.classList.remove('viewer-open');
    el('viewerStage').innerHTML = '';
  }

  // 音频、视频统一交给 PlayVideo：有 mpv 插件就用 mpv 播，没有就后端直接转给系统播放器。
  // 前端不再判断「有没有 mpv」，也不再让用户点第二次——调下去就一定播。
  function playInPlayer(f) {
    if (!f || f.missing) return false;
    api('PlayVideo', f.id).then((by) => markPlayerKind(by)).catch((e) => toast((e && e.message) || '播放器启动失败', 'err'));
    return true;
  }

  // 后端告诉我们是哪个播放器在放（"mpv" / "system"），把占位文案换成实话，
  // 免得明明是系统播放器、界面上却写着「内置 mpv」。
  function markPlayerKind(by) {
    if (by !== 'system') return;
    const box = document.querySelector('.vplay');
    if (!box) return;
    const title = box.querySelector('.vbig-title, .pb-title');
    const desc = box.querySelector('.vbig-desc, .pb-desc');
    if (title) title.textContent = '已用系统自带播放器打开';
    if (desc) desc.textContent = '这台电脑没装 mpv 插件，已交给系统默认播放器。想用内置播放器可以到「插件」里装一个，格式兼容性更好。';
  }

  // 视频预览不再让用户点第二次：一打开预览就起播（有 mpv 用 mpv，没有用系统播放器）。
  // 去重放在后端：同一个文件还在播就直接返回，不会开第二个窗口；窗口被用户关掉后再打开会重新起播。
  function autoplayVideo(f) {
    if (!f || f.kind !== 'video') return;
    playInPlayer(f);
  }

  // 播放器启动后的预览占位：告诉用户片子已经在独立窗口里放了
  function videoPlayingHTML(f, big) {
    const act = big ? 'data-vact="play-mpv"' : 'data-act="play-mpv"';
    return '<div class="' + (big ? 'vbig' : 'preview-big') + ' vplay">' +
      '<div class="' + (big ? 'vbig-ico' : 'pb-ico') + '">' + icon('play', big ? 26 : 24) + '</div>' +
      '<div class="' + (big ? 'vbig-title' : 'pb-title') + '">正在播放器里播放</div>' +
      '<div class="' + (big ? 'vbig-desc' : 'pb-desc') + '">' + esc((f.ext || 'VIDEO').toUpperCase()) + ' · ' + fmtSize(f.size) +
        ' · 播放窗口是独立的一个，可以拖动、最大化，空格暂停。</div>' +
      '<button class="btn' + (big ? '' : ' sm') + '" ' + act + '>' + icon('play', 12) + ' 重新打开播放器</button>' +
      '</div>';
  }

  function viewerStageHTML(f) {
    const limit = PREVIEW_LIMIT[f.kind] || 0;
    if (f.missing) {
      return '<div class="vbig"><div class="vbig-ico">' + icon('other', 26) + '</div>' +
        '<div class="vbig-title">磁盘上找不到这个文件</div>' +
        '<div class="vbig-desc">它可能已被移动、改名或删除，可以重新扫描所在文件夹。</div></div>';
    }
    if (f.kind === 'doc') {
      // 超过上限不解析，避免把内存吃穿
      if (f.size > DOC_LIMIT) {
        return '<div class="vbig"><div class="vbig-ico">' + icon('doc', 26) + '</div>' +
          '<div class="vbig-title">文档 ' + fmtSize(f.size) + '，已跳过内嵌预览</div>' +
          '<div class="vbig-desc">这么大的文档交给网页渲染会占满内存，用系统里的 Office / WPS / PDF 阅读器打开更合适。</div>' +
          '<button class="btn primary" data-vact="open-file">' + icon('external', 13) + ' 用系统程序打开</button></div>';
      }
      return '<iframe class="viewer-frame" src="/preview/' + f.id + '?v=' + (f.mtime || 0) + '#view=FitH" title="' + esc(f.name) + '"></iframe>';
    }
    if (limit && f.size > limit && f.kind !== 'video') {
      const playable = f.kind === 'audio';
      const what = f.kind === 'audio' ? '音频' : '图片';
      return '<div class="vbig"><div class="vbig-ico">' + icon(playable ? 'play' : 'image', 26) + '</div>' +
        '<div class="vbig-title">' + what + ' ' + fmtSize(f.size) + '，已跳过网页内嵌</div>' +
        '<div class="vbig-desc">' + (playable
          ? '交给播放器窗口播放，大文件也能直接放，不占网页内存。'
          : '这么大的图片交给网页解码会占满内存，容易把程序卡住。') + '</div>' +
        (playable
          ? '<button class="btn primary" data-vact="play-mpv">' + icon('play', 13) + ' 用播放器播放</button>'
          : '<button class="btn primary" data-vact="open-file">' + icon('external', 13) + ' 用系统看图程序打开</button>') +
        '</div>';
    }
    if (f.kind === 'image') {
      return '<img class="viewer-img" src="/view/' + f.id + '?v=' + (f.mtime || 0) + '" alt="' + esc(f.name) + '">';
    }
    if (f.kind === 'video') {
      // 直接起播：有 mpv 用 mpv，没有就后端转系统播放器，总之不用用户再点一次
      return videoPlayingHTML(f, true);
    }
    if (f.kind === 'audio') {
      return '<div class="viewer-audio"><div class="va-icon">' + icon('audio', 28) + '</div>' +
        '<div class="va-name">' + esc(f.name) + '</div>' +
        '<audio src="/media/' + f.id + '" controls preload="metadata"></audio>' +
        '<div class="va-sub">' + esc((f.ext || '').toUpperCase()) + ' · ' + fmtSize(f.size) + '</div></div>';
    }
    return '<div class="vbig"><div class="vbig-ico">' + icon('other', 26) + '</div>' +
      '<div class="vbig-title">这个类型不能在这里预览</div>' +
      '<div class="vbig-desc">文件已经建档在磁盘上，可以用对应软件打开。</div>' +
      '<button class="btn primary" data-vact="open-file">' + icon('external', 13) + ' 打开文件</button></div>';
  }

  function showViewerAt(i) {
    const n = V.ids.length;
    if (!n) return;
    V.index = ((i % n) + n) % n;
    const f = S.files.find((x) => x.id === V.ids[V.index]);
    if (!f) return;
    el('viewerTitle').textContent = f.name;
    el('viewerTitle').title = f.absPath || f.name;
    const stage = el('viewerStage');
    stage.className = 'viewer-stage';
    stage.innerHTML = viewerStageHTML(f);
    const loc = f.dirName || (f.source === 'upload' ? '手机上传' : '本地目录');
    el('viewerMeta').textContent = [KIND_LABEL[f.kind] || '其他', (f.ext || '').toUpperCase(),
      fmtSize(f.size), fmtDateTime(f.mtime), loc].filter(Boolean).join('　·　');
    const foot = el('viewer').querySelector('.viewer-foot');
    if (foot) {
      const pm = foot.querySelector('[data-vact="play-mpv"]');
      // 视频已经自动起播，底部不再摆「内置播放器」按钮；音频仍留着
      if (pm) pm.style.display = f.kind === 'audio' ? '' : 'none';
    }
    const single = n <= 1;
    el('viewerPrev').disabled = single;
    el('viewerNext').disabled = single;
    // 视频：打开即起播（mpv 优先，没有就系统播放器），用户不用再点任何按钮
    autoplayVideo(f);
    // 图片走 /view：HEIC/TIFF 由后端用 ffmpeg 转成 JPEG。真解不了（没装 ffmpeg）时给一条明确的话，
    // 不要让用户对着一片空白猜。
    const vimg = stage.querySelector('img.viewer-img');
    if (vimg) {
      const fail = () => {
        stage.innerHTML = '<div class="vbig"><div class="vbig-ico">' + icon('image', 26) + '</div>' +
          '<div class="vbig-title">这张照片需要 ffmpeg 才能解码</div>' +
          '<div class="vbig-desc">' + esc((f.ext || '').toUpperCase()) + ' 格式电脑自带的解码器不支持，装一个 ffmpeg（或在设置里指定 ffmpeg 路径）就能在这里看；也可以直接用系统看图程序打开。</div>' +
          (ffmpegMissing() ? '<button class="btn primary" data-plugins="1">' + icon('cloud', 13) + ' 安装 ffmpeg</button>' : '') +
          '<button class="btn' + (ffmpegMissing() ? '' : ' primary') + '" data-vact="open-file">' + icon('external', 13) + ' 用系统看图程序打开</button></div>';
      };
      if (vimg.complete && vimg.naturalWidth === 0) fail();
      vimg.addEventListener('error', fail);
    }
  }

  // 网页预览视频：点了才挂 video，放不出来自动引导到内置播放器
  function viewerMountVideo(f) {
    const stage = el('viewerStage');
    if (!stage) return;
    stage.innerHTML = '<video class="viewer-video" src="/media/' + f.id + '" controls autoplay preload="metadata" poster="/thumb/' + f.id + '?v=' + f.mtime + '"></video>';
    const v = stage.querySelector('video');
    if (!v) return;
    v.addEventListener('error', () => {
      stage.innerHTML = '<div class="vbig"><div class="vbig-ico">' + icon('play', 26) + '</div>' +
        '<div class="vbig-title">这个格式网页播放器放不了</div>' +
        '<div class="vbig-desc">' + esc((f.ext || '').toUpperCase() || '该格式') + ' 编码（如 HEVC / AV1）内嵌播放器不支持，交给播放器窗口就能放。</div>' +
        '<button class="btn primary" data-vact="play-mpv">' + icon('play', 13) + ' 用播放器播放</button></div>';
    });
  }

  /* ---------------- 右键菜单 ---------------- */
  function showMenu(x, y, entries) {
    if (licenseLockActive()) return;
    const menu = el('ctxMenu');
    menu.innerHTML = '';
    entries.forEach((e) => {
      if (e === '-') { menu.appendChild(Object.assign(document.createElement('div'), { className: 'sep' })); return; }
      const b = document.createElement('button');
      if (e.danger) b.className = 'danger';
      b.textContent = e.label;
      b.addEventListener('click', () => { hideMenu(); e.action(); });
      menu.appendChild(b);
    });
    menu.classList.remove('hidden');
    const w = menu.offsetWidth;
    const h = menu.offsetHeight;
    menu.style.left = Math.min(x, window.innerWidth - w - 8) + 'px';
    menu.style.top = Math.min(y, window.innerHeight - h - 8) + 'px';
  }

  function hideMenu() {
    const m = el('ctxMenu');
    if (m) m.classList.add('hidden');
  }

  // 软件级菜单：和窗口左上角那个原生下拉菜单保持一模一样（顺序、分隔线都对齐），
  // 侧栏空白、内容区空白右键都出这一套；右键菜单不显示省略号（「…」）
  function showAppMenu(x, y) {
    showMenu(x, y, [
      { label: '设置', action: () => settingsModal() },
      { label: '授权', action: () => licenseModal() },
      { label: '手机APP', action: () => mobileModal() },
      { label: '插件', action: () => pluginsModal() },
      { label: '下载器', action: () => downloadModal() },
      { label: '垃圾清理', action: () => junkModal() },
      { label: '关于', action: () => aboutModal() },
      { label: '关注我', action: () => followModal('wechat') },
      '-',
      { label: '还原', action: () => windowCmd('restore') },
      { label: '移动', action: () => windowCmd('move') },
      { label: '大小', action: () => windowCmd('size') },
      { label: '最小化', action: () => windowCmd('minimize') },
      { label: '最大化', action: () => windowCmd('maximize') },
      '-',
      { label: '关闭　Alt+F4', action: () => windowCmd('close') }
    ]);
  }

  function windowCmd(action) {
    api('WindowCommand', action).catch((e) => toast((e && e.message) ? e.message : '窗口操作失败', 'err'));
  }

  // 删除 = 真删除：档案和磁盘上的文件一起删掉，不留在回收站。
  function confirmRemove(ids) {
    const one = ids.length === 1;
    const f = S.files.find((x) => x.id === ids[0]) ||
      (S.detail && S.detail.id === ids[0] ? S.detail : {}) || {};
    // 标题里带文件名（confirmModal 会对 title 做转义，这里给原始文本即可）
    const title = one
      ? '是否确认删除“' + (f.name || '该文件') + '”文件？'
      : '是否确认删除这 ' + ids.length + ' 个文件？';
    const what = one ? '该文件' : '这些文件';
    confirmModal({
      title,
      desc: '执行此操作后，' + what + '将会从磁盘上永久删除，无法恢复，请三思而后行？',
      action: one ? 'delete-one' : 'delete-batch',
      id: ids[0],
      ids,
      okText: '永久删除',
      danger: true
    });
  }

  function openFileMenu(f, x, y) {
    const ids = targetsFor(f.id);
    const more = ids.length > 1;
    showMenu(x, y, [
      { label: '预览', action: () => openViewer(f.id) },
      '-',
      { label: more ? '重命名（仅第一个）' : '重命名　F2', action: () => beginRename(f) },
      { label: '属性', action: () => showProps(f) },
      { label: more ? '把 ' + ids.length + ' 个文件加入分类' : '加入分类', action: () => pickCategoryModal(ids) },
      '-',
      { label: '打开文件', action: () => openOrReveal('OpenFile', f.id, '已用默认程序打开') },
      { label: more ? '打开方式（仅第一个）' : '打开方式', action: () => openOrReveal('OpenFileWith', f.id, '已打开「打开方式」窗口') },
      { label: '打开所在文件夹', action: () => openOrReveal('RevealFile', f.id, '已在资源管理器中打开所在文件夹') },
      '-',
      { label: '下载器', action: () => downloadModal() },
      '-',
      { label: more ? '删除这 ' + ids.length + ' 个文件' : '删除文件', danger: true, action: () => confirmRemove(ids) }
    ]);
  }

  function openCatContext(c, x, y) {
    showMenu(x, y, [
      { label: '新建子分类', action: () => categoryModal(null, c) },
      { label: '重命名分类', action: () => categoryModal(c, null) },
      '-',
      { label: '下载器', action: () => downloadModal() },
      '-',
      { label: '删除分类', danger: true, action: () => confirmModal({
        title: '删除分类「' + c.name + '」？',
        desc: '分类里的文件不会被删除，只是不再打这个标签；子分类会上移到上一级。',
        action: 'remove-category',
        id: c.id,
        okText: '删除分类',
        danger: true
      }) }
    ]);
  }

  // 文件夹卡片右键：这套菜单只针对「受管的那个文件夹」本身
  function openDirMenu(d, x, y) {
    showMenu(x, y, [
      { label: '打开', action: () => setView('dir', d.id) },
      { label: '手机扫码上传', action: () => openUploadModal(d.id) },
      { label: '下载到该文件夹', action: () => downloadModal(d.id, '') },
      '-',
      { label: '重命名', action: () => dirRenameModal(d) },
      { label: '重新扫描', action: () => rescanManagedDir(d.id) },
      { label: '打开所在位置', action: () => openOrReveal('OpenDir', d.id, '已在资源管理器中打开') },
      '-',
      { label: '取消管理', danger: true, action: () => confirmDirRemove(d.id) }
    ]);
  }

  async function rescanManagedDir(id) {
    try {
      await api('RescanDir', Number(id));
      // 扫描可能几十毫秒就结束，别硬写「准备建档」；统一按后端状态刷新，再由轮询兜底
      await refreshBootstrap();
      renderContent();
      toast('已开始重新扫描文件夹', 'ok');
    } catch (e) { toast(e.message || '扫描失败', 'err'); }
  }

  function dirRenameModal(d) {
    S.modal = { type: 'dir-rename', id: d.id };
    openModal(
      '<h3>重命名文件夹</h3>' +
      '<p class="desc">改的是这个文件夹在软件里显示的名字，<b>磁盘上的目录名不动</b>。真要改磁盘目录名，用「打开所在位置」去改，改完重新扫描即可。</p>' +
      '<input id="dirNewName" type="text" maxlength="80" value="' + esc(d.name) + '">' +
      '<div class="actions"><button class="btn" data-mact="close">取消</button>' +
      '<button class="btn primary" data-mact="save-dir-name">保存</button></div>'
    );
    const input = el('dirNewName');
    if (input) {
      input.focus();
      input.select();
      input.addEventListener('keydown', (e) => {
        if (e.key === 'Enter') {
          e.preventDefault();
          const btn = document.querySelector('[data-mact="save-dir-name"]');
          if (btn) btn.click();
        }
      });
    }
  }

  /* ---------------- 就地重命名 ---------------- */
  function beginRename(f) {
    if (!f) return;
    const node = S.layout === 'grid'
      ? document.querySelector('.card[data-id="' + f.id + '"] .name')
      : document.querySelector('.tbl tbody tr[data-id="' + f.id + '"] .fname .t');
    if (!node) { toast('这个位置不能改名，先切到文件列表', 'err'); return; }
    const input = document.createElement('input');
    input.className = 'inline-input';
    input.value = f.name;
    input.draggable = false;
    node.replaceWith(input);
    const host = input.closest('.card, tr');
    if (host) host.setAttribute('draggable', 'false');
    S.renaming = true;
    input.focus();
    const extLen = f.ext ? f.ext.length + 1 : 0;
    const cut = Math.max(1, f.name.length - extLen);
    try { input.setSelectionRange(0, cut); } catch (e) { /* ignore */ }
    let done = false;
    const finish = async (commit) => {
      if (done) return;
      done = true;
      S.renaming = false;
      if (host) host.setAttribute('draggable', 'true');
      const v = input.value.trim();
      if (!commit || !v || v === f.name) { renderContent(); return; }
      try {
        await api('RenameFile', f.id, v);
        await loadFiles(true);
        refreshBootstrap();
        toast('已重命名为「' + v + '」', 'ok');
      } catch (e) {
        toast((e && e.message) ? e.message : '重命名失败', 'err');
        renderContent();
      }
    };
    input.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') { e.preventDefault(); finish(true); }
      if (e.key === 'Escape') { e.preventDefault(); finish(false); }
    });
    input.addEventListener('blur', () => finish(true));
    input.addEventListener('click', (e) => e.stopPropagation());
    input.addEventListener('dblclick', (e) => e.stopPropagation());
    input.addEventListener('mousedown', (e) => e.stopPropagation());
    input.addEventListener('dragstart', (e) => { e.preventDefault(); e.stopPropagation(); });
  }

  /* ---------------- 属性 ---------------- */
  function showProps(f) {
    const ext = (f.ext || '').toUpperCase();
    const rows = [
      ['名称', f.name],
      ['类型', (KIND_LABEL[f.kind] || '其他') + (ext ? '（' + ext + '）' : '')],
      ['大小', fmtSize(f.size) + '（' + fmtNum(f.size) + ' 字节）'],
      ['所属文件夹', f.dirName || (f.source === 'upload' ? '手机上传' : '本地目录')],
      ['分类', (f.categories && f.categories.length) ? f.categories.map((c) => c.name).join('、') : '—'],
      ['修改时间', fmtDateTime(f.mtime)],
      ['归档时间', fmtDateTime(f.createdAt)],
      ['完整路径', f.absPath]
    ];
    openModal(
      '<div class="mhead"><h3>属性</h3><button class="close" data-mact="close">' + icon('close', 16) + '</button></div>' +
      '<div class="mbody"><dl class="props">' + rows.map(([k, v]) =>
        '<dt>' + esc(k) + '</dt><dd title="' + esc(v) + '">' + esc(v || '—') + '</dd>').join('') + '</dl></div>' +
      '<div class="mfoot"><button class="btn" data-mact="props-reveal" data-id="' + f.id + '">' + icon('folder', 13) + ' 所在文件夹</button>' +
      '<span class="grow"></span><button class="btn primary" data-mact="close">关闭</button></div>',
      'w520'
    );
  }

  /* ---------------- detail drawer ---------------- */
  // 抽屉刚打开的这一小段时间里不要响应"点遮罩关闭"：
  // 打开它的那次点击的 mouseup 会落到刚出现的遮罩上，否则抽屉会瞬间被关掉。
  let drawerOpenedAt = 0;

  async function openDetail(id) {
    let f = S.files.find((x) => x.id === id);
    if (!f) {
      try { f = await api('GetFile', id); } catch (e) { toast('读取文件信息失败', 'err'); return; }
    }
    S.detail = f;
    renderDrawer(f);
    el('drawer').classList.add('open');
    el('drawerMask').classList.add('open');
    drawerOpenedAt = Date.now();
    if (f.kind === 'doc') loadDocPreview(f);
    // 视频：打开详情就起播，不用再点按钮
    autoplayVideo(f);
  }

  function closeDetail() {
    el('drawer').classList.remove('open');
    el('drawerMask').classList.remove('open');
    S.detail = null;
  }

  // 内嵌预览的大小上限：超过就不塞进播放器/图片元素里解码，
  // 否则 WebView2 读大文件会把内存吃满，程序直接卡死或闪退。
  const PREVIEW_LIMIT = {
    image: 30 * 1024 * 1024,      // 30 MB
    video: 600 * 1024 * 1024,     // 600 MB
    audio: 120 * 1024 * 1024      // 120 MB
  };

  function previewHTML(f) {
    const ph = '<div class="ph"><div class="big">' + icon(f.kind === 'doc' ? 'doc' : f.kind, 24) + '</div><span>' +
      ((f.kind === 'image' || f.kind === 'video') ? '预览加载中…' : (esc((f.ext || '文件').toUpperCase()) + ' 暂不支持预览')) + '</span></div>';
    const limit = PREVIEW_LIMIT[f.kind] || 0;
    if (limit && f.size > limit && f.kind !== 'video') {
      const what = f.kind === 'audio' ? '音频' : '图片';
      const playable = f.kind === 'audio';
      return '<div class="preview-big">' +
        '<div class="pb-ico">' + icon(f.kind === 'audio' ? 'audio' : 'image', 24) + '</div>' +
        '<div class="pb-title">' + what + ' ' + fmtSize(f.size) + '，已跳过内嵌预览</div>' +
        '<div class="pb-desc">' + (playable
          ? '交给播放器窗口播放，大文件也能直接放，不占网页内存。'
          : '这么大的图片交给网页解码会占满内存，容易把程序卡住。') + '</div>' +
        (playable
          ? '<button class="btn primary" data-act="play-mpv">' + icon('play', 13) + ' 用播放器播放</button>'
          : '<button class="btn primary" data-act="open-file">' + icon('external', 13) + ' 用系统看图程序打开</button>') +
        '</div>';
    }
    if (f.kind === 'image') {
      // 不加 onerror：解码失败要留个位置说明原因（见 renderDrawer 里的 error 兜底），
      // 直接 remove 掉的话用户只会看到一片空白，不知道是缺 ffmpeg。
      return ph + '<img data-pv="1" src="/view/' + f.id + '?v=' + (f.mtime || 0) + '" alt="' + esc(f.name) + '">';
    }
    if (f.kind === 'video') {
      // 打开详情就自动起播（有 mpv 走 mpv，没有走系统播放器），不需要再点一次
      return videoPlayingHTML(f, false);
    }
    if (f.kind === 'audio') {
      return '<audio src="/media/' + f.id + '" controls preload="none"></audio>';
    }
    if (f.kind === 'doc') {
      return '<div class="doc-loading">' + icon('doc', 18) + '<span>正在解析文档…</span></div>';
    }
    return ph;
  }

  /* ---------------- 文档预览（统一走 /preview/<id> 的独立页面） ---------------- */
  // 后端把 docx / xlsx / pptx / 文本解析成一张白纸排版的 HTML 页，PDF 直接发原始字节，
  // 前端只负责把这张页面嵌进来：样式和主界面完全隔离，也不用管解析细节。
  const DOC_LIMIT = 80 * 1024 * 1024;

  async function loadDocPreview(f) {
    const box = document.querySelector('#drawer .preview');
    if (!box) return;
    if (f.size > DOC_LIMIT) {
      box.className = 'preview';
      box.innerHTML = '<div class="preview-big">' +
        '<div class="pb-ico">' + icon('doc', 24) + '</div>' +
        '<div class="pb-title">文档 ' + fmtSize(f.size) + '，已跳过内嵌预览</div>' +
        '<div class="pb-desc">这么大的文档交给网页渲染会占满内存。<br>用系统里的 Office / WPS / PDF 阅读器打开更合适。</div>' +
        '<button class="btn primary" data-act="open-file">' + icon('external', 13) + ' 用系统程序打开</button>' +
        '</div>';
      return;
    }
    if (!S.detail || S.detail.id !== f.id) return;
    box.className = 'preview doc-mode';
    box.innerHTML = '<iframe class="pdf-frame" src="/preview/' + f.id + '?v=' + (f.mtime || 0) +
      '#view=FitH" title="' + esc(f.name) + '"></iframe>';
  }

  // 点封面后才把视频元素插进去（仍然只预读元数据）；网页放不出来的编码自动引导到内置播放器
  function mountVideo(f) {
    const box = document.querySelector('#drawer .preview');
    if (!box) return;
    box.innerHTML = '<video src="/media/' + f.id + '" controls autoplay preload="metadata" poster="/thumb/' + f.id + '?v=' + f.mtime + '"></video>';
    const v = box.querySelector('video');
    if (!v) return;
    v.addEventListener('error', () => {
      if (S.detail && S.detail.id !== f.id) return;
      box.innerHTML = '<div class="preview-big">' +
        '<div class="pb-ico">' + icon('play', 24) + '</div>' +
        '<div class="pb-title">这个格式网页播放器放不了</div>' +
        '<div class="pb-desc">' + esc((f.ext || '').toUpperCase() || '该格式') + ' 编码（如 HEVC / AV1）内嵌播放器不支持。<br>交给播放器窗口就能放。</div>' +
        '<button class="btn primary" data-act="play-mpv">' + icon('play', 13) + ' 用播放器播放</button>' +
        '</div>';
    });
  }

  function renderDrawer(f) {
    const cats = S.boot.categories;
    const toggles = cats.length ? cats.map((c) => {
      const on = (f.categories || []).some((x) => x.id === c.id);
      const depth = catPathLabel(c.id).split(' / ').length - 1;
      return '<button class="cat-toggle ' + (on ? 'on' : '') + (depth ? ' sub' : '') + '" data-act="toggle-cat" data-cat="' + c.id + '"' +
        ' style="' + (depth ? 'padding-left:' + (10 + depth * 12) + 'px' : '') + '">' +
        '<span class="node-ico">' + icon(depth > 0 ? 'subfolder' : 'folder', 12) + '</span>' + esc(c.name) + '</button>';
    }).join('') : '<span class="muted" style="font-size:11.5px">还没有分类，可在左侧「分类」里新建</span>';

    const locLabel = f.dirName || (f.source === 'upload' ? '手机上传' : '本地目录');
    const canThumb = f.kind === 'image' || f.kind === 'video';

    el('drawer').innerHTML =
      '<div class="drawer-head">' +
        '<div class="dh-text"><h3>' + esc(f.name) + '</h3>' +
          '<div class="meta-line"><span>' + (KIND_LABEL[f.kind] || '其他') + '</span><span>·</span><span>' + fmtSize(f.size) + '</span>' +
          '<span>·</span><span>' + fmtDateTime(f.mtime) + '</span></div></div>' +
        '<button class="close" data-act="close-drawer">' + icon('close', 16) + '</button>' +
      '</div>' +
      '<div class="drawer-body">' +
        '<div class="preview">' + previewHTML(f) + '</div>' +
        // 视频封面三条路都失败（没 ffmpeg、没 mpv、系统解码器也解不了）时，在这里说明并给个入口。
        // 不在启动时弹面板，也不在列表里打扰，只有真的翻到这个视频的详情才提一句。
        (f.kind === 'video' && f.thumbStatus === 'needplugin'
          ? '<div class="note warn">' + icon('info', 13) +
            '<span>这个视频的封面没能生成：电脑上没装 ffmpeg / mpv 插件，系统自带的解码器也解不了这个格式。装一个插件后点下面的「重新生成缩略图」就能出来（不影响播放）。</span>' +
            '<button class="btn sm" data-plugins="1">安装插件</button></div>'
          : '') +
        '<dl class="kv">' +
          '<dt>所属文件夹</dt><dd>' + esc(locLabel) + (f.source === 'upload' ? '<span class="chip" style="margin-left:6px">手机上传</span>' : '') + '</dd>' +
          '<dt>完整路径</dt><dd><button class="path-link" data-act="reveal-file" title="在资源管理器中打开所在文件夹">' +
            esc(f.absPath) + '<span class="path-open">' + icon('folder', 12) + '打开所在文件夹</span></button></dd>' +
          '<dt>文件类型</dt><dd>' + esc((f.ext || '—').toUpperCase()) + '</dd>' +
          '<dt>归档时间</dt><dd>' + fmtDateTime(f.createdAt) + '</dd>' +
        '</dl>' +
        '<div class="drawer-section"><h4>所属分类</h4><div class="cats">' + toggles + '</div></div>' +
        '<div class="note">' + icon('info', 13) + '<span>分类只是给文件打标签，不会移动或复制任何文件。</span></div>' +
        // 音视频一定播得出来（没 mpv 就交给系统播放器），所以这里不再挂「请装 mpv」的警告
      '</div>' +
      '<div class="drawer-foot">' +
        (f.kind === 'audio'
          ? '<button class="btn primary" data-act="play-mpv">' + icon('play', 13) + ' 播放</button>'
          : (f.kind === 'video'
            ? ''
            : '<button class="btn primary" data-act="open-file">' + icon('external', 13) + ' 打开文件</button>')) +
        '<button class="btn" data-act="reveal-file" title="在资源管理器中打开所在文件夹">' + icon('folder', 13) + ' 所在文件夹</button>' +
        '<button class="btn ghost" data-act="copy-path" title="复制完整路径">' + icon('copy', 13) + '</button>' +
        '<span class="grow"></span>' +
        (canThumb ? '<button class="btn ghost" data-act="rebuild-thumb" title="重新生成缩略图">' + icon('refresh', 13) + '</button>' : '') +
        '<button class="btn danger" data-act="delete-file" title="删除文件（从磁盘永久删除）">' + icon('trash', 13) + '</button>' +
      '</div>';

    // 图片解码失败（HEIC / HEIF / TIFF 这类要靠 ffmpeg 的格式）就地说明 + 给个安装入口。
    // 只有用户点「安装 ffmpeg」才打开插件面板，其余时候不弹任何插件界面。
    const pv = document.querySelector('#drawer .preview img[data-pv]');
    if (pv) {
      const onErr = () => {
        const box = document.querySelector('#drawer .preview');
        if (!box) return;
        box.innerHTML = '<div class="preview-big">' +
          '<div class="pb-ico">' + icon('image', 24) + '</div>' +
          '<div class="pb-title">这张照片需要 ffmpeg 才能解码</div>' +
          '<div class="pb-desc">' + esc((f.ext || '').toUpperCase()) +
            ' 格式电脑自带的解码器不支持，装一个 ffmpeg 就能直接在这里看；也可以交给系统看图程序打开。</div>' +
          (ffmpegMissing() ? '<button class="btn primary" data-plugins="1">' + icon('cloud', 13) + ' 安装 ffmpeg</button>' : '') +
          '<button class="btn' + (ffmpegMissing() ? '' : ' primary') + '" data-act="open-file">' + icon('external', 13) + ' 用系统看图程序打开</button>' +
          '</div>';
      };
      // innerHTML 写入后图片可能已经解码完（命中缓存失败），先判一次再挂监听
      if (pv.complete && !pv.naturalWidth) onErr();
      else pv.addEventListener('error', onErr, { once: true });
    }
  }

  /* ---------------- 设置 ---------------- */
  // 每页数量以后端设置（settings 表）为准，前端只负责跟着它走
  function syncSettings() {
    const ps = S.boot && S.boot.settings && S.boot.settings.pageSize;
    if (ps && ps > 0) S.pageSize = ps;
  }

  // 「关注我」合并页：微信公众号 / 小红书 / 抖音 用 tab 切换
  const FOLLOW_TABS = [
    { id: 'wechat', label: '微信公众号' },
    { id: 'xhs', label: '小红书' },
    { id: 'douyin', label: '抖音' }
  ];

  function followBodyHTML(tab) {
    if (tab === 'xhs') {
      return '<div class="xhs-row">' +
          '<div class="xhs-item"><img src="/assets/xhs-1.jpg" alt="小红书：小小软件藏宝阁"></div>' +
          '<div class="xhs-item"><img src="/assets/xhs-2.jpg" alt="小红书：小小软件珍宝阁"></div>' +
        '</div>' +
        '<div class="qr-tip">小红书 App 扫一扫，两个号都可以关注</div>';
    }
    if (tab === 'douyin') {
      return '<div class="qr-block tall">' +
          '<img src="/assets/douyin.jpg" alt="抖音：人生不用刻意安排">' +
          '<div class="qr-tip">抖音 App 扫一扫 · 关注「人生不用刻意安排」（抖音号 791666228）</div>' +
        '</div>';
    }
    return '<div class="qr-block">' +
        '<img src="/assets/wechat_qrcode.jpg" alt="微信公众号：小小软件藏宝阁">' +
        '<div class="qr-tip">微信扫一扫 · 关注「小小软件藏宝阁」</div>' +
      '</div>';
  }

  // 统一弹窗里的「关注我」页：三个关注页仍是上面的小 tab 切换
  function followPaneHTML() {
    const cur = FOLLOW_TABS.some((t) => t.id === S.followTab) ? S.followTab : 'wechat';
    S.followTab = cur;
    const back = S.hubFromLicense
      ? '<button class="btn" data-mact="hub-back-license">返回授权</button><span class="grow"></span>'
      : '';
    return '<h3>关注我</h3>' +
      '<div class="plg-tabs follow-tabs" id="followTabs">' +
        FOLLOW_TABS.map((t) =>
          '<button type="button" class="plg-tab' + (t.id === cur ? ' on' : '') +
          '" data-mact="follow-tab" data-id="' + t.id + '">' + esc(t.label) + '</button>'
        ).join('') +
      '</div>' +
      '<div class="follow-body" id="followBody">' + followBodyHTML(cur) + '</div>' +
      '<div class="actions">' + back + '<button class="btn primary" data-mact="close">关闭</button></div>';
  }

  function followModal(tab) {
    const cur = FOLLOW_TABS.some((t) => t.id === tab) ? tab : 'wechat';
    S.followTab = cur;
    S.hubFromLicense = false;
    return openHub('follow');
  }

  function switchFollowTab(tab) {
    if (!FOLLOW_TABS.some((t) => t.id === tab)) return;
    if (!modalIs('follow')) { S.followTab = tab; openHub('follow'); return; }
    S.followTab = tab;
    const tabs = document.getElementById('followTabs');
    if (tabs) {
      Array.from(tabs.querySelectorAll('.plg-tab')).forEach((b) => {
        b.classList.toggle('on', b.dataset.id === tab);
      });
    }
    const body = document.getElementById('followBody');
    if (body) body.innerHTML = followBodyHTML(tab);
  }

  /* ---------------- 插件（mpv / ffmpeg） ---------------- */
  function pluginState(p) {
    if (p.busy) return 'busy';
    if (p.error) return 'miss';
    if (p.installed && p.source === 'system') return 'sys';
    if (p.installed) return 'ok';
    return 'miss';
  }

  function pluginBadge(p) {
    const st = pluginState(p);
    if (st === 'busy') return '<span class="plg-badge busy">' + esc(p.phase || '安装中') + (p.percent ? ' ' + p.percent + '%' : '') + '</span>';
    if (st === 'sys') return '<span class="plg-badge sys">系统已装</span>';
    if (st === 'ok') return '<span class="plg-badge ok">已安装</span>';
    return '<span class="plg-badge miss">' + (p.error ? '安装失败' : '未安装') + '</span>';
  }

  function pluginItemHTML(p) {
    const sys = p.installed && p.source === 'system';
    const bytes = p.sizeBytes ? (p.sizeBytes / 1048576).toFixed(1) + ' MB' : '';
    const ver = p.version ? ' · ' + esc(p.version) : '';
    const path = p.installed
      ? esc(p.path || p.dir) + (bytes ? ' · ' + bytes : '')
      : '装到 ' + esc(p.dir);
    const showProg = p.busy || p.error ? '' : ' hidden';
    const msgText = p.error || ((p.phase || '') + (p.message ? ' · ' + p.message : ''));
    const dis = p.busy ? ' disabled' : '';
    const envName = p.id === 'ffmpeg' ? 'FFMPEG_HOME' : 'MPV_HOME';
    // 系统里本来就有这份、又没有按钮可点，就别再教怎么导入下载的包了——说明要和按钮对得上
    const how = sys ? '' :
      '<div class="plg-how">' +
        '<div class="plg-how-t">下载插件后，可通过以下方式进行安装</div>' +
        '<ol>' +
          '<li>不用解压，可以点击<b>本地导入压缩包</b>，选中下载的压缩包直接导入。</li>' +
          '<li>解压后，点击<b>本地导入文件夹</b>，选择解压后的文件夹直接导入。</li>' +
          '<li>系统全局配置，可以为解压后的文件夹配置系统环境变量 <code>' + envName + '</code>' +
            (p.id === 'ffmpeg' ? '' : '（如果是 ffmpeg 那就是 <code>FFMPEG_HOME</code>）') +
            '，然后再将各自的 <code>bin</code> 目录配置到系统环境变量 <code>path</code> 中。</li>' +
        '</ol>' +
      '</div>';
    // 系统里已经装好了就不摆安装按钮——正常人不会再装一遍，摆着只会让人以为还缺东西
    const btns = sys ? '' :
      '<div class="plg-btns">' +
        '<button class="btn tiny" data-mact="plugin-local-dir" data-id="' + esc(p.id) + '"' + dis + '>本地导入文件夹</button>' +
        '<button class="btn tiny" data-mact="plugin-local-zip" data-id="' + esc(p.id) + '"' + dis + '>本地导入压缩包</button>' +
        '<button class="btn tiny primary" data-mact="plugin-site" data-id="' + esc(p.id) + '"' + dis + '>官网下载页</button>' +
        '<button class="btn tiny" data-mact="plugin-copy" data-id="' + esc(p.id) + '"' + dis + '>复制直链到迅雷</button>' +
      '</div>';
    return '<div class="plg-item" data-plg="' + esc(p.id) + '">' +
      // 名称已经提到 tab 上了，卡里不再重复，只留状态徽标
      '<div class="plg-head">' + pluginBadge(p) + '</div>' +
      '<div class="plg-desc">' + esc(p.desc) + '</div>' +
      '<div class="plg-path">' + path + ver + '</div>' +
      '<div class="plg-prog' + showProg + '">' +
        '<div class="plg-bar"><i id="plg-' + esc(p.id) + '-bar" style="width:' + (p.percent || 0) + '%"></i></div>' +
        '<div class="plg-msg" id="plg-' + esc(p.id) + '-msg">' + esc(msgText) + '</div>' +
      '</div>' +
      how +
      btns +
    '</div>';
  }

  // 一个插件一条 tab：窗口再小也只显示一个插件，不会因为两张卡叠在一起出滚动条。
  // 所有 pane 都留在 DOM 里（inactive 只是 hidden），进度事件照旧按 id 写进对应的条。
  function pluginsHTML(list) {
    const ids = list.map((p) => p.id);
    let tab = S.pluginTab;
    if (!tab || ids.indexOf(tab) < 0) {
      const miss = list.filter((p) => !p.installed)[0];
      tab = (miss || list[0] || {}).id || '';
    }
    S.pluginTab = tab;
    return '<h3>插件</h3>' +
      '<div class="plg-tabs">' + list.map((p) =>
        '<button class="plg-tab' + (p.id === tab ? ' on' : '') + '" data-mact="plugin-tab" data-id="' + esc(p.id) + '">' +
          '<span class="plg-dot ' + pluginState(p) + '"></span>' + esc(String(p.name || p.id)) +
        '</button>').join('') +
      '</div>' +
      '<div class="plg-panes">' + list.map((p) =>
        '<div class="plg-pane' + (p.id === tab ? '' : ' hidden') + '" data-pane="' + esc(p.id) + '">' + pluginItemHTML(p) + '</div>').join('') +
      '</div>' +
      '<div class="actions"><button class="btn" data-mact="plugin-refresh">刷新状态</button><span class="grow"></span>' +
      '<button class="btn primary" data-mact="close">关闭</button></div>';
  }

  function switchPluginTab(id) {
    if (!id) return;
    S.pluginTab = id;
    document.querySelectorAll('.plg-tab').forEach((b) => b.classList.toggle('on', b.dataset.id === id));
    document.querySelectorAll('.plg-pane').forEach((p) => p.classList.toggle('hidden', p.dataset.pane !== id));
  }

  /* ---------------- 下载（任何右键菜单都能进来） ---------------- */
  // 状态：当前 tab、下载地址草稿、保存位置（文件夹 + 子路径）、线程数、当前层子文件夹、历史记录
  function dlState() {
    if (!S.dl) S.dl = { tab: 'new', dirID: 0, sub: '', url: '', threads: dlThreads(), m3u8: dlM3U8Mode(), subs: [], history: [], dup: null };
    if (!S.dl.threads) S.dl.threads = dlThreads();
    if (!S.dl.m3u8) S.dl.m3u8 = dlM3U8Mode();
    return S.dl;
  }

  // 同名文件确认条：开始下载前查到目标文件夹里已经有同名文件时显示，问一句再下
  function dlDupHTML(dup) {
    if (!dup || !dup.existing) return '';
    return '<div class="dl-dup" id="dlDup">' +
      '<div class="dl-dup-q">当前文件目录中已存在同名文件「' + esc(dup.existing) + '」' +
        (dup.sameSize ? '，大小也一样（很可能就是同一个文件）' : '') +
        '，是否继续下载？</div>' +
      '<div class="dl-dup-act">' +
        '<button class="btn tiny primary" data-mact="dl-dup-yes">继续下载</button>' +
        '<button class="btn tiny" data-mact="dl-dup-no">取消</button>' +
      '</div>' +
      '<div class="dl-hint wrap">继续会另存成「' + esc(dlDupNewName(dup.name)) + '」，原来的文件不会被覆盖</div>' +
    '</div>';
  }

  // 同名时实际会存成什么名字：跟后端 uniquePath 的规则一致
  function dlDupNewName(name) {
    if (!name) return '另一个名字';
    const i = name.lastIndexOf('.');
    if (i <= 0) return name + ' (1)';
    return name.slice(0, i) + ' (1)' + name.slice(i);
  }

  // m3u8 视频怎么存：merge = 合并成一个 MP4（默认），keep = 分片按原路径保留
  function dlM3U8Mode() {
    return localStorage.getItem('ofy-dl-m3u8') === 'keep' ? 'keep' : 'merge';
  }

  function dlM3U8Hint(mode) {
    return mode === 'keep'
      ? '按 m3u8 里写的相对路径原样保存成分片目录（子目录也会保留），m3u8 文件一起存一份'
      : 'TS 分片要装了 ffmpeg 才能无损转成 MP4；没装就合并成 .ts，播放器一样能放';
  }

  // 线程数：默认 4，用户改过就记住（1..10）
  function dlThreads() {
    const n = Number(localStorage.getItem('ofy-dl-threads')) || 0;
    return n >= 1 && n <= 10 ? n : 4;
  }

  function dlThreadOptions(cur) {
    const out = [];
    for (let i = 1; i <= 10; i++) out.push('<option value="' + i + '"' + (i === cur ? ' selected' : '') + '>' + i + '</option>');
    return out.join('');
  }

  // 选中某个线程数时下面那句解释。不说「可能变慢」这类玄话，只说实际会发生什么。
  function dlThreadHint(n) {
    n = Number(n) || 4;
    if (n === 1) return '只用一条连接，个别站点反而最稳';
    return '大文件（≥ 8 MB 且服务器支持分段）会同时开 ' + n + ' 条连接';
  }

  function dlDefaultDir() {
    const st = dlState();
    const dirs = (S.boot && S.boot.dirs) || [];
    if (!dirs.length) return;
    // 正在某个文件夹（或它下面的子文件夹）里 → 默认就存回这里
    if (S.view && S.view.scope === 'dir') {
      const cur = dirs.find((d) => d.id === S.view.id);
      if (cur) { st.dirID = cur.id; st.sub = S.subPath || ''; return; }
    }
    if (!dirs.some((d) => d.id === st.dirID)) { st.dirID = dirs[0].id; st.sub = ''; }
  }

  function downloadModal(dirID, sub) {
    const st = dlState();
    st.tab = 'new';
    if (dirID) { st.dirID = Number(dirID); st.sub = sub || ''; }
    else if (!st.dirID) dlDefaultDir();
    return openHub('download');
  }

  function dlTabBtn(id, label) {
    const st = dlState();
    return '<button class="plg-tab' + (st.tab === id ? ' on' : '') + '" data-mact="dl-tab" data-id="' + id + '">' + label + '</button>';
  }

  function dlCrumbText() {
    const st = dlState();
    const d = ((S.boot && S.boot.dirs) || []).find((x) => x.id === st.dirID);
    const root = d ? d.name : '（还没加文件夹）';
    const sub = st.sub ? st.sub.split('/').join(' / ') : '根目录';
    return root + ' / ' + sub;
  }

  function renderDownloadModal() {
    if (!modalIs('download')) return;
    const st = dlState();
    const dirs = (S.boot && S.boot.dirs) || [];
    renderHubPane(
      '<h3>下载</h3>' +
      '<div class="plg-tabs">' + dlTabBtn('new', '下载') + dlTabBtn('history', '历史记录') + '</div>' +
      '<div class="dl-pane' + (st.tab === 'new' ? '' : ' hidden') + '" data-dlpane="new">' +
        '<div class="dl-label">下载地址</div>' +
        '<input id="dlUrl" type="text" spellcheck="false" placeholder="粘贴 http:// 或 https:// 链接，不写 http 也行" value="' + esc(st.url) + '">' +
        '<div class="dl-label">保存到</div>' +
        '<div class="dl-dir">' +
          '<select id="dlDir">' + (dirs.length
            ? dirs.map((d) => '<option value="' + d.id + '"' + (d.id === st.dirID ? ' selected' : '') + '>' + esc(d.name) + '</option>').join('')
            : '<option value="0">还没有文件夹</option>') + '</select>' +
          '<span class="dl-crumb" id="dlCrumb" title="' + esc(dlCrumbText()) + '">' + esc(dlCrumbText()) + '</span>' +
        '</div>' +
        '<div class="dl-subs" id="dlSubs"><div class="dl-empty">读取中…</div></div>' +
        dlDupHTML(st.dup) +
        '<div class="dl-label">线程数</div>' +
        '<div class="dl-dir">' +
          '<select id="dlThreads" title="同时开几条连接下载">' + dlThreadOptions(st.threads) + '</select>' +
          '<span class="dl-hint" id="dlThreadHint">' + esc(dlThreadHint(st.threads)) + '</span>' +
        '</div>' +
        '<div class="dl-label">m3u8 视频</div>' +
        '<div class="dl-dir dl-opts">' +
          '<label class="dl-opt"><input type="radio" name="dlM3u8" value="merge"' + (st.m3u8 === 'merge' ? ' checked' : '') + '><span>合并为 MP4</span></label>' +
          '<label class="dl-opt"><input type="radio" name="dlM3u8" value="keep"' + (st.m3u8 === 'keep' ? ' checked' : '') + '><span>下载分片不合并</span></label>' +
        '</div>' +
        '<div class="dl-hint wrap" id="dlM3u8Hint">' + esc(dlM3U8Hint(st.m3u8)) + '</div>' +
      '</div>' +
      '<div class="dl-pane' + (st.tab === 'history' ? '' : ' hidden') + '" data-dlpane="history">' +
        '<div class="dl-list" id="dlList"><div class="dl-empty">读取中…</div></div>' +
      '</div>' +
      '<div class="actions">' +
        '<button class="btn" data-mact="close">关闭</button>' +
        (st.tab === 'new' ? '<button class="btn primary" data-mact="dl-start">开始下载</button>' : '') +
      '</div>'
    );
  }

  // 子文件夹一层一层往下钻：点文件夹进去、点「上一级」回来，面包屑跟着变
  async function loadDlSubs() {
    const st = dlState();
    const box = document.getElementById('dlSubs');
    if (!box) return;
    if (!st.dirID) { box.innerHTML = '<div class="dl-empty">还没有受管文件夹，先在电脑上添加一个。</div>'; return; }
    let subs = [];
    try { subs = (await api('ListSubDirs', st.dirID, st.sub)) || []; } catch (e) { subs = []; }
    st.subs = Array.isArray(subs) ? subs : [];
    const html = [];
    if (st.sub) html.push('<button class="dl-up" data-mact="dl-up">↑ 上一级</button>');
    if (st.subs.length) {
      st.subs.forEach((s) => {
        html.push('<button class="dl-sub" data-mact="dl-sub" data-rel="' + esc(s.rel) + '">📁 ' + esc(s.name) +
          (s.count ? '<span class="dl-cnt">' + fmtNum(s.count) + '</span>' : '') + '</button>');
      });
    } else {
      html.push('<div class="dl-empty">' + (st.sub ? '这一层没有更深的文件夹了，就存这里' : '这个文件夹下面没有子文件夹，就存这里') + '</div>');
    }
    box.innerHTML = html.join('');
  }

  function updateDlCrumb() {
    const el2 = document.getElementById('dlCrumb');
    if (!el2) return;
    const text = dlCrumbText();
    el2.textContent = text;
    el2.title = text;
  }

  function dlItemHTML(t) {
    const isHls = t.kind === 'm3u8';
    const running = t.status === 'running';
    // m3u8 的进度按「下完几片」算：总量是估出来的，片数才是准的
    const pct = isHls
      ? (t.pieces > 0 ? Math.max(0, Math.min(100, Math.round((t.piecesDone * 100) / t.pieces))) : 0)
      : (t.total > 0 ? Math.max(0, Math.min(100, Math.round((t.done * 100) / t.total))) : 0);
    const stateText = running
      ? ((isHls ? t.pieces > 0 : t.total > 0) ? '下载中 ' + pct + '%' : '下载中')
      : t.status === 'paused' ? '已暂停' + (t.total > 0 || (isHls && t.pieces > 0) ? ' ' + pct + '%' : '')
      : t.status === 'done' ? '已完成'
      : t.status === 'canceled' ? '已取消'
      : '下载失败';
    const barCls = t.status === 'failed' ? ' err' : (t.status === 'done' ? ' ok' : '');
    const indet = running && !isHls && t.total <= 0 ? ' indet' : '';
    const sizeText = isHls
      ? fmtSize(t.done) + (t.total > 0 ? (running ? ' / 约 ' : ' / ') + fmtSize(t.total) : '')
      : (t.total > 0 ? fmtSize(t.done) + ' / ' + fmtSize(t.total) : fmtSize(t.done));
    const pieces = isHls && t.pieces > 0 ? ' · ' + t.piecesDone + ' / ' + t.pieces + ' 片' : '';
    const speed = running && t.speed > 0 ? ' · ' + fmtSize(t.speed) + '/s' : '';
    const eta = running && t.eta > 0 ? ' · 剩余 ' + fmtEta(t.eta) : '';
    // 实际用了几条连接：真并行就说几条；用户选了多条却只跑单连接，也如实标出来
    const segs = t.segments > 1
      ? ' · ' + t.segments + ' 线程'
      : (t.segments === 1 && t.threads > 1 && !isHls ? ' · 单连接' : '');
    const segsWhy = t.segments === 1 && t.threads > 1 && !isHls
      ? '这条没法分段（服务器不支持按段下载，或文件不到 8 MB），所以只开了一条连接'
      : '';
    const barWidth = (isHls ? t.pieces > 0 : t.total > 0) ? ' style="width:' + pct + '%"' : '';
    const name = t.fileName || t.name || '下载文件';
    const where = (t.dirName || '') + (t.sub ? ' / ' + t.sub.split('/').join(' / ') : '');
    const extra = t.error
      ? '<div class="dl-err">' + esc(t.error) + '</div>'
      : (t.note ? '<div class="dl-note">' + esc(t.note) + '</div>' : '');
    // 按钮：跑着能暂停，暂停/失败能继续（失败那条就是「重试」，从断点接着下）；
    // 失败的那条还给一个「浏览器打开」，站点拦程序下载时能绕过去
    let btns = '';
    if (running) {
      btns = '<button class="btn tiny" data-mact="dl-pause" data-id="' + t.id + '">暂停</button>' +
        '<button class="btn tiny" data-mact="dl-cancel" data-id="' + t.id + '">取消</button>';
    } else if (t.status === 'paused' || t.status === 'failed') {
      btns = '<button class="btn tiny primary" data-mact="dl-resume" data-id="' + t.id + '">' +
        (t.status === 'paused' ? '继续' : '重试') + '</button>' +
        (t.status === 'failed'
          ? '<button class="btn tiny" data-mact="dl-open" data-id="' + t.id + '" title="用系统浏览器打开这个地址，浏览器能过站点的人机校验">浏览器打开</button>'
          : '') +
        '<button class="btn tiny" data-mact="dl-cancel" data-id="' + t.id + '">取消</button>';
    }
    return '<div class="dl-item" data-dlid="' + t.id + '">' +
      '<div class="dl-top">' +
        '<span class="dl-name" title="' + esc(t.url) + '">' + esc(name) + '</span>' +
        '<span class="dl-state' + (t.status === 'failed' ? ' err' : '') + '">' + stateText + '</span>' +
        btns +
      '</div>' +
      '<div class="dl-bar' + barCls + indet + '"><i' + barWidth + '></i></div>' +
      '<div class="dl-meta"' + (segsWhy ? ' title="' + esc(segsWhy) + '"' : '') + '>' + esc(sizeText) + pieces + speed + eta + segs + ' · 存到 ' + esc(where) + '</div>' +
      extra +
    '</div>';
  }

  async function refreshDlHistory() {
    const st = dlState();
    try { st.history = (await api('ListDownloads')) || []; } catch (e) { st.history = []; }
    renderDlHistory();
  }

  function renderDlHistory() {
    const box = document.getElementById('dlList');
    if (!box) return;
    const list = dlState().history || [];
    if (!list.length) {
      box.innerHTML = '<div class="dl-empty">还没有下载记录。切到「下载」，粘个链接试试。</div>';
      return;
    }
    box.innerHTML = list.map(dlItemHTML).join('');
  }

  async function startDownload(force) {
    const st = dlState();
    const input = document.getElementById('dlUrl');
    const url = (input ? input.value : st.url || '').trim();
    st.url = url;
    if (!url) { toast('先把下载地址粘进来', 'err'); if (input) input.focus(); return; }
    if (!st.dirID) { toast('先选一个保存的文件夹', 'err'); return; }
    // 先查一眼目标文件夹里有没有同名文件：有就先问一句，用户点「继续下载」才真下
    if (!force) {
      let chk = null;
      try {
        chk = await api('CheckDownloadName', url, st.dirID, st.sub || '');
      } catch (e) {
        chk = null; // 查不出来（比如没网/站点抽风）就不拦，让下载自己去报错
      }
      if (chk && chk.existing) {
        st.dup = chk;
        renderDownloadModal();
        loadDlSubs();
        return;
      }
    }
    st.dup = null;
    let task = null;
    try {
      task = await api('StartDownload', url, st.dirID, st.sub || '', st.threads || 4, st.m3u8 || 'merge');
    } catch (e) {
      toast(e.message || '下载没开始', 'err');
      return;
    }
    st.url = '';
    st.tab = 'history';               // 点下载直接切到历史记录，能看到进度
    renderDownloadModal();
    if (task && task.id) {
      st.history = [task].concat((st.history || []).filter((x) => x.id !== task.id));
    }
    renderDlHistory();
    refreshDlHistory();               // 再跟后端对一次，防止顺序/字段有差
  }

  /* ---------------- 垃圾清理 ---------------- */
  // 用户自己定几个「可以随时清空」的目录：先扫出占了多少，再一键或单个清掉。
  // 关键：整个流程都在这一页里原地更新——不整块重画（那样会闪），也不关掉再打开（那样像换页），
  // 扫描 / 清理的进度统一在页面顶部的进度条上走。
  async function junkModal() {
    return openHub('junk');
  }

  async function renderJunkPane() {
    S.junk = { list: [], scanned: false, busy: '', prog: null, confirm: null };
    renderHubPane(junkHTML());
    await loadJunkDirs();
  }

  async function loadJunkDirs() {
    let list = [];
    try {
      list = (await api('ListJunkDirs')) || [];
    } catch (e) {
      toast(e.message || '读取清理目录失败', 'err');
      return;
    }
    if (!modalIs('junk') || !S.junk) return;
    S.junk.list = list;
    junkPaint();
  }

  function junkTotal(list) {
    return (list || []).reduce((n, d) => n + (d.size > 0 ? d.size : 0), 0);
  }

  // 只在打开页面时构建一次骨架；之后所有变化都靠 junkPaint() 原位补丁
  function junkHTML() {
    return '<h3>垃圾清理</h3>' +
      '<p class="desc">这些目录里的东西可以随时清掉。清理只删目录<b>里面的内容</b>，目录本身留着。</p>' +
      junkProgHTML() +
      '<div class="junk-bar">' +
        '<button class="btn" data-mact="junk-add" id="junkAddBtn">＋ 添加文件夹</button>' +
        '<button class="btn" data-mact="junk-scan" id="junkScanBtn">扫描</button>' +
        '<span class="junk-hint" id="junkHint">还没扫描，点「扫描」看看占了多大</span>' +
      '</div>' +
      '<div id="junkConfirm"></div>' +
      '<div class="junk-list" id="junkList"></div>' +
      '<div class="junk-sum" id="junkSum"></div>' +
      '<div class="actions">' +
        '<button class="btn" data-mact="close">关闭</button>' +
        '<button class="btn danger" data-mact="junk-clean-all" id="junkAllBtn">一键清理</button>' +
      '</div>';
  }

  // 顶部进度条：默认收起来，扫描/清理时才出现
  function junkProgHTML() {
    return '<div class="junk-prog" id="junkProg" hidden>' +
      '<div class="junk-prog-bar"><i class="junk-prog-fill" id="junkProgFill"></i></div>' +
      '<div class="junk-prog-txt" id="junkProgTxt"></div>' +
    '</div>';
  }

  function junkRowHTML(d) {
    const st = S.junk || {};
    const sizeText = d.missing ? '目录不在了' : (d.size >= 0 ? fmtSize(d.size) : (st.scanned ? '—' : '未扫描'));
    const meta = d.missing
      ? '路径：' + (d.path || '')
      : (d.size >= 0 ? (d.files + ' 个文件 · ' + (d.dirs ? d.dirs + ' 个子目录' : '没有子目录') + ' · ' + d.path) : d.path);
    return '<div class="junk-row" data-jid="' + d.id + '">' +
      '<div class="junk-top">' +
        '<input class="junk-note" data-jnote="' + d.id + '" maxlength="60" placeholder="给它写个备注（比如：某软件缓存）" value="' + esc(d.note || '') + '">' +
        '<span class="junk-size' + (d.missing ? ' err' : '') + '">' + esc(sizeText) + '</span>' +
        '<button class="btn tiny primary" data-mact="junk-clean-one" data-id="' + d.id + '"' + (d.missing ? ' disabled' : '') + '>清理</button>' +
        '<button class="btn tiny" data-mact="junk-remove" data-id="' + d.id + '">移除</button>' +
      '</div>' +
      '<div class="junk-path' + (d.missing ? ' err' : '') + '" title="' + esc(d.path) + '">' + esc(meta) + '</div>' +
      (d.err ? '<div class="junk-err">' + esc(d.err) + '</div>' : '') +
    '</div>';
  }

  // 原位刷新：只改需要改的节点，绝不重建整个弹窗
  function junkPaint() {
    if (!modalIs('junk') || !S.junk) return;
    const st = S.junk;
    const list = st.list || [];
    const busy = st.busy || '';

    const box = document.getElementById('junkList');
    if (box) {
      // 正在写备注时不覆盖输入框，避免光标丢失
      const typing = document.activeElement && document.activeElement.classList &&
        document.activeElement.classList.contains('junk-note');
      if (!typing) box.innerHTML = list.length
        ? list.map(junkRowHTML).join('')
        : '<div class="junk-empty">还没有添加目录。点「添加文件夹」选一个可以随时清空的地方，比如某个软件的缓存目录、临时导出目录。</div>';
    }

    const sum = document.getElementById('junkSum');
    if (sum) {
      sum.innerHTML = list.length
        ? '<span>合计 <b>' + (st.scanned ? fmtSize(junkTotal(list)) : '—') + '</b>' +
            (st.scanned ? '　' + list.filter((d) => d.size > 0).length + ' 个目录有内容' : '') + '</span>'
        : '';
    }

    const hint = document.getElementById('junkHint');
    if (hint) {
      // 忙的时候按钮上已经写了「扫描中…」，这儿不用再重复一遍
      hint.textContent = busy
        ? ''
        : (st.scanned ? '已扫描，按占用从大到小排' : '还没扫描，点「扫描」看看占了多大');
    }

    const addBtn = document.getElementById('junkAddBtn');
    if (addBtn) addBtn.disabled = !!busy;
    const scanBtn = document.getElementById('junkScanBtn');
    if (scanBtn) {
      scanBtn.disabled = !!busy;
      scanBtn.textContent = busy === 'scan' ? '扫描中…' : '扫描';
    }
    const allBtn = document.getElementById('junkAllBtn');
    if (allBtn) allBtn.disabled = !!busy || !list.length;

    junkPaintConfirm();
    junkPaintProg();
  }

  // 确认条也做在页面里，不弹新窗口、不换页
  function junkPaintConfirm() {
    const box = document.getElementById('junkConfirm');
    if (!box) return;
    const c = S.junk && S.junk.confirm;
    if (!c || !c.ids || !c.ids.length) { box.innerHTML = ''; return; }
    box.innerHTML = '<div class="junk-confirm">' +
      '<div class="junk-confirm-q">清理' + esc(c.label) + '？里面的文件会被<b>永久删除</b>（不进回收站），目录本身留着。</div>' +
      '<div class="junk-confirm-act">' +
        '<button class="btn tiny danger" data-mact="junk-clean-yes">确定清理</button>' +
        '<button class="btn tiny" data-mact="junk-clean-no">取消</button>' +
      '</div>' +
    '</div>';
  }

  function junkPaintProg() {
    const wrap = document.getElementById('junkProg');
    if (!wrap) return;
    const p = S.junk && S.junk.prog;
    if (!p || !p.visible) { wrap.hidden = true; return; }
    wrap.hidden = false;
    const fill = document.getElementById('junkProgFill');
    const txt = document.getElementById('junkProgTxt');
    const total = Math.max(1, p.total || 1);
    const done = Math.max(0, Math.min(total, p.done || 0));
    const pct = Math.round((done / total) * 100);
    if (fill) {
      // 一个目录都还没走完时先给个「在动」的细条：单个大目录要清很久，
      // 这时候按目录数算的百分比一直是 0，条子不动会让人以为卡死了
      if (p.done <= 0) {
        fill.classList.add('indet');
        fill.style.width = '';
      } else {
        fill.classList.remove('indet');
        fill.style.width = Math.max(4, pct) + '%';
      }
    }
    if (txt) txt.textContent = p.text || '';
  }

  // 进度条状态：phase = scan / clean；done/total 是目录数，extra 是附带的量（字节/文件）
  function junkSetProg(action, done, total, name, bytes, files) {
    const pctDone = done || 0;
    const t = total || 0;
    let text;
    if (action === 'scan') {
      text = t ? '正在扫描 ' + Math.min(pctDone + (pctDone < t ? 1 : 0), t) + '/' + t : '正在扫描…';
    } else {
      text = t ? '正在清理 ' + Math.min(pctDone + (pctDone < t ? 1 : 0), t) + '/' + t : '正在清理…';
    }
    if (name) text += ' · ' + name;
    if (bytes > 0) text += action === 'clean' ? ' · 已清 ' + fmtSize(bytes) : ' · 已读 ' + fmtSize(bytes);
    S.junk.prog = { visible: true, action, done: pctDone, total: t, text };
    junkPaintProg();
  }

  async function junkScan() {
    if (!modalIs('junk') || !S.junk) return;
    if (S.junk.busy) return;
    if (!(S.junk.list || []).length) {
      toast('先添加一个要清理的目录', 'err');
      return;
    }
    S.junk.confirm = null;
    S.junk.busy = 'scan';
    junkSetProg('scan', 0, (S.junk.list || []).length, '', 0, 0);
    junkPaint();
    try {
      const list = (await api('ScanJunkDirs')) || [];
      if (!modalIs('junk') || !S.junk) return;
      S.junk.list = list;
      S.junk.scanned = true;
    } catch (e) {
      toast(e.message || '扫描失败', 'err');
    } finally {
      if (S.junk) {
        S.junk.busy = '';
        S.junk.prog = null;
      }
      junkPaint();
    }
  }

  async function junkAdd() {
    try {
      const d = await api('AddJunkDir');
      if (!d) return; // 用户取消了
      await loadJunkDirs();
      toast('已添加，写好备注再点「扫描」', 'ok');
    } catch (e) {
      toast(e.message || '添加失败', 'err');
    }
  }

  async function junkRemove(id) {
    try {
      await api('RemoveJunkDir', Number(id));
      await loadJunkDirs();
    } catch (e) {
      toast(e.message || '移除失败', 'err');
    }
  }

  // 清理前先在本页里问一句（不弹新窗口），确认了才动手
  function junkAskClean(ids) {
    const st = S.junk || {};
    const one = ids.length === 1 ? (st.list || []).find((d) => d.id === ids[0]) : null;
    const label = one
      ? ('「' + (one.note || one.path.split('\\').pop() || one.path) + '」')
      : ('这 ' + ids.length + ' 个目录');
    S.junk.confirm = { ids, label };
    junkPaint();
  }

  // 清理：进度条一路走到头，清完原地把数字归零，再自动重扫一遍，全程不离开这页
  async function junkDoClean(ids) {
    if (!S.junk || S.junk.busy) return;
    const list = S.junk.list || [];
    S.junk.confirm = null;
    S.junk.busy = 'clean';
    junkSetProg('clean', 0, ids.length, '', 0, 0);
    junkPaint();
    let res = null;
    try {
      res = await api('CleanJunkDirs', ids);
    } catch (e) {
      toast(e.message || '清理失败', 'err');
      if (S.junk) { S.junk.busy = ''; S.junk.prog = null; }
      junkPaint();
      return;
    }
    // 原地把这几个目录的数字清零，用户马上看到变化
    const set = new Set(ids.map(Number));
    (S.junk.list || []).forEach((d) => {
      if (set.has(Number(d.id))) { d.size = 0; d.files = 0; d.dirs = 0; d.err = ''; }
    });
    const r = res || {};
    let msg = '清掉 ' + fmtSize(r.freed || 0) + '（' + (r.files || 0) + ' 个文件）';
    if (r.failed > 0) msg += '，' + r.failed + ' 项被占用没删掉' + (r.failedName ? '（' + r.failedName + '）' : '');
    toast(msg, r.failed > 0 ? 'err' : 'ok');

    if (!S.junk) return;
    S.junk.busy = '';
    S.junk.prog = null;
    junkPaint();
    // 清完自动重扫，把真实情况对回来（还是这一页，进度条接着走）
    if (list.length) await junkScan();
  }

  async function pluginsModal() {
    return openHub('plugins');
  }

  async function renderPluginsPane() {
    let list = [];
    try {
      list = (await api('GetPlugins')) || [];
    } catch (e) {
      toast(e.message || '读插件状态失败', 'err');
      return;
    }
    if (!modalIs('plugins')) return;
    S.plugins = list;
    renderHubPane(pluginsHTML(list));
  }

  async function refreshPlugins() {
    if (!modalIs('plugins')) return;
    try {
      const list = (await api('GetPlugins')) || [];
      if (!modalIs('plugins')) return;
      S.plugins = list;
      renderHubPane(pluginsHTML(list));
    } catch (e) { /* 刷新失败就先放着，进度事件还在往条上写 */ }
  }

  // ffmpeg 只在两件事上是必需品：HEIC / TIFF 照片解码、视频封面抽帧。
  // 所以「提醒装插件」只在用户真的碰到这两种情况时出现，而且要用户自己点才开面板——
  // 平时（启动、浏览、看普通 jpg/png、播视频）一律不弹。
  function ffmpegMissing() {
    return !(S.boot && S.boot.settings && S.boot.settings.ffmpeg);
  }

  // 窗口左上角菜单「关于」：软件名称、版本、打包时间、作者、公众号图
  async function aboutModal() {
    return openHub('about');
  }

  async function renderAboutPane() {
    let info = {
      name: '只为你管理',
      version: (S.boot && S.boot.settings && S.boot.settings.version) || '',
      buildTime: '',
      author: '小小软件藏宝阁',
      wechat: '/assets/wechat_qrcode.jpg'
    };
    try {
      const d = await api('GetAbout');
      if (d) info = d;
    } catch (e) { /* 拿不到就用兜底值 */ }
    if (!modalIs('about')) return;
    renderHubPane(
      '<div class="about">' +
        '<div class="ab-head"><img class="ab-logo" src="/assets/appicon.png" alt="只为你管理"><div>' +
          '<div class="ab-name">' + esc(info.name || '只为你管理') + '</div>' +
          '<div class="ab-sub">文件分类管理工具</div>' +
        '</div></div>' +
        '<div class="ab-rows">' +
          '<div class="ab-row"><span>版本</span><b>v' + esc(info.version || '—') + '</b></div>' +
          '<div class="ab-row"><span>打包时间</span><b>' + esc(info.buildTime || '—') + '</b></div>' +
          '<div class="ab-row"><span>作者</span><b>' + esc(info.author || '小小软件藏宝阁') + '</b></div>' +
        '</div>' +

      '</div>' +
      '<div class="actions"><button class="btn primary" data-mact="close">关闭</button></div>'
    );
  }

  // 窗口左上角菜单「手机 App…」：显示局域网地址与配对码，可开 / 关连接
  // 把 Unix 秒格式化成 datetime-local 输入框需要的本地时间（精确到分钟）
  function fmtDateTimeInput(ts) {
    const d = new Date((Number(ts) || 0) * 1000);
    if (isNaN(d.getTime())) return '';
    const p = (n) => String(n).padStart(2, '0');
    return d.getFullYear() + '-' + p(d.getMonth() + 1) + '-' + p(d.getDate()) + 'T' + p(d.getHours()) + ':' + p(d.getMinutes());
  }

  // 把剩余秒数格式化成「x 天 x 小时 x 分钟」；已过期返回空串
  function fmtRemain(sec) {
    sec = Math.floor(Number(sec) || 0);
    if (sec <= 0) return '';
    const d = Math.floor(sec / 86400);
    const h = Math.floor((sec % 86400) / 3600);
    const m = Math.floor((sec % 3600) / 60);
    if (d > 0) return d + ' 天 ' + h + ' 小时 ' + m + ' 分钟';
    if (h > 0) return h + ' 小时 ' + m + ' 分钟';
    return Math.max(1, m) + ' 分钟';
  }

  // 手机 App 弹窗里的「已连接设备记录」：每台配对过的手机一条
  // 上方是水平设备 tab（点哪个看哪个），下方只展示当前选中设备详情。
  // 状态：在线 / 已过期（有效期到了）/ 已断开（PC 单独断开过）/ 离线（手机退出或网络断开）
  function mobileDevicesHTML(devices) {
    const list = Array.isArray(devices) ? devices : [];
    if (!list.length) {
      S.mobileDevTab = 0; S.mobileEdit = 0; S.mobileDelete = 0;
      return '<div class="mdev-empty">还没有手机连接过。手机配对成功后，这里会记下设备名称、IP 和连接时间。</div>';
    }
    const stOf = (d) => {
      if (d && d.revoked) return { key: 'off', label: '已断开' };
      if (d && d.expired) return { key: 'warn', label: '已过期' };
      if (d && d.online) return { key: 'on', label: '在线' };
      return { key: 'idle', label: '离线' };
    };
    // 当前选中的设备 tab 不在了（例如刚被删除）就回到第一台
    let sel = list.find((d) => Number((d && d.id) || 0) === Number(S.mobileDevTab || 0));
    if (!sel) {
      sel = list[0];
      S.mobileDevTab = Number(sel.id || 0);
      S.mobileEdit = 0;
      S.mobileDelete = 0;
    }
    const tabs = '<div class="mdev-tabs" role="tablist" aria-label="已连接设备">' + list.map((d) => {
      const tid = Number((d && d.id) || 0);
      const tname = (d && d.name) || 'Android 手机';
      const st = stOf(d);
      const on = tid === Number(S.mobileDevTab);
      return '<button type="button" role="tab" aria-selected="' + (on ? 'true' : 'false') +
        '" class="mdev-tab' + (on ? ' on' : '') + '" data-mact="mobile-dev-tab" data-id="' + tid +
        '" title="' + esc(tname) + ' · ' + st.label + '">' +
        '<span class="mdev-tab-dot st-' + st.key + '"></span>' +
        '<span class="mdev-tab-name">' + esc(tname) + '</span>' +
      '</button>';
    }).join('') + '</div>';

    const d = sel;
    const now = Math.floor(Date.now() / 1000);
    const id = Number((d && d.id) || 0);
    const name = (d && d.name) || 'Android 手机';
    const model = (d && d.model && d.model !== name) ? d.model : '';
    const meta = [model, d && d.os].filter(Boolean).join(' · ');
    const revoked = !!(d && d.revoked);
    const expired = !!(d && d.expired);
    const online = !!(d && d.online);
    let badge = '<span class="mdev-badge">离线</span>';
    if (revoked) badge = '<span class="mdev-badge off">已断开</span>';
    else if (expired) badge = '<span class="mdev-badge warn">已过期</span>';
    else if (online) badge = '<span class="mdev-badge on">在线</span>';

    const exp = Number((d && d.expiresAt) || 0);
    let expLine = '';
    if (exp > 0) {
      const remain = exp - now;
      expLine = '<div class="mdev-exp">有效期至 ' + esc(fmtDateTime(exp)) +
        (revoked ? ' · 已断开' : (expired ? ' · 已过期' : ' · 剩余 ' + esc(fmtRemain(remain)))) + '</div>';
    } else {
      expLine = '<div class="mdev-exp">未设置有效期</div>';
    }
    let stateLine = '';
    if (revoked) stateLine = '<div class="mdev-state">已断开连接，手机需重新输入配对码配对。</div>';
    else if (expired) stateLine = '<div class="mdev-state">连接已过期，修改有效期为将来时间后手机可自动恢复。</div>';
    else if (!online) stateLine = '<div class="mdev-state">手机 App 当前离线（已退出或网络断开），重新打开 App 会自动上线；只有在线状态才能断开连接。</div>';

    const editing = S.mobileEdit === id;
    const editBox = editing
      ? '<div class="mdev-edit">' +
          '<input class="input" type="datetime-local" id="mdev-exp-' + id + '" value="' + esc(fmtDateTimeInput(exp || (now + 7 * 86400))) + '">' +
          '<button class="btn tiny primary" data-mact="mobile-set-exp" data-id="' + id + '">保存</button>' +
          '<button class="btn tiny" data-mact="mobile-exp-cancel">取消</button>' +
        '</div>'
      : '';
    const kickDisabled = online ? '' : ' disabled title="只有在线状态的手机才能断开连接"';
    const deleting = S.mobileDelete === id;
    const delBox = '<div class="mdev-del">' +
        '<div class="mdev-del-q">删除「' + esc(name) + '」的连接记录？删除后这条记录立即消失、不再显示，手机需要重新输入配对码配对成功后才会重新出现。</div>' +
        '<div class="mdev-del-act">' +
          '<button class="btn tiny danger" data-mact="mobile-delete-yes" data-id="' + id + '" data-name="' + esc(name) + '">确认删除</button>' +
          '<button class="btn tiny" data-mact="mobile-delete-no">取消</button>' +
        '</div>' +
      '</div>';
    const actions = deleting ? delBox : '<div class="mdev-actions">' +
        '<button class="btn tiny" data-mact="mobile-edit-exp" data-id="' + id + '">修改有效期</button>' +
        '<button class="btn tiny danger" data-mact="mobile-disconnect" data-id="' + id + '" data-name="' + esc(name) + '"' + kickDisabled + '>断开连接</button>' +
        '<button class="btn tiny mdev-del-btn" data-mact="mobile-delete" data-id="' + id + '" data-name="' + esc(name) + '" title="删除这台设备的连接记录">删除设备</button>' +
      '</div>';

    return tabs +
      '<div class="mdev-pane" role="tabpanel">' +
        '<div class="mdev" data-id="' + id + '">' +
          '<div class="mdev-top"><span class="mdev-name">' + esc(name) + '</span>' + badge + '</div>' +
          (meta ? '<div class="mdev-meta">' + esc(meta) + '</div>' : '') +
          '<div class="mdev-meta">IP ' + esc((d && d.ip) || '—') + ' · 已连接 ' + fmtNum((d && d.pairCount) || 1) + ' 次</div>' +
          expLine + stateLine +
          '<div class="mdev-times">最近连接 ' + esc(fmtDateTime(d && d.lastPairedAt)) +
            ' · 最近活跃 ' + esc(fmtDateTime(d && d.lastSeenAt)) + '</div>' +
          editBox + actions +
        '</div>' +
      '</div>';
  }

  // 配对码默认隐藏中间四位（如 6****1），点小眼睛显示/隐藏
  function maskPair(code) {
    const s = String(code || '');
    if (!s) return '—';
    if (s.length <= 2) return s;
    if (s.length === 6) return s.slice(0, 1) + '****' + s.slice(5);
    return s.slice(0, 1) + '*'.repeat(Math.max(1, s.length - 2)) + s.slice(s.length - 1);
  }

  // 手机弹窗开着时：每 3 秒 + 收到 mobile:heartbeat 事件时刷新设备在线状态（正在改有效期时不打断输入）
  async function refreshMobileLive(force) {
    if (!modalIs('mobile')) return;
    if (S.mobileEdit && !force) return;
    let info = null;
    try { info = await api('GetMobileAPIInfo'); } catch (e) { return; }
    if (!info || !modalIs('mobile')) return;
    if (S.mobileEdit && !force) return;
    S.mobileInfo = info;
    const listEl = document.getElementById('mdevList');
    if (listEl) listEl.innerHTML = mobileDevicesHTML(info.devices);
    const titleEl = document.getElementById('mdevStatusTitle');
    if (titleEl) titleEl.textContent = info.running ? '连接已开启，等待手机连接' : '连接还没开启';
    const codeEl = document.getElementById('pairCodeText');
    if (codeEl) codeEl.textContent = S.mobileShowPair ? (info.pair || '—') : maskPair(info.pair);
  }
  function stopMobileLive() {
    if (S.mobileLiveTimer) { clearInterval(S.mobileLiveTimer); S.mobileLiveTimer = 0; }
  }
  function startMobileLive() {
    stopMobileLive();
    S.mobileLiveTimer = setInterval(() => { refreshMobileLive(); }, 3000);
  }

  async function mobileModal() {
    return openHub('mobile');
  }

  async function renderMobilePane() {
    let info = { running: false, ip: '', port: 0, pair: '', url: '', hint: '', error: '', devices: [] };
    try { info = (await api('GetMobileAPIInfo')) || info; } catch (e) { /* 拿不到就显示空 */ }
    if (!modalIs('mobile')) return;
    S.mobileInfo = info;
    const running = !!info.running;
    const showPair = !!S.mobileShowPair;
    const pairTip = showPair ? '隐藏配对码' : '显示配对码';
    let addr = info.url || '—';
    // 模拟器调试时手机端要用 10.0.2.2 访问宿主机，这里顺手提示一句
    const tip = '用 Android 手机连同一个 Wi-Fi，在 App 里填下面的地址和配对码，就能浏览这里管理的文件夹、把照片视频传进来、把文件下载到手机。';
    renderHubPane(
      '<h3>手机 App</h3>' +
      '<div class="set-block">' +
        '<div class="set-title" id="mdevStatusTitle">' + (running ? '连接已开启，等待手机连接' : '连接还没开启') + '</div>' +
        '<div class="set-desc">' + tip + '</div>' +
        '<div class="set-path"><span class="p">' + esc(addr) + '</span></div>' +
        '<div class="pair-row">' +
          '<span class="pair-label">配对码</span>' +
          '<span class="pair-code' + (showPair ? '' : ' masked') + '" id="pairCodeText">' + esc(showPair ? (info.pair || '—') : maskPair(info.pair)) + '</span>' +
          '<button type="button" class="pair-eye" id="pairEyeBtn" data-mact="mobile-toggle-pair" title="' + pairTip + '" aria-label="' + pairTip + '">' + icon(showPair ? 'eyeOff' : 'eye', 17) + '</button>' +
        '</div>' +
        '<div class="set-hint">6 位数字，默认隐藏中间四位；配对成功后自动刷新</div>' +
        (info.hint ? '<div class="set-hint">' + esc(info.hint) + '</div>' : '') +
        (info.error ? '<div class="set-hint">' + esc(info.error) + '</div>' : '') +
      '</div>' +
      '<div class="set-block">' +
        '<div class="set-title">已连接设备记录</div>' +
        '<div class="set-desc">手机配对成功时自动记录；每台设备默认连接有效期 7 天。手机 App 每 15 秒发一次心跳，启动和退出时也会立即发一次，在线状态会实时更新；只有在线状态的设备才能点「断开连接」。点击上方设备标签可以在不同设备之间切换查看，也可以单独修改有效期或删除设备记录。</div>' +
        '<div class="mdev-list" id="mdevList">' + mobileDevicesHTML(info.devices) + '</div>' +
      '</div>' +
      '<div class="actions">' +
        (running
          ? '<button class="btn" data-mact="mobile-stop">关闭连接</button>'
          : '<button class="btn primary" data-mact="mobile-start">开启手机 App 连接</button>') +
        '<span class="grow"></span><button class="btn primary" data-mact="close">关闭</button>' +
      '</div>'
    );
    startMobileLive();
  }

  function settingsModal() {
    return openHub('settings');
  }

  function renderSettingsPane() {
    if (!modalIs('settings')) return;
    const st = (S.boot && S.boot.settings) || {};
    const sizes = [30, 60, 100, 150, 200];
    if (!sizes.includes(S.pageSize)) sizes.push(S.pageSize);
    sizes.sort((a, b) => a - b);
    const opts = sizes.map((n) => '<option value="' + n + '"' + (n === S.pageSize ? ' selected' : '') + '>' + n + ' 个</option>').join('');
    renderHubPane(
      '<h3>设置</h3>' +
      '<div class="set-block">' +
        '<div class="set-title">数据存放目录</div>' +
        '<div class="set-desc">数据库（文件档案、文件夹、分类、设置）、缩略图缓存、插件和日志都放在这里。<b>默认就在软件所在目录</b>，整个文件夹拷走数据也跟着走；也可以整体搬到别的盘，搬完需要重启。</div>' +
        '<div class="set-path"><span class="p" id="setDataDir">' + esc(st.dataDir || '—') + '</span>' +
          '<button class="btn tiny" data-mact="open-datadir">打开</button>' +
          '<button class="btn tiny" data-mact="change-datadir">更改…</button></div>' +
        '<div class="set-hint" id="setDirHint">当前占用约 —</div>' +
      '</div>' +
      '<div class="set-block">' +
        '<div class="set-title">每页显示数量</div>' +
        '<div class="set-desc">列表一屏加载多少个文件，翻到底部会自动接着加载。接管几万个文件的目录建议用 60~100。</div>' +
        '<div class="set-row"><select class="select" id="setPageSize">' + opts + '</select>' +
          '<span class="set-hint" style="margin:0">改完立即生效</span></div>' +
      '</div>' +
      '<div class="set-hint">版本 v' + esc(st.version || '—') +
        (st.ffmpeg ? ' · 视频封面已启用' : ' · 视频封面需 ffmpeg') +
        (st.mpv ? ' · 内置播放器可用' : ' · 未找到 mpv') + '</div>' +
      '<div class="actions"><button class="btn primary" data-mact="close">关闭</button></div>'
    );
    api('DataDirInfo').then((d) => {
      if (!modalIs('settings')) return;
      const h = el('setDirHint');
      if (h && d) h.textContent = '当前占用 ' + fmtSize(d.bytes || 0) + '（' + fmtNum(d.files || 0) + ' 个文件）';
    }).catch(() => {});
  }

  // 选好新目录后先让用户看一眼，再动手；迁移期间显示遮罩
  async function changeDataDir() {
    let dir = '';
    try {
      dir = await api('ChooseDataDir');
    } catch (e) { toast(e.message || '打开选择器失败', 'err'); return; }
    if (!dir) return;
    S.modal = { type: 'migrate', dir };
    openModal(
      '<h3>把数据搬到新位置</h3>' +
      '<p class="desc">会把当前的数据库（文件档案、文件夹、分类、设置）和缩略图缓存完整复制到下面这个位置，校验通过后切换过去。</p>' +
      '<div class="set-path" style="margin-bottom:12px"><span class="p">' + esc(dir) + '</span></div>' +
      '<p class="desc">新目录必须是空目录。复制期间请不要关闭软件；完成后需要重启生效。<b>原目录会原样保留</b>，确认新位置一切正常后再自己删除。</p>' +
      '<div class="actions"><button class="btn" data-mact="close">取消</button>' +
      '<button class="btn primary" data-mact="do-migrate">开始迁移</button></div>'
    );
  }

  async function doMigrate(node) {
    const dir = S.modal && S.modal.dir;
    if (!dir) return;
    if (node) { node.disabled = true; node.textContent = '正在迁移（含插件）…'; }
    try {
      const r = await api('MigrateDataDir', dir);
      S.modal = { type: 'migrated', dir: r.dir, oldDir: r.oldDir };
      openModal(
        '<h3>迁移完成</h3>' +
        '<p class="desc">已复制 <b>' + fmtNum(r.count) + '</b> 条档案、共 ' + fmtSize(r.bytes || 0) + ' 到新目录（缩略图缓存和 mpv / ffmpeg 插件也一起搬过去了），并已切换过去。重启软件后开始使用新位置。</p>' +
        '<div class="set-path" style="margin-bottom:10px"><span class="p">' + esc(r.dir) + '</span></div>' +
        '<p class="desc">原目录（' + esc(r.oldDir) + '）没有删除，还留着一份完整数据，确认新位置没问题后可以手动删掉。</p>' +
        '<div class="actions"><button class="btn" data-mact="close">稍后自己重启</button>' +
        '<button class="btn primary" data-mact="restart-app">立即重启</button></div>'
      );
    } catch (e) {
      toast((e && e.message) ? e.message : '迁移失败', 'err');
      if (node) { node.disabled = false; node.textContent = '开始迁移'; }
    }
  }

  /* ---------------- 离线授权 ---------------- */
  const LICENSE_TICK_MS = 60 * 1000;
  const LICENSE_POPUP_LIMIT = 30;
  const LICENSE_UNAUTH_LIMIT_SEC = 10 * 60;
  let licWatchTimer = 0;
  let licCountdownTimer = 0;
  let licLockTimer = 0;

  // 授权页是否处于「已锁定、不可关闭」状态
  function licenseLockActive() {
    return !!(S.modal && (S.modal.type === 'license' || S.modal.type === 'hub') && S.lic && S.lic.locked);
  }

  function licenseLockTip() {
    return '授权窗口已锁定，必须完成授权后才能关闭并继续使用软件';
  }

  async function copyToClipboard(text) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch (e) { /* 再试 execCommand 兜底 */ }
    try {
      const ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      const ok = document.execCommand('copy');
      ta.remove();
      return ok;
    } catch (e) { return false; }
  }

  // 与后端 core.FormatRemain 同一套规则：365 天=1 年，从第一个非零单位开始，后面单位都保留
  function fmtRemain(sec) {
    sec = Math.floor(sec);
    if (sec <= 0) return '0 秒';
    const units = [
      ['年', 365 * 24 * 3600],
      ['天', 24 * 3600],
      ['小时', 3600],
      ['分钟', 60],
      ['秒', 1]
    ];
    let started = false;
    const out = [];
    for (const [name, size] of units) {
      const n = Math.floor(sec / size);
      if (n > 0 || started) {
        started = true;
        out.push(n + ' ' + name);
      }
      sec -= n * size;
    }
    return out.join(' ') || '0 秒';
  }

  function stopLicenseCountdown() {
    if (licCountdownTimer) {
      clearInterval(licCountdownTimer);
      licCountdownTimer = 0;
    }
  }

  function startLicenseCountdown() {
    stopLicenseCountdown();
    const info = S.lic && S.lic.info;
    if (!info || !info.authorized || info.permanent) return;
    licCountdownTimer = setInterval(() => {
      const cur = S.lic && S.lic.info;
      if (!modalIs('license') || !cur || !cur.authorized) {
        stopLicenseCountdown();
        return;
      }
      const left = cur.expiry - Math.floor(Date.now() / 1000);
      const node = document.getElementById('liRemain');
      if (left > 0) {
        if (node) node.textContent = fmtRemain(left);
        return;
      }
      if (node) node.textContent = '已过期';
      stopLicenseCountdown();
      // 过期后按后端重新算一遍状态（会显示「授权已过期」）
      api('GetLicenseInfo').then((n) => {
        if (modalIs('license')) paintLicense(n, null);
      }).catch(() => {});
    }, 1000);
  }

  function stopLicenseLockWatch() {
    if (licLockTimer) {
      clearInterval(licLockTimer);
      licLockTimer = 0;
    }
  }

  // 未授权 / 授权过期满 10 分钟时，即使授权页一直开着也要就地锁定（不用等下一分钟轮询）
  function startLicenseLockWatch() {
    stopLicenseLockWatch();
    const info = S.lic && S.lic.info;
    if (!info || info.authorized || (S.lic && S.lic.locked)) return;
    let remainSec = Number(info.lockRemainSeconds);
    if (!isFinite(remainSec) || remainSec < 0) remainSec = LICENSE_UNAUTH_LIMIT_SEC;
    const deadline = Date.now() + remainSec * 1000;
    licLockTimer = setInterval(() => {
      if (!S.lic) { stopLicenseLockWatch(); return; }
      if (S.lic.locked) { stopLicenseLockWatch(); return; }
      if (Date.now() < deadline) return;
      stopLicenseLockWatch();
      const cur = S.lic.info || {};
      if (cur.authorized) return;
      S.lic.locked = true;
      if (modalIs('license')) {
        applyLicenseLockUI();
      } else {
        // 10 分钟到点时即使授权页关着/开着别的页面，也强制弹出锁定的授权页
        const lockedInfo = Object.assign({}, cur, { authorized: false, locked: true });
        licenseModal(lockedInfo);
      }
      toast('授权窗口已锁定，必须完成授权后才能关闭并继续使用软件', 'err');
    }, 1000);
  }

  // 锁定后隐藏授权页上所有关闭入口，显示锁定提示；授权通过后恢复
  function applyLicenseLockUI() {
    const locked = !!(S.lic && S.lic.locked);
    document.querySelectorAll('[data-lic-close]').forEach((n) => { n.style.display = locked ? 'none' : ''; });
    document.querySelectorAll('.hub-tab').forEach((n) => {
      const off = locked && n.dataset.tab !== 'license';
      n.classList.toggle('disabled', off);
      if (off) n.setAttribute('aria-disabled', 'true'); else n.removeAttribute('aria-disabled');
    });
    const tip = document.getElementById('licLockedTip');
    if (tip) tip.style.display = locked ? '' : 'none';
  }

  function paintLicense(info, justVerified) {
    if (!S.lic) S.lic = {};
    const cur = info || {};
    S.lic.info = cur;
    const popupCount = Number(cur.popupCount) || 0;
    const unauthSec = Number(cur.unauthSeconds) || 0;
    S.lic.locked = !cur.authorized && !!(cur.locked || popupCount > LICENSE_POPUP_LIMIT || unauthSec >= LICENSE_UNAUTH_LIMIT_SEC);
    applyLicenseLockUI();
    const mEl = document.getElementById('licMachine');
    if (mEl) mEl.textContent = cur.machine || '读取失败';
    const copyBtn = document.getElementById('licCopyBtn');
    if (copyBtn) copyBtn.disabled = !cur.machine;
    if (cur.softwareId) {
      const s = document.getElementById('licSoft');
      if (s) s.textContent = cur.softwareId + (cur.softwareName ? '（' + cur.softwareName + '）' : '');
    }
    const hint = document.getElementById('licHwHint');
    if (hint) {
      let tip = '';
      if (!cur.machine) tip = cur.hardwareError ? ('本机硬件读取失败：' + cur.hardwareError) : '读不到本机机器码，请点关闭后重试';
      else if (cur.hardwareNote) tip = cur.hardwareNote;
      if (tip) { hint.textContent = tip; hint.hidden = false; } else { hint.hidden = true; }
    }

    const panel = document.getElementById('licInfoPanel');
    if (panel) panel.hidden = !cur.authorized;
    // 自助授权提示只在未授权或授权过期时出现；已授权（有效且未过期）不再提醒
    const selfBox = document.getElementById('licSelf');
    if (selfBox) selfBox.style.display = cur.authorized ? 'none' : '';
    const descEl = document.getElementById('licDesc');
    if (descEl) descEl.textContent = cur.authorized ? LIC_DESC_OK : LIC_DESC_UNAUTH;
    if (cur.authorized) {
      const set = (id, v) => { const n = document.getElementById(id); if (n) n.textContent = v || '—'; };
      // 软件标识 / 软件名称 / 本机机器码已在「本机信息」里展示，这里只列授权时间信息
      set('liStart', cur.issuedText);
      set('liExpiry', cur.expiryText);
      set('liRemain', cur.remainText);
    }

    const msg = document.getElementById('licMsg');
    if (msg) {
      let text = '';
      let cls = 'lic-msg';
      if (cur.authorized) {
        cls += ' ok';
        text = justVerified ? '✓ 授权验证通过' : '✓ 当前已授权';
        if (justVerified && cur.warning) text += '（' + cur.warning + '）';
      } else if (cur.reason) {
        cls += justVerified ? '' : ' warn';
        text = (justVerified ? '✗ 验证未通过：' : '') + cur.reason;
      }
      if (text) {
        msg.className = cls;
        msg.textContent = text;
        msg.hidden = false;
      } else {
        msg.hidden = true;
      }
    }
    startLicenseCountdown();
    startLicenseLockWatch();
  }

  // 授权页说明：已授权只说明保存位置；未授权 / 授权过期才引导去自助授权
  const LIC_DESC_OK = '授权信息会保存在本机，重启仍有效。';
  const LIC_DESC_UNAUTH = '把本机机器码发给授权方换取授权码，粘贴到下面点「验证」；也可以按下方「自助授权」入口自己获取授权码。验证通过后授权信息会保存在本机，重启仍有效。';

  function licensePaneHTML(initialLocked, initialAuthorized) {
    const closeStyle = initialLocked ? ' style="display:none"' : '';
    const selfStyle = initialAuthorized ? ' style="display:none"' : '';
    return '<div class="mhead"><h3>软件授权</h3><button class="close" data-mact="close" data-lic-close' + closeStyle + '>' + icon('close', 16) + '</button></div>' +
      '<p class="desc" id="licDesc">' + (initialAuthorized ? LIC_DESC_OK : LIC_DESC_UNAUTH) + '</p>' +
      '<div class="lic-self" id="licSelf"' + selfStyle + '>' +
        '<div class="lic-self-t">' + icon('cloud', 14) + ' 自助授权</div>' +
        '<div class="lic-self-text">可以前往 <b>https://pdshow.cn</b> 网站，点击进入「软件工具授权」这个产品，点击「演示环境」即可打开自助授权页面。</div>' +
        '<div class="lic-self-act"><button class="btn tiny primary" data-mact="lic-selfsite" id="licSelfSiteBtn">前往 https://pdshow.cn</button></div>' +
      '</div>' +
      '<div class="lic-panel">' +
        '<div class="lic-head">本机信息</div>' +
        '<div class="lic-rows">' +
          '<div class="lic-row"><span class="k">软件标识</span><b class="mono" id="licSoft">yourfilesystem（只为你管理）</b></div>' +
          '<div class="lic-row"><span class="k">本机机器码</span><b class="mono" id="licMachine">读取中…</b>' +
            '<span class="grow"></span><button class="btn tiny" data-mact="lic-copy" id="licCopyBtn" disabled>复制</button></div>' +
        '</div>' +
        '<div class="lic-tip" id="licHwHint" hidden></div>' +
      '</div>' +
      '<div class="lic-panel ok" id="licInfoPanel" hidden>' +
        '<div class="lic-head">' + icon('check', 14) + ' 授权信息</div>' +
        '<div class="lic-rows">' +
          '<div class="lic-row"><span class="k">授权开始时间</span><b id="liStart">—</b></div>' +
          '<div class="lic-row"><span class="k">截止时间</span><b id="liExpiry">—</b></div>' +
          '<div class="lic-row"><span class="k">剩余时间</span><b id="liRemain">—</b></div>' +
        '</div>' +
      '</div>' +
      '<div class="lic-msg" id="licMsg" hidden></div>' +
      '<div class="lic-locked" id="licLockedTip"' + (initialLocked ? '' : ' style="display:none"') + '>授权窗口已锁定，必须完成授权后才能关闭并继续使用软件。</div>' +
      '<label class="lic-label" for="licCode">授权码</label>' +
      '<textarea class="lic-code" id="licCode" rows="3" spellcheck="false" placeholder="把授权方发来的授权码整段粘贴到这里"></textarea>' +
      '<div class="actions"><button class="btn" data-mact="close" data-lic-close' + closeStyle + '>关闭</button>' +
      '<button class="btn primary" data-mact="lic-verify" id="licVerifyBtn">验证</button>' +
      '<button class="btn" data-mact="lic-contact" id="licContactBtn">联系他</button></div>';
  }

  async function licenseModal(prefetched) {
    return openHub('license', { licensePrefetched: prefetched });
  }

  async function renderLicensePane(prefetched) {
    if (!modalIs('license')) return;
    const prevLocked = !!(S.lic && S.lic.locked);
    const initialLocked = prevLocked || !!(prefetched && prefetched.locked);
    S.lic = { info: prefetched || null, locked: initialLocked, allowOpen: true };
    stopLicenseCountdown();
    stopLicenseLockWatch();
    renderHubPane(licensePaneHTML(initialLocked, !!(prefetched && prefetched.authorized)));
    S.lic.allowOpen = false;
    applyLicenseLockUI();
    let info = prefetched;
    if (!info) {
      try { info = await api('GetLicenseInfo'); }
      catch (e) {
        info = {
          softwareId: 'yourfilesystem',
          softwareName: '只为你管理',
          authorized: false,
          locked: prevLocked,
          reason: (e && e.message) || '读取授权状态失败'
        };
      }
    }
    if (!modalIs('license')) return; // 读取期间用户已切走
    paintLicense(info, null);
  }

  async function fetchLicenseInfo() {
    try { return await api('GetLicenseInfo'); }
    catch (e) {
      return {
        softwareId: 'yourfilesystem',
        softwareName: '只为你管理',
        authorized: false,
        reason: (e && e.message) || '读取授权状态失败'
      };
    }
  }

  // 后端自动弹窗计数：未授权 / 过期每次自动弹出 +1，超过 30 次或未授权满 10 分钟即锁定
  async function recordLicensePopup(fallback) {
    try {
      const r = await api('RecordLicensePopup');
      if (r && typeof r === 'object') return r;
    } catch (e) { /* 后端不可用时按本地规则兜底，不让弹窗卡住 */ }
    const base = fallback || {};
    const count = (Number(base.popupCount) || 0) + 1;
    const unauthSec = Number(base.unauthSeconds) || 0;
    return Object.assign({}, base, {
      popupCount: count,
      locked: count > LICENSE_POPUP_LIMIT || unauthSec >= LICENSE_UNAUTH_LIMIT_SEC
    });
  }

  // 未授权时：启动先弹一次授权页，之后每 1 分钟检查一次，仍未授权就再弹；
  // 每次自动弹出都会累计次数，超过 30 次或未授权满 10 分钟后窗口锁死，必须授权才能继续使用。
  async function initLicenseWatch() {
    const info = await fetchLicenseInfo();
    if (!S.modal && !(info && info.authorized)) {
      const counted = await recordLicensePopup(info);
      if (!S.modal) licenseModal(counted);
    }
    if (licWatchTimer) clearInterval(licWatchTimer);
    licWatchTimer = setInterval(async () => {
      const st = await fetchLicenseInfo();
      if (st && st.authorized) return;
      if (S.modal && modalIs('license')) return; // 授权页正开着，不冲掉正在粘贴的授权码
      const counted = await recordLicensePopup(st);
      licenseModal(counted);
    }, LICENSE_TICK_MS);
  }

  /* ---------------- modal / 统一弹窗（设置与工具） ---------------- */
  // 当前弹窗是不是某个功能页：旧弹窗 type === 功能名；整合后是 hub 弹窗里的当前 tab
  function modalIs(t) {
    if (!S.modal) return false;
    if (S.modal.type === 'hub') return S.modal.tab === t;
    return S.modal.type === t;
  }

  function hubTabMeta(id) {
    return HUB_TABS.find((t) => t.id === id) || HUB_TABS[0];
  }

  function hubShellHTML() {
    const ver = (S.boot && S.boot.settings && S.boot.settings.version) || '';
    return '<div class="hub">' +
      '<aside class="hub-side">' +
        '<div class="hub-side-head">' +
          '<div class="hub-side-title">设置与工具</div>' +
          '<div class="hub-side-sub">只为你管理' + (ver ? ' · v' + esc(ver) : '') + '</div>' +
        '</div>' +
        '<div class="hub-tabs">' +
          HUB_TABS.map((t) =>
            '<button type="button" class="hub-tab" data-mact="hub-tab" data-tab="' + t.id + '">' +
              '<span class="hi">' + icon(t.icon, 17) + '</span><span>' + esc(t.label) + '</span>' +
            '</button>'
          ).join('') +
        '</div>' +
        '<div class="hub-side-foot">8 项功能 · 一个窗口</div>' +
      '</aside>' +
      '<section class="hub-main">' +
        '<div class="hub-head">' +
          '<div class="hub-head-t"><span class="hub-head-ico" id="hubHeadIco"></span><h3 id="hubTitle">—</h3></div>' +
          '<button type="button" class="hub-close" data-mact="close" data-lic-close title="关闭（Esc）">' + icon('close', 16) + '</button>' +
        '</div>' +
        '<div class="hub-body" id="hubBody"><div id="hubBodyIn"></div></div>' +
      '</section>' +
    '</div>';
  }

  function paintHubChrome() {
    if (!S.modal || S.modal.type !== 'hub') return;
    const meta = hubTabMeta(S.modal.tab);
    document.querySelectorAll('.hub-tab').forEach((b) => {
      const on = b.dataset.tab === meta.id;
      b.classList.toggle('on', on);
      if (on) b.setAttribute('aria-current', 'page'); else b.removeAttribute('aria-current');
    });
    const title = document.getElementById('hubTitle');
    if (title) title.textContent = meta.label;
    const ico = document.getElementById('hubHeadIco');
    if (ico) ico.innerHTML = icon(meta.icon, 17);
  }

  // 只替换右侧内容区，左侧垂直 tab 和标题栏保持不动
  function renderHubPane(html) {
    const box = document.getElementById('hubBodyIn');
    if (box) box.innerHTML = html;
    const body = document.getElementById('hubBody');
    if (body) body.scrollTop = 0;
    if (S.modal && S.modal.type === 'hub' && S.modal.tab === 'license') applyLicenseLockUI();
  }

  // 打开统一弹窗：tab 默认 settings（侧栏「设置」按钮走这里）
  async function openHub(tab, opts) {
    opts = opts || {};
    if (!HUB_TABS.some((t) => t.id === tab)) tab = 'settings';
    const locked = !!(S.lic && S.lic.locked);
    if (locked && tab !== 'license' && !opts.fromLicense) tab = 'license';
    const wasHub = !!(S.modal && S.modal.type === 'hub');
    const prevTab = wasHub ? S.modal.tab : '';
    if (prevTab === 'mobile' && tab !== 'mobile') { stopMobileLive(); S.mobileShowPair = false; S.mobileEdit = 0; S.mobileDelete = 0; S.mobileDevTab = 0; }
    if (tab === 'mobile' && prevTab !== 'mobile') { S.mobileShowPair = false; S.mobileEdit = 0; S.mobileDelete = 0; S.mobileDevTab = 0; } // 每次进来默认隐藏中间四位
    if (prevTab === 'license' && tab !== 'license') stopLicenseCountdown();
    if (opts.fromLicense) S.hubFromLicense = true;
    else if (!(wasHub && prevTab === 'follow' && tab === 'follow')) S.hubFromLicense = false;
    if (wasHub && document.getElementById('hubBodyIn')) {
      S.modal.tab = tab;
      paintHubChrome();
    } else {
      S.modal = { type: 'hub', tab, fromLicense: !!opts.fromLicense };
      const allow = !!(S.lic && S.lic.allowOpen);
      if (S.lic) S.lic.allowOpen = true; // 授权页被锁定强制打开时也要能弹出来
      const ok = openModal(hubShellHTML(), 'hubw');
      if (S.lic) S.lic.allowOpen = allow;
      if (!ok) return;
      paintHubChrome();
    }
    await renderHubTab(tab, opts);
  }

  async function renderHubTab(tab, opts) {
    opts = opts || {};
    if (tab === 'settings') { renderSettingsPane(); return; }
    if (tab === 'license') { await renderLicensePane(opts.licensePrefetched); return; }
    if (tab === 'mobile') { await renderMobilePane(); return; }
    if (tab === 'plugins') { await renderPluginsPane(); return; }
    if (tab === 'download') { renderDownloadModal(); loadDlSubs(); refreshDlHistory(); return; }
    if (tab === 'junk') { await renderJunkPane(); return; }
    if (tab === 'follow') { renderHubPane(followPaneHTML()); return; }
    if (tab === 'about') { await renderAboutPane(); return; }
  }

  function openModal(html, cls) {
    // 授权页已锁定：禁止被其他弹窗覆盖
    if (S.lic && S.lic.locked && !S.lic.allowOpen) {
      S.modal = { type: 'license' };
      return false;
    }
    el('modalRoot').innerHTML = '<div class="modal-mask" id="modalMask"><div class="modal ' + (cls || '') + '">' + html + '</div></div>';
    return true;
  }

  function closeModal() {
    // 从授权页点「联系他」切到关注页后，关闭时回到授权页（保留已填的授权码，锁定状态也一样）
    if (S.modal && S.modal.type === 'hub' && S.modal.tab === 'follow' && S.hubFromLicense && S.lic) {
      const draft = S.hubLicDraft || '';
      S.hubFromLicense = false;
      licenseModal(S.lic.info).then(() => {
        const ta = document.getElementById('licCode');
        if (ta && draft && !ta.value) ta.value = draft;
      });
      return true;
    }
    if (licenseLockActive()) {
      toast(licenseLockTip(), 'err');
      return false;
    }
    stopMobileLive();
    S.mobileShowPair = false;
    S.mobileEdit = 0;
    S.mobileDelete = 0;
    S.mobileDevTab = 0;
    S.hubFromLicense = false;
    S.hubLicDraft = '';
    stopUpPolling();
    S.up.dirId = 0;
    stopLicenseCountdown();
    // 注意：不停止 licLockTimer——未授权时就算关了授权页，满 10 分钟仍要强制弹出锁定窗口
    el('modalRoot').innerHTML = '';
    S.modal = null;
    S.pickCats.clear();
    return true;
  }

  // 分类不再用颜色区分（界面统一用图标），这里保留空定义只为兼容旧引用
  const COLORS = [];

  // parent 传入时是"在该分类下新建子分类"
  function categoryModal(existing, parent) {
    const isEdit = !!existing;
    const pid = parent ? parent.id : 0;
    S.modal = { type: 'category', id: isEdit ? existing.id : 0, parentID: isEdit ? (existing.parentId || 0) : pid };
    const title = isEdit ? '编辑分类' : (parent ? '在「' + esc(parent.name) + '」下新建子分类' : '新建分类');
    openModal(
      '<h3>' + title + '</h3>' +
      '<p class="desc">分类只是给文件打标签，不会移动或复制文件。' +
        (parent ? '这是二级分类，下面不能再建分类了。' : '一个分类下面可以再建一层子分类，最多两级。') + '</p>' +
      '<input id="catName" type="text" maxlength="24" placeholder="例如：证件、合同、旅行照片" value="' + (isEdit ? esc(existing.name) : '') + '">' +
      '<div class="actions"><button class="btn" data-mact="close">取消</button>' +
      '<button class="btn primary" data-mact="save-category">' + (isEdit ? '保存' : '创建') + '</button></div>'
    );
    const input = el('catName');
    if (input) { input.focus(); input.select(); }
  }

  function folderModal(parent) {
    const base = parent || (S.boot.settings && S.boot.settings.exeDir) || '';
    S.modal = { type: 'folder', parent: base };
    openModal(
      '<h3>新建文件夹</h3>' +
      '<div class="fld-label">保存位置</div>' +
      '<div class="fld-path"><span class="fld-path-text" title="' + esc(base) + '">' + esc(base) + '</span>' +
        '<button class="btn tiny" data-mact="pick-parent">' + icon('folder', 12) + ' 更改</button></div>' +
      '<div class="fld-label">文件夹名称</div>' +
      '<input id="folderName" type="text" maxlength="60" placeholder="例如：2026 相机备份、家庭相册">' +
      '<p class="desc">会在上面这个位置下建一个空文件夹，之后进入它就能手机扫码上传。</p>' +
      '<div class="actions"><button class="btn" data-mact="close">取消</button>' +
      '<button class="btn primary" data-mact="save-folder">创建</button></div>'
    );
    const input = el('folderName');
    if (input) input.focus();
  }

  function pickCategoryModal(ids) {
    S.pickCats.clear();
    const targets = (ids && ids.length) ? ids.slice() : Array.from(S.selection);
    S.modal = { type: 'pick', ids: targets };
    const items = S.boot.categories.map((c) => {
      const sub = (c.parentId || 0) !== 0;
      return '<div class="pick-item ' + (sub ? 'sub' : '') + '" data-mact="toggle-pick" data-id="' + c.id + '">' +
        '<span class="checkbox">' + icon('check', 10) + '</span>' +
        '<span class="node-ico">' + icon(sub ? 'subfolder' : 'folder', 13) + '</span>' +
        '<span class="grow">' + esc(catPathLabel(c.id)) + '</span></div>';
    }).join('');
    openModal(
      '<h3>加入分类</h3><p class="desc">' + (targets.length > 1 ? '已选择 ' + targets.length + ' 个文件' : '「' + esc(fileNameOf(targets[0])) + '」') +
      '，勾选要加入的分类（可多选）。</p>' +
      '<div class="pick-list">' + (items || '<div class="muted" style="padding:10px;font-size:12px">还没有分类，请先在左侧新建</div>') + '</div>' +
      '<div class="actions"><button class="btn" data-mact="close">取消</button>' +
      '<button class="btn primary" data-mact="apply-pick">加入</button></div>'
    );
  }

  function fileNameOf(id) {
    const f = S.files.find((x) => x.id === id) || (S.detail && S.detail.id === id ? S.detail : null);
    return f ? f.name : '文件';
  }

  function confirmModal(opts) {
    S.modal = { type: 'confirm', action: opts.action, id: opts.id, ids: opts.ids || null };
    openModal(
      '<h3>' + esc(opts.title) + '</h3><p class="desc">' + opts.desc + '</p>' +
      (opts.checkbox ? '<label class="pick-item" style="border:1px solid var(--line);border-radius:9px" data-mact="toggle-flag">' +
        '<span class="checkbox" id="flagBox">' + icon('check', 10) + '</span><span class="grow">' + esc(opts.checkbox) + '</span></label>' : '') +
      '<div class="actions"><button class="btn" data-mact="close">取消</button>' +
      '<button class="btn ' + (opts.danger ? 'danger' : 'primary') + '" data-mact="confirm">' + esc(opts.okText || '确定') + '</button></div>'
    );
    S.modal.flag = false;
  }

  /* ---------------- actions ---------------- */
  function bindEvents() {
    el('backBtn').addEventListener('click', () => {
      // 从「重复文件」返回的是它所属的文件夹，而不是直接回总览
      if (isDups()) { setView('dir', S.view.id); return; }
      // 在子文件夹里时，返回上一层（到根目录再返回就是文件夹总览）
      if (S.view.scope === 'dir' && S.subPath) {
        const parts = S.subPath.split('/').filter(Boolean);
        parts.pop();
        gotoSub(parts.join('/'));
        return;
      }
      setView('folders', 0);
    });

    // 侧栏底部两个按钮：设置 / 连接手机APP（窗口菜单与侧栏空白右键菜单仍然保留同样入口）
    el('sideSettingsIco').innerHTML = icon('gear', 16);
    el('sideMobileIco').innerHTML = icon('phone', 16);
    el('sideSettings').addEventListener('click', () => {
      if (licenseLockActive()) { toast(licenseLockTip(), 'err'); return; }
      settingsModal();
    });
    el('sideMobile').addEventListener('click', () => {
      if (licenseLockActive()) { toast(licenseLockTip(), 'err'); return; }
      mobileModal();
    });

    // 分类栏右侧分割线：按住左右拖调整宽度，松手记住；双击恢复默认宽度
    (function initSidebarResize() {
      const KEY = 'ofy-sidebar-w';
      const DEFAULT_W = 246;
      const MIN_W = 180;
      const MAX_W = 520;
      const apply = (w) => {
        const vw = window.innerWidth || 1280;
        const max = Math.max(MIN_W, Math.min(MAX_W, vw - 480));
        const n = Math.round(Math.max(MIN_W, Math.min(max, Number(w) || DEFAULT_W)));
        document.documentElement.style.setProperty('--sidebar-w', n + 'px');
        return n;
      };
      const save = (w) => { try { localStorage.setItem(KEY, String(w)); } catch (err) { /* ignore */ } };
      let saved = 0;
      try { saved = Number(localStorage.getItem(KEY)) || 0; } catch (err) { /* ignore */ }
      apply(saved || DEFAULT_W);
      const side = el('sidebar');
      const handle = el('sideResizer');
      if (!side || !handle) return;
      let drag = null;
      handle.addEventListener('mousedown', (e) => {
        if (e.button !== 0) return;
        e.preventDefault();
        e.stopPropagation();
        drag = { x: e.clientX, w: side.getBoundingClientRect().width, cur: 0 };
        handle.classList.add('dragging');
        document.body.classList.add('resizing-side');
      });
      handle.addEventListener('dblclick', () => {
        save(apply(DEFAULT_W));
      });
      window.addEventListener('mousemove', (e) => {
        if (!drag) return;
        drag.cur = apply(drag.w + (e.clientX - drag.x));
      });
      const endDrag = () => {
        if (!drag) return;
        const cur = drag.cur || Math.round(side.getBoundingClientRect().width);
        drag = null;
        handle.classList.remove('dragging');
        document.body.classList.remove('resizing-side');
        save(cur);
      };
      window.addEventListener('mouseup', endDrag);
      window.addEventListener('blur', endDrag);
      // 窗口变窄时把宽度收回到可用范围，别把右侧内容区挤没
      window.addEventListener('resize', () => {
        if (drag) return;
        let cur = 0;
        try { cur = Number(localStorage.getItem(KEY)) || 0; } catch (err) { /* ignore */ }
        apply(cur || DEFAULT_W);
      });
    })();

    el('nav').addEventListener('click', (e) => {
      const act = e.target.closest('[data-act]');
      if (act) { handleAction(act.dataset.act, act.dataset.id, act); return; }
      const item = e.target.closest('.nav-item');
      if (!item || !item.dataset.scope) return;
      setView(item.dataset.scope, Number(item.dataset.id || 0));
    });

    el('content').addEventListener('click', (e) => {
      const act = e.target.closest('[data-act]');
      if (act) {
        e.stopPropagation();
        handleAction(act.dataset.act, act.dataset.id || act.dataset.kind, act);
        return;
      }
      const go = e.target.closest('[data-goto]');
      if (go) {
        const gid = Number(go.dataset.id || 0);
        if (go.dataset.goto === 'sub') { gotoSub(go.dataset.rel || ''); return; }
        if (go.dataset.goto === 'dir' && gid) setView('dir', gid);
        return;
      }
      const node = e.target.closest('[data-id]');
      if (node) {
        const id = Number(node.dataset.id);
        if (!id) return;
        const isFileNode = node.classList.contains('card') || node.tagName === 'TR' || node.classList.contains('dup-row');
        // 重复文件页只做「看一眼 + 删」，不做多选，单击不弹任何东西
        if (isFileNode && isDups()) return;
        // 刚双击文件夹切进来的那一下：第二击别落到新列表上（否则会莫名选中/播放第一个文件）
        if (isFileNode && Date.now() - (S.viewSwitchedAt || 0) < 450) return;
        if (!isFileNode) { openDetail(id); return; }
        // 单击 = 选中（列表里立刻出现选中态）；Ctrl/Cmd = 加减选；Shift = 连选
        if (e.ctrlKey || e.metaKey) { toggleSelect(id); return; }
        if (e.shiftKey) { selectRange(id); return; }
        // 单击只负责选中，绝不打开文件；打开一律走双击（dblclick）
        setSelection([id]);
        S.lastClickId = id;
      }
    });

    // 点到列表空白处，取消当前选择
    el('content').addEventListener('mousedown', (e) => {
      if (e.button !== 0) return;
      if (S.renaming) return;
      if (e.target.closest('.card, .tbl tbody tr, .bulk, .more, .home, .hb-empty')) return;
      if (S.selection.size) setSelection([]);
    });

    // 双击文件 = 图片/文档开预览窗口；音频、视频直接进内置播放器（openViewer 里分流）
    el('content').addEventListener('dblclick', (e) => {
      const node = e.target.closest('.card[data-id], .tbl tbody tr[data-id], .dup-row[data-id]');
      if (!node) return;
      if (e.target.closest('button, .inline-input')) return;
      if (Date.now() - (S.viewSwitchedAt || 0) < 450) return;
      const id = Number(node.dataset.id);
      if (id) openViewer(id);
    });

    // 右键文件 = 操作菜单（预览 / 重命名 / 属性 / 分类 / 打开位置 / 删除）；
    // 点在空白处 = 软件级菜单（设置 / 关于 / 关注…）
    el('content').addEventListener('contextmenu', (e) => {
      // 先把文件夹卡片摘出来：它有自己的菜单（打开 / 扫码上传 / 重命名 / 重新扫描 / 取消管理）
      const dcard = e.target.closest('.dir-card[data-goto="dir"]');
      if (dcard) {
        e.preventDefault();
        const did = Number(dcard.dataset.id);
        const d = (S.boot.dirs || []).find((x) => x.id === did);
        if (d) openDirMenu(d, e.clientX, e.clientY);
        return;
      }
      const node = e.target.closest('.card[data-id], .tbl tbody tr[data-id], .dup-row[data-id]');
      if (!node) {
        e.preventDefault();
        showAppMenu(e.clientX, e.clientY);
        return;
      }
      e.preventDefault();
      const id = Number(node.dataset.id);
      const f = S.files.find((x) => x.id === id);
      if (!f) return;
      if (!S.selection.has(id)) setSelection([id]);
      openFileMenu(f, e.clientX, e.clientY);
    });

    // 分类树右键：分类项出「新建子分类 / 重命名 / 删除」，侧栏其余空白处出软件级菜单
    el('sidebar').addEventListener('contextmenu', (e) => {
      // 分割线只用来拖动调宽，右键不出菜单
      if (e.target.closest('#sideResizer')) { e.preventDefault(); return; }
      const node = e.target.closest('.cat-node[data-scope="category"]');
      if (node) {
        const id = Number(node.dataset.id || 0);
        const c = (S.boot.categories || []).find((x) => x.id === id);
        if (!c) return;
        e.preventDefault();
        openCatContext(c, e.clientX, e.clientY);
        return;
      }
      // 空白处：和窗口菜单同一套项（设置 / 关于 / 关注公众号 / 关注小红书）
      e.preventDefault();
      showAppMenu(e.clientX, e.clientY);
    });

    // 右键菜单：点别处关掉
    document.addEventListener('click', (e) => {
      const m = el('ctxMenu');
      if (m && !m.classList.contains('hidden') && !m.contains(e.target)) hideMenu();
    });
    window.addEventListener('blur', hideMenu);

    // 下载面板：地址框回车直接开始下载；输入内容记进状态，切回「下载」tab 不会丢
    document.addEventListener('input', (e) => {
      if (e.target && e.target.id === 'dlUrl') {
        const st = dlState();
        st.url = e.target.value;
        // 地址改了，上一条同名提示就不作数了（再点「开始下载」会重新查）
        if (st.dup) { st.dup = null; const box = document.getElementById('dlDup'); if (box) box.remove(); }
      }
    });
    document.addEventListener('change', (e) => {
      if (!e.target) return;
      // 垃圾清理：备注失焦即存，不用另外点保存
      if (e.target.dataset && e.target.dataset.jnote) {
        const id = Number(e.target.dataset.jnote);
        const note = e.target.value || '';
        const item = ((S.junk && S.junk.list) || []).find((d) => d.id === id);
        if (item) item.note = note.trim();
        api('SetJunkDirNote', id, note).catch((err) => toast(err.message || '备注没存上', 'err'));
        return;
      }
      if (e.target.name === 'dlM3u8') {
        const st = dlState();
        st.m3u8 = e.target.value === 'keep' ? 'keep' : 'merge';
        localStorage.setItem('ofy-dl-m3u8', st.m3u8);
        const hint = document.getElementById('dlM3u8Hint');
        if (hint) hint.textContent = dlM3U8Hint(st.m3u8);
        return;
      }
      if (e.target.id === 'dlThreads') {
        const st = dlState();
        st.threads = Math.max(1, Math.min(10, Number(e.target.value) || 4));
        localStorage.setItem('ofy-dl-threads', String(st.threads));
        const hint = document.getElementById('dlThreadHint');
        if (hint) hint.textContent = dlThreadHint(st.threads);
        return;
      }
      if (e.target.id !== 'dlDir') return;
      const st = dlState();
      st.dirID = Number(e.target.value) || 0;
      st.sub = '';
      st.dup = null;
      updateDlCrumb();
      loadDlSubs();
    });
    document.addEventListener('keydown', (e) => {
      if (e.key !== 'Enter' || !e.target || e.target.id !== 'dlUrl') return;
      if (!modalIs('download')) return;
      e.preventDefault();
      startDownload();
    });

    // 「需要 ffmpeg」这类提示条上的按钮：全局委托一次，预览页、详情抽屉都能用。
    // 只有用户点它才打开插件面板 —— 程序自己不会主动弹。
    document.addEventListener('click', (e) => {
      const b = e.target.closest('[data-plugins]');
      if (!b) return;
      e.preventDefault();
      e.stopPropagation();
      pluginsModal();
    });

    /* ---- 预览窗口 ---- */
    el('viewerPrev').innerHTML = icon('left', 16);
    el('viewerNext').innerHTML = icon('chev', 16);
    el('viewerClose').innerHTML = icon('close', 16);
    el('viewerClose').addEventListener('click', closeViewer);
    el('viewerPrev').addEventListener('click', () => showViewerAt(V.index - 1));
    el('viewerNext').addEventListener('click', () => showViewerAt(V.index + 1));
    el('viewerMax').addEventListener('click', (e) => { e.stopPropagation(); setViewerMax(!V.max); });
    el('viewerHead').addEventListener('dblclick', (e) => {
      if (e.target.closest('button')) return;
      setViewerMax(!V.max);
    });
    el('viewer').addEventListener('click', (e) => {
      const act = e.target.closest('[data-vact]');
      if (!act) {
        // 点窗口外的灰底关闭
        if (e.target.id === 'viewer') closeViewer();
        return;
      }
      const f = S.files.find((x) => x.id === V.ids[V.index]);
      if (!f) return;
      const v = act.dataset.vact;
      if (v === 'play-mpv') openOrReveal('PlayVideo', f.id, '已用播放器打开');
      else if (v === 'play-web') viewerMountVideo(f);
      else if (v === 'open-file') openOrReveal('OpenFile', f.id, '已用默认程序打开');
      else if (v === 'reveal-file') openOrReveal('RevealFile', f.id, '已在资源管理器中打开所在文件夹');
      else if (v === 'props') showProps(f);
    });

    // 右下角拖动改大小，松手记住（下次打开还是这么大）
    (function initViewerResize() {
      const box = el('viewerBox');
      const handle = el('viewerResize');
      let drag = null;
      handle.addEventListener('mousedown', (e) => {
        e.preventDefault();
        e.stopPropagation();
        if (V.max) setViewerMax(false);
        const r = box.getBoundingClientRect();
        drag = { x: e.clientX, y: e.clientY, w: r.width, h: r.height };
        document.body.classList.add('resizing');
      });
      window.addEventListener('mousemove', (e) => {
        if (!drag) return;
        const w = Math.max(420, Math.min(window.innerWidth - 16, drag.w + (e.clientX - drag.x)));
        const h = Math.max(320, Math.min(window.innerHeight - 16, drag.h + (e.clientY - drag.y)));
        box.style.width = w + 'px';
        box.style.height = h + 'px';
        try { localStorage.setItem(VKEY, JSON.stringify({ w: Math.round(w), h: Math.round(h) })); } catch (err) { /* ignore */ }
      });
      window.addEventListener('mouseup', () => {
        if (!drag) return;
        drag = null;
        document.body.classList.remove('resizing');
      });
      window.addEventListener('resize', applyViewerSize);
    })();

    // 把文件拖到左侧分类上，快速归类
    el('content').addEventListener('dragstart', onDragStart);
    el('content').addEventListener('dragend', endFileDrag);
    el('nav').addEventListener('dragover', onDragOverTree);
    el('nav').addEventListener('dragleave', onDragLeaveTree);
    el('nav').addEventListener('drop', (e) => {
      const node = e.target.closest('.cat-node[data-scope="category"]');
      if (!node) { endFileDrag(); return; }
      dropOnCategory(node, e);
    });
    // 拖出窗口或松手在别处时，清掉高亮和提示
    window.addEventListener('dragend', endFileDrag);
    window.addEventListener('drop', () => endFileDrag());

    el('filterbar').addEventListener('click', (e) => {
      const act = e.target.closest('[data-act="kind"]');
      if (!act) return;
      S.kind = act.dataset.kind;
      renderFilter();
      loadFiles(true);
    });

    let searchTimer = null;
    el('search').addEventListener('input', (e) => {
      S.keyword = e.target.value;
      clearTimeout(searchTimer);
      searchTimer = setTimeout(() => loadFiles(true), 260);
    });

    el('sort').addEventListener('change', (e) => {
      S.sort = e.target.value;
      loadFiles(true);
    });

    el('layoutToggle').addEventListener('click', (e) => {
      const b = e.target.closest('button[data-layout]');
      if (!b) return;
      S.layout = b.dataset.layout;
      localStorage.setItem('ofy-layout', S.layout);
      applyLayout();
      renderContent();
    });

    el('uploadBtn').addEventListener('click', () => {
      if (S.view.scope === 'dir') openUploadModal(S.view.id);
    });

    const dupBtn = el('dupBtn');
    if (dupBtn) {
      dupBtn.addEventListener('click', () => {
        if (S.view.scope === 'dir' && S.view.id) setView('dups', S.view.id);
      });
    }

    // 点遮罩关闭：用 mousedown（它发生在抽屉出现之前），并留一点开屏保护时间
    el('drawerMask').addEventListener('mousedown', () => {
      if (Date.now() - drawerOpenedAt < 260) return;
      closeDetail();
    });
    el('drawer').addEventListener('click', (e) => {
      const act = e.target.closest('[data-act]');
      if (act) handleDrawerAction(act.dataset.act, act);
    });

    // 手机上传服务现在只在弹窗里开关（状态栏不再显示这些统计）

    el('modalRoot').addEventListener('click', (e) => {
      if (e.target.id === 'modalMask') { closeModal(); return; }
      const act = e.target.closest('[data-mact]');
      if (act) handleModalAction(act.dataset.mact, act);
    });

    // 设置里的「每页显示数量」：选完立刻保存，并按新的一页重新拉列表
    el('modalRoot').addEventListener('change', async (e) => {
      if (e.target.id !== 'setPageSize') return;
      const n = Number(e.target.value) || 60;
      try {
        const applied = await api('SetPageSize', n);
        S.pageSize = applied;
        toast('每页显示 ' + applied + ' 个文件', 'ok');
        if (!isFolders()) loadFiles(true);
      } catch (err) { toast(err.message || '保存失败', 'err'); }
    });

    el('content').addEventListener('scroll', () => {
      const c = el('content');
      if (S.loading || isFolders() || isDups()) return;
      if (c.scrollTop + c.clientHeight > c.scrollHeight - 320 && S.files.length < S.total) {
        loadFiles(false);
      }
    });

    document.addEventListener('keydown', (e) => {
      // 授权页锁定时：屏蔽所有快捷键，只允许在输入框里粘贴 / 输入授权码；Esc 也不能关
      if (licenseLockActive()) {
        if (e.key === 'Escape') { e.preventDefault(); toast(licenseLockTip(), 'err'); }
        return;
      }
      const inInput = /^(INPUT|TEXTAREA|SELECT)$/.test((e.target.tagName || '').toUpperCase());
      // 预览窗口打开时：←/→ 翻页、F 铺满、Esc 关闭，其它快捷键不生效
      if (V.open) {
        if (e.key === 'ArrowLeft') { e.preventDefault(); showViewerAt(V.index - 1); return; }
        if (e.key === 'ArrowRight') { e.preventDefault(); showViewerAt(V.index + 1); return; }
        if ((e.key === 'f' || e.key === 'F') && !inInput) { e.preventDefault(); setViewerMax(!V.max); return; }
        if (e.key === 'Escape') { e.preventDefault(); closeViewer(); return; }
        return;
      }
      if (e.key === 'Escape') {
        if (el('ctxMenu') && !el('ctxMenu').classList.contains('hidden')) { hideMenu(); return; }
        if (el('modalRoot').innerHTML) closeModal();
        else if (el('drawer').classList.contains('open')) closeDetail();
        else if (S.selection.size) setSelection([]);
      }
      // F2：给当前选中的那个文件就地改名
      if (e.key === 'F2' && !inInput && S.selection.size === 1) {
        const id = Array.from(S.selection)[0];
        const f = S.files.find((x) => x.id === id);
        if (f) { e.preventDefault(); beginRename(f); return; }
      }
      // Delete：删除选中的文件（连磁盘上的文件一起删，会先确认）
      if (e.key === 'Delete' && !inInput && !V.open && S.selection.size) {
        e.preventDefault();
        confirmRemove(Array.from(S.selection));
        return;
      }
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        el('search').focus();
      }
      // Ctrl+A：全选当前列表（没选中任何东西时才拦，避免抢走输入框里的全选）
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'a' && !inInput && !isFolders()) {
        e.preventDefault();
        setSelection(S.files.map((f) => f.id));
      }
    });
  }

  // 取动作作用的文件 id：优先用按钮自带的 data-id，没有就从所在卡片/行上找
  // （表格行的行内按钮不带 data-id，早先直接 Number(undefined) 会变成 NaN 而失效）
  function fidOf(node, id) {
    const own = Number(id);
    if (own) return own;
    const host = node && node.closest ? node.closest('[data-id]') : null;
    return host ? Number(host.dataset.id) || 0 : 0;
  }

  // 打开文件 / 打开所在文件夹：成功给一句提示，失败把原因说清楚，避免"点了没反应"
  async function openOrReveal(apiName, fid, okText) {
    if (!fid) { toast('找不到这个文件，请刷新后重试', 'err'); return; }
    try {
      await api(apiName, fid);
      toast(okText, 'ok');
    } catch (e) {
      toast((e && e.message) ? e.message : '操作失败', 'err');
    }
  }

  async function handleAction(act, id, node) {
    switch (act) {
      case 'select': {
        const host = node.closest('[data-id]');
        if (host) toggleSelect(Number(host.dataset.id));
        break;
      }
      case 'select-all':
        setSelection(S.files.map((f) => f.id));
        break;
      case 'select-none':
        setSelection([]);
        break;
      case 'select-all-toggle':
        if (S.files.length && S.files.every((f) => S.selection.has(f.id))) setSelection([]);
        else setSelection(S.files.map((f) => f.id));
        break;
      case 'file-cat': {
        const host = node.closest('[data-id]');
        const fid = host ? Number(host.dataset.id) : 0;
        if (!fid) break;
        const ids = targetsFor(fid);
        if (!S.boot.categories.length) { categoryModal(null, null); break; }
        pickCategoryModal(ids);
        break;
      }
      case 'file-delete': {
        const host = node.closest('[data-id]');
        const fid = host ? Number(host.dataset.id) : 0;
        if (!fid) break;
        confirmRemove(targetsFor(fid));
        break;
      }
      case 'more':
        loadFiles(false);
        break;
      case 'goto-dups':
        if (S.view.scope === 'dir' && S.view.id) setView('dups', S.view.id);
        break;
      case 'dup-rescan':
        loadDups();
        break;
      case 'dup-del': {
        const fid = Number(id);
        if (fid) confirmRemove([fid]);
        break;
      }
      case 'dup-reveal':
        openOrReveal('RevealFile', Number(id) || fidOf(node, id), '已在资源管理器中打开所在文件夹');
        break;
      case 'kind':
        S.kind = id;
        renderFilter();
        loadFiles(true);
        break;
      case 'toggle-branch': {
        const cid = Number(id);
        if (S.collapsed.has(cid)) S.collapsed.delete(cid);
        else S.collapsed.add(cid);
        renderSidebar();
        break;
      }
      case 'new-category':
        categoryModal(null, null);
        break;
      case 'new-subcategory': {
        const c = S.boot.categories.find((x) => x.id === Number(id));
        if (!c) break;
        // 只允许两级：二级分类不再往下加
        if ((c.parentId || 0) !== 0) { toast('最多两级分类，子分类下不能再建分类', 'err'); break; }
        S.collapsed.delete(c.id); categoryModal(null, c);
        break;
      }
      case 'edit-category': {
        const c = S.boot.categories.find((x) => x.id === Number(id));
        if (c) categoryModal(c, null);
        break;
      }
      case 'remove-category': {
        const c = S.boot.categories.find((x) => x.id === Number(id));
        if (!c) break;
        const kids = categoryChildren(c.id).length;
        confirmModal({
          title: '删除分类「' + c.name + '」？',
          desc: '只会删除这个分类标签' + (kids ? '，<b>它下面的 ' + kids + ' 个子分类也会一起删除</b>' : '') + '，文件本身和磁盘内容都不受影响。',
          action: 'remove-category',
          id: Number(id),
          okText: '删除分类',
          danger: true
        });
        break;
      }
      case 'new-dir':
        await addDir();
        break;
      case 'new-folder':
        await newFolderFlow();
        break;
      case 'upload-dir':
        await openUploadModal(Number(id));
        break;
      case 'rescan':
      case 'rescan-dir':
        await rescanManagedDir(Number(id));
        break;
      case 'remove-dir':
        confirmDirRemove(Number(id));
        break;
      case 'goto-folders':
      case 'goto-home':
        setView('folders', 0);
        break;
      case 'clear-filter':
        S.kind = 'all';
        S.keyword = '';
        el('search').value = '';
        renderFilter();
        loadFiles(true);
        break;
      case 'open':
        openOrReveal('OpenFile', fidOf(node, id), '已用默认程序打开');
        break;
      case 'reveal':
        openOrReveal('RevealFile', fidOf(node, id), '已在资源管理器中打开所在文件夹');
        break;
      case 'file-open':
        openOrReveal('OpenFile', fidOf(node, id), '已用默认程序打开');
        break;
      case 'file-reveal':
        openOrReveal('RevealFile', fidOf(node, id), '已在资源管理器中打开所在文件夹');
        break;
      case 'delete': {
        const fid = Number(fidOf(node, id));
        if (!fid) break;
        confirmRemove([fid]);
        break;
      }
      default:
        break;
    }
  }

  async function newFolderFlow() {
    let parent = '';
    try {
      parent = await api('PickFolderLocation');
    } catch (e) {
      toast(e.message || '打开选择器失败', 'err');
      return;
    }
    if (!parent) return;
    folderModal(parent);
  }

  async function addDir() {
    try {
      const d = await api('AddManagedDir');
      if (!d) return;
      await refreshBootstrap();
      setView('dir', d.id);
      toast('已接管「' + d.name + '」，正在后台建档…', 'ok');
    } catch (e) {
      const msg = (e && e.message) || '添加失败';
      // 「已经有了」不是故障，用中性的提示，不要跳红色错误
      toast(msg, /无需重复添加|已存在/.test(msg) ? 'info' : 'err');
    }
  }

  function confirmDirRemove(id) {
    const d = S.boot.dirs.find((x) => x.id === Number(id));
    if (!d) return;
    confirmModal({
      title: '取消管理「' + d.name + '」？',
      desc: '只会删除这个文件夹的建档记录和缩略图，<b>不会删除、移动目录里的任何文件</b>。',
      action: 'remove-dir',
      id: Number(id),
      okText: '取消管理',
      danger: true
    });
  }

  async function handleDrawerAction(act, node) {
    const f = S.detail;
    if (!f) return;
    switch (act) {
      case 'close-drawer':
        closeDetail();
        break;
      case 'open-file':
        openOrReveal('OpenFile', f.id, '已用默认程序打开');
        break;
      case 'reveal-file':
        openOrReveal('RevealFile', f.id, '已在资源管理器中打开所在文件夹');
        break;
      case 'play-video':
        mountVideo(f);
        break;
      case 'play-mpv':
        openOrReveal('PlayVideo', f.id, '已用播放器打开');
        break;
      case 'copy-path':
        try {
          await navigator.clipboard.writeText(f.absPath);
          toast('路径已复制', 'ok');
        } catch (e) { toast('复制失败', 'err'); }
        break;
      case 'rebuild-thumb':
        try {
          await api('RebuildThumbs', [f.id]);
          toast('正在重新生成缩略图', 'ok');
        } catch (e) { toast(e.message, 'err'); }
        break;
      case 'delete-file':
        confirmRemove([f.id]);
        break;
      case 'toggle-cat': {
        const cid = Number(node.dataset.cat);
        const on = (f.categories || []).some((x) => x.id === cid);
        try {
          await api('AssignCategories', [f.id], [cid], on ? 'remove' : 'add');
          const updated = await api('GetFile', f.id);
          const idx = S.files.findIndex((x) => x.id === f.id);
          if (idx >= 0) S.files[idx] = updated;
          S.detail = updated;
          renderDrawer(updated);
          renderContent();
          refreshBootstrap();
        } catch (e) { toast(e.message, 'err'); }
        break;
      }
    }
  }

  async function handleModalAction(act, node) {
    if (act === 'close') { closeModal(); return; }
    if (act === 'hub-tab') {
      const tab = node.dataset.tab || 'settings';
      if (!S.modal || S.modal.type !== 'hub') return;
      if (S.modal.tab === tab) return;
      if (S.lic && S.lic.locked && tab !== 'license') { toast(licenseLockTip(), 'err'); return; }
      S.hubLicDraft = '';
      openHub(tab);
      return;
    }
    if (act === 'hub-back-license') {
      S.hubFromLicense = false;
      const draft = S.hubLicDraft || '';
      await licenseModal(S.lic && S.lic.info);
      const ta = document.getElementById('licCode');
      if (ta && draft && !ta.value) ta.value = draft;
      return;
    }
    if (act === 'follow-tab') { switchFollowTab(node.dataset.id || 'wechat'); return; }
    if (act === 'lic-copy') {
      const m = (S.lic && S.lic.info && S.lic.info.machine) || '';
      if (!m) { toast('机器码还没出来，请稍等', 'err'); return; }
      const ok = await copyToClipboard(m);
      toast(ok ? '机器码已复制到剪贴板' : '复制失败，请手动选中复制', ok ? 'ok' : 'err');
      return;
    }
    if (act === 'lic-contact') {
      // 在同一个弹窗里切到「关注我」页，旁边有「返回授权」；即使已锁定也允许去联系作者
      const ta = document.getElementById('licCode');
      S.hubLicDraft = ta ? ta.value : '';
      openHub('follow', { fromLicense: true });
      return;
    }
    if (act === 'lic-selfsite') {
      node.disabled = true;
      try {
        const msg = await api('OpenSelfServiceLicense');
        toast(msg || '已在浏览器打开自助授权入口 https://pdshow.cn', 'ok');
      } catch (e) {
        toast((e && e.message) || '打不开浏览器，请手动访问 https://pdshow.cn', 'err');
      }
      node.disabled = false;
      return;
    }
    if (act === 'lic-verify') {
      const ta = document.getElementById('licCode');
      const code = ta ? ta.value.trim() : '';
      if (!code) { toast('先把授权码粘贴进来', 'err'); if (ta) ta.focus(); return; }
      node.disabled = true;
      const old = node.textContent;
      node.textContent = '验证中…';
      try {
        const res = await api('VerifyLicense', code);
        if (modalIs('license')) paintLicense(res, true);
        if (res && res.authorized) toast('授权验证通过', 'ok');
        else toast((res && res.reason) || '验证未通过', 'err');
      } catch (e) {
        toast((e && e.message) || '验证失败', 'err');
      }
      node.disabled = false;
      node.textContent = old;
      return;
    }
    if (act === 'open-datadir') {
      api('OpenDataDir').catch((e) => toast(e.message || '打不开数据目录', 'err'));
      return;
    }
    if (act === 'change-datadir') { changeDataDir(); return; }
    if (act === 'plugin-refresh') { refreshPlugins(); return; }
    if (act === 'plugin-tab') { switchPluginTab(node.dataset.id); return; }
    if (act === 'dl-tab') {
      const st = dlState();
      st.tab = node.dataset.id === 'history' ? 'history' : 'new';
      const input = document.getElementById('dlUrl');
      if (input) st.url = input.value;
      renderDownloadModal();
      if (st.tab === 'new') loadDlSubs(); else refreshDlHistory();
      return;
    }
    if (act === 'dl-start') { node.disabled = true; startDownload().finally(() => { node.disabled = false; }); return; }
    if (act === 'dl-dup-yes') {
      const btn = node;
      btn.disabled = true;
      startDownload(true).finally(() => { btn.disabled = false; });
      return;
    }
    if (act === 'dl-dup-no') {
      dlState().dup = null;
      renderDownloadModal();
      if (dlState().tab === 'new') loadDlSubs();
      return;
    }
    if (act === 'dl-sub') {
      const st = dlState();
      st.sub = node.dataset.rel || '';
      st.dup = null; // 换了目标文件夹，之前那条同名提示就作废了
      updateDlCrumb();
      loadDlSubs();
      return;
    }
    if (act === 'dl-up') {
      const st = dlState();
      const parts = (st.sub || '').split('/').filter(Boolean);
      parts.pop();
      st.sub = parts.join('/');
      st.dup = null;
      updateDlCrumb();
      loadDlSubs();
      return;
    }
    if (act === 'dl-cancel') {
      node.disabled = true;
      api('CancelDownload', Number(node.dataset.id))
        .catch((e) => toast(e.message || '取消失败', 'err'))
        .finally(() => { node.disabled = false; });
      return;
    }
    if (act === 'dl-pause') {
      node.disabled = true;
      api('PauseDownload', Number(node.dataset.id))
        .catch((e) => toast(e.message || '暂停失败', 'err'))
        .finally(() => { node.disabled = false; });
      return;
    }
    if (act === 'dl-resume') {
      node.disabled = true;
      api('ResumeDownload', Number(node.dataset.id))
        .then((t) => {
          if (!t || !t.id) return;
          const st = dlState();
          st.history = (st.history || []).map((x) => (x.id === t.id ? t : x));
          renderDlHistory();
        })
        .catch((e) => toast(e.message || '继续失败', 'err'))
        .finally(() => { node.disabled = false; });
      return;
    }
    if (act === 'dl-open') {
      node.disabled = true;
      api('OpenDownloadLink', Number(node.dataset.id))
        .then(() => toast('已用浏览器打开，浏览器下完拖回文件夹就行', 'ok'))
        .catch((e) => toast(e.message || '没能打开浏览器', 'err'))
        .finally(() => { node.disabled = false; });
      return;
    }
    if (act === 'junk-add') { node.disabled = true; await junkAdd(); node.disabled = false; return; }
    if (act === 'junk-scan') { await junkScan(); return; }
    if (act === 'junk-remove') { await junkRemove(node.dataset.id); return; }
    if (act === 'junk-clean-one' || act === 'junk-clean-all') {
      const st = S.junk || { list: [] };
      const ids = act === 'junk-clean-one'
        ? [Number(node.dataset.id)]
        : (st.list || []).filter((d) => !d.missing).map((d) => d.id);
      if (!ids.length) { toast('没有可以清理的目录', 'err'); return; }
      junkAskClean(ids);
      return;
    }
    if (act === 'junk-clean-yes') {
      const ids = (S.junk && S.junk.confirm && S.junk.confirm.ids) || [];
      await junkDoClean(ids);
      return;
    }
    if (act === 'junk-clean-no') {
      if (S.junk) S.junk.confirm = null;
      junkPaint();
      return;
    }
    if (act === 'plugin-site' || act === 'plugin-copy') {
      const id = node.dataset.id;
      if (!id) return;
      node.disabled = true;
      try {
        if (act === 'plugin-site') {
          const msg = await api('PluginOpenOfficialSite', id);
          toast(msg || '已在浏览器打开官方下载页', 'ok');
        } else {
          const url = await api('PluginCopyDownloadLink', id);
          // 直链同时写进这个插件的说明行：toast 一闪而过，这里能选中手动复制
          const msgEl = document.getElementById('plg-' + id + '-msg');
          if (msgEl) {
            msgEl.classList.remove('err');
            msgEl.textContent = '直链已复制到剪贴板：' + url;
            const w = msgEl.closest('.plg-prog');
            if (w) w.classList.remove('hidden');
          }
          toast('下载直链已复制，去迅雷「新建任务」粘贴即可', 'ok');
        }
      } catch (e) {
        toast((e && e.message) ? e.message : '操作失败', 'err');
      }
      node.disabled = false;
      return;
    }
    if (act === 'mobile-start' || act === 'mobile-stop') {
      node.disabled = true;
      try {
        if (act === 'mobile-start') await api('StartMobileAPI');
        else await api('StopMobileAPI');
      } catch (e) {
        toast((e && e.message) ? e.message : '操作失败', 'err');
        node.disabled = false;
        return;
      }
      mobileModal();
      return;
    }
    if (act === 'mobile-dev-tab') {
      const id = Number(node.dataset.id) || 0;
      if (!id || id === Number(S.mobileDevTab || 0)) return;
      S.mobileDevTab = id;
      S.mobileEdit = 0;
      S.mobileDelete = 0;
      const listEl = document.getElementById('mdevList');
      const devs = (S.mobileInfo && S.mobileInfo.devices) || [];
      if (listEl) listEl.innerHTML = mobileDevicesHTML(devs);
      else mobileModal();
      return;
    }
    if (act === 'mobile-edit-exp') {
      S.mobileEdit = Number(node.dataset.id) || 0;
      S.mobileDelete = 0;
      mobileModal();
      return;
    }
    if (act === 'mobile-exp-cancel') {
      S.mobileEdit = 0;
      mobileModal();
      return;
    }
    if (act === 'mobile-set-exp') {
      const id = Number(node.dataset.id) || 0;
      const input = document.getElementById('mdev-exp-' + id);
      const raw = input ? input.value : '';
      const dt = raw ? new Date(raw) : null;
      if (!dt || isNaN(dt.getTime())) {
        toast('请选择有效的到期时间', 'err');
        return;
      }
      const ts = Math.floor(dt.getTime() / 1000);
      if (ts <= Math.floor(Date.now() / 1000)) {
        toast('有效期必须晚于当前时间', 'err');
        return;
      }
      node.disabled = true;
      try {
        await api('SetMobileDeviceExpiry', id, ts);
        S.mobileEdit = 0;
        toast('有效期已更新', 'ok');
      } catch (e) {
        toast((e && e.message) ? e.message : '修改有效期失败', 'err');
        node.disabled = false;
        return;
      }
      mobileModal();
      return;
    }
    if (act === 'mobile-toggle-pair') {
      S.mobileShowPair = !S.mobileShowPair;
      const info = S.mobileInfo || {};
      const codeEl = document.getElementById('pairCodeText');
      const eyeEl = document.getElementById('pairEyeBtn');
      if (codeEl) {
        codeEl.textContent = S.mobileShowPair ? (info.pair || '—') : maskPair(info.pair);
        codeEl.classList.toggle('masked', !S.mobileShowPair);
      }
      if (eyeEl) {
        eyeEl.innerHTML = icon(S.mobileShowPair ? 'eyeOff' : 'eye', 17);
        const tip = S.mobileShowPair ? '隐藏配对码' : '显示配对码';
        eyeEl.title = tip;
        eyeEl.setAttribute('aria-label', tip);
      }
      return;
    }
    if (act === 'mobile-disconnect') {
      const id = Number(node.dataset.id) || 0;
      if (!id) return;
      if (node.disabled) return; // 只有在线状态的设备才能断开
      node.disabled = true;
      try {
        await api('DisconnectMobileDevice', id);
        S.mobileEdit = 0;
        S.mobileDelete = 0;
        toast('已断开' + (node.dataset.name ? '「' + node.dataset.name + '」' : '该设备') + '的连接', 'ok');
      } catch (e) {
        toast((e && e.message) ? e.message : '断开连接失败', 'err');
        node.disabled = false;
        return;
      }
      mobileModal();
      return;
    }
    if (act === 'mobile-delete') {
      const id = Number(node.dataset.id) || 0;
      if (!id) return;
      S.mobileEdit = 0;
      S.mobileDelete = id;
      mobileModal();
      return;
    }
    if (act === 'mobile-delete-no') {
      S.mobileDelete = 0;
      mobileModal();
      return;
    }
    if (act === 'mobile-delete-yes') {
      const id = Number(node.dataset.id) || 0;
      if (!id || node.disabled) return;
      node.disabled = true;
      try {
        await api('DeleteMobileDevice', id);
        S.mobileDelete = 0;
        S.mobileEdit = 0;
        S.mobileDevTab = 0;
        toast('已删除' + (node.dataset.name ? '「' + node.dataset.name + '」' : '该设备') + '的连接记录', 'ok');
      } catch (e) {
        toast((e && e.message) ? e.message : '删除设备失败', 'err');
        node.disabled = false;
        return;
      }
      mobileModal();
      return;
    }
    if (act === 'plugin-local-dir' || act === 'plugin-local-zip') {
      const id = node.dataset.id;
      if (!id) return;
      node.disabled = true;
      const msgEl = document.getElementById('plg-' + id + '-msg');
      const barEl = document.getElementById('plg-' + id + '-bar');
      if (msgEl) { msgEl.classList.remove('err'); msgEl.textContent = '准备中…'; }
      if (barEl) { barEl.style.width = '0%'; const w = barEl.closest('.plg-prog'); if (w) w.classList.remove('hidden'); }
      try {
        let msg = '';
        if (act === 'plugin-local-zip') msg = await api('InstallPluginArchive', id);
        else msg = await api('InstallPluginLocalDir', id);
        toast(msg || '插件已安装', 'ok');
      } catch (e) {
        const m = (e && e.message) ? e.message : '安装失败';
        // 用户点了「取消」不算错，别弹红条
        if (!/没有选择/.test(m)) toast(m, 'err');
      }
      node.disabled = false;
      refreshPlugins();
      return;
    }
    if (act === 'do-migrate') { doMigrate(node); return; }
    if (act === 'restart-app') {
      node.disabled = true;
      node.textContent = '正在重启…';
      try { await api('RestartApp'); } catch (e) { toast(e.message || '重启失败，请手动重开', 'err'); node.disabled = false; node.textContent = '立即重启'; }
      return;
    }
    if (act === 'props-reveal') {
      closeModal();
      openOrReveal('RevealFile', Number(node.dataset.id), '已在资源管理器中打开所在文件夹');
      return;
    }
    if (act === 'fix-firewall') {
      try {
        const msg = await api('FixFirewall');
        toast(msg || '已弹出授权窗口', 'ok');
      } catch (e) {
        toast((e && e.message) ? e.message : '放行失败', 'err');
      }
      return;
    }
    if (act === 'toggle-pick') {
      const id = Number(node.dataset.id);
      if (S.pickCats.has(id)) S.pickCats.delete(id);
      else S.pickCats.add(id);
      node.classList.toggle('on', S.pickCats.has(id));
      return;
    }
    if (act === 'toggle-flag') {
      if (!S.modal) return;
      S.modal.flag = !S.modal.flag;
      const box = el('flagBox');
      if (box) box.parentNode.classList.toggle('on', S.modal.flag);
      return;
    }
    if (act === 'save-category') {
      const nameInput = el('catName');
      const name = nameInput ? nameInput.value.trim() : '';
      if (!name) { toast('请输入分类名称', 'err'); return; }
      try {
        if (S.modal.id) await api('UpdateCategory', S.modal.id, name, '');
        else await api('CreateCategory', name, '', S.modal.parentID || 0);
        closeModal();
        await refreshBootstrap();
        renderContent();
        toast('分类已保存', 'ok');
      } catch (e) { toast(e.message, 'err'); }
      return;
    }
    if (act === 'save-dir-name') {
      const inp = el('dirNewName');
      const name = inp ? inp.value.trim() : '';
      const id = (S.modal && S.modal.id) || 0;
      if (!name) { toast('请输入文件夹名称', 'err'); return; }
      try {
        await api('RenameManagedDir', id, name);
        closeModal();
        await refreshBootstrap();
        renderContent();
        toast('已重命名为「' + name + '」', 'ok');
      } catch (e) { toast(e.message || '重命名失败', 'err'); }
      return;
    }
    if (act === 'save-folder') {
      const nameInput = el('folderName');
      const name = nameInput ? nameInput.value.trim() : '';
      const parent = (S.modal && S.modal.parent) || '';
      if (!name) { toast('请输入文件夹名称', 'err'); return; }
      try {
        const d = await api('CreateFolder', parent, name);
        closeModal();
        await refreshBootstrap();
        toast('文件夹已创建', 'ok');
        if (d) setView('dir', d.id);
        else renderContent();
      } catch (e) { toast(e.message, 'err'); }
      return;
    }
    if (act === 'pick-parent') {
      const typed = el('folderName') ? el('folderName').value : '';
      let parent = '';
      try {
        parent = await api('PickFolderLocation');
      } catch (e) { toast(e.message || '打开选择器失败', 'err'); return; }
      if (!parent) return;
      folderModal(parent);
      const input = el('folderName');
      if (input) { input.value = typed; input.focus(); }
      return;
    }
    if (act === 'upload-stop') {
      try { await api('StopUpload'); } catch (e) { /* 已经停了也一样 */ }
      stopUpPolling();
      closeModal();
      await refreshBootstrap();
      toast('手机上传服务已关闭，下次点「扫码上传」会重新开启', 'ok');
      return;
    }
    if (act === 'upload-refresh') {
      const dirId = S.modal && S.modal.dirId;
      if (!dirId) return;
      try {
        const s = await api('StartUploadForDir', dirId);
        S.up.received = s.received || 0;
        const box = el('upRecv');
        if (box) box.innerHTML = '<span class="pulse"></span>' + esc('服务运行中 · 已接收 ' + fmtNum(s.received) + ' 个文件');
        toast('二维码已就绪', 'ok');
        refreshBootstrap();
      } catch (e) { toast(e.message, 'err'); }
      return;
    }
    if (act === 'upload-import') {
      const dirId = S.modal && S.modal.dirId;
      if (!dirId) return;
      try {
        const n = await api('ImportFromComputer', dirId);
        if (n > 0) { toast('已放入 ' + n + ' 个文件', 'ok'); refreshBootstrap(); loadFiles(true); }
      } catch (e) { toast(e.message, 'err'); }
      return;
    }
    if (act === 'upload-open') {
      const dirId = S.modal && S.modal.dirId;
      if (!dirId) return;
      api('OpenDir', dirId).catch((e) => toast(e.message, 'err'));
      return;
    }
    if (act === 'apply-pick') {
      if (!S.pickCats.size) { closeModal(); return; }
      const ids = (S.modal && S.modal.ids && S.modal.ids.length) ? S.modal.ids.slice() : Array.from(S.selection);
      try {
        await api('AssignCategories', ids, Array.from(S.pickCats), 'add');
        closeModal();
        S.selection.clear();
        toast(ids.length > 1 ? '已把 ' + ids.length + ' 个文件加入分类' : '已加入分类', 'ok');
        await refreshBootstrap();
        loadFiles(true);
      } catch (e) { toast(e.message, 'err'); }
      return;
    }
    if (act === 'confirm') {
      const m = S.modal;
      if (!m) return;
      try {
        if (m.action === 'delete-one') {
          let err = null;
          try { await api('DeleteFiles', [m.id], true); } catch (e) { err = e; }
          closeModal();
          closeDetail();
          toast(err ? err.message : '已删除，磁盘上的文件也已清掉', err ? 'err' : 'ok');
          await refreshBootstrap();
          if (isDups()) loadDups(); else loadFiles(true);
        } else if (m.action === 'delete-batch' || m.action === 'delete-selected') {
          const ids = (m.ids && m.ids.length) ? m.ids.slice() : Array.from(S.selection);
          let err = null;
          try { await api('DeleteFiles', ids, true); } catch (e) { err = e; }
          closeModal();
          S.selection.clear();
          toast(err ? err.message : ('已删除 ' + ids.length + ' 个文件'), err ? 'err' : 'ok');
          await refreshBootstrap();
          if (isDups()) loadDups(); else loadFiles(true);
        } else if (m.action === 'remove-category') {
          await api('DeleteCategory', m.id);
          closeModal();
          await refreshBootstrap();
          if (S.view.scope === 'category' && S.view.id === m.id) setView('folders', 0);
          else renderContent();
          toast('分类已删除', 'ok');
        } else if (m.action === 'remove-dir') {
          await api('RemoveManagedDir', m.id);
          closeModal();
          await refreshBootstrap();
          if (S.view.scope === 'dir' && S.view.id === m.id) setView('folders', 0);
          else renderContent();
          toast('已取消管理', 'ok');
        }
      } catch (e) { toast(e.message || '操作失败', 'err'); }
    }
  }

  /* ---------------- status bar ---------------- */
  // 状态栏只在「正在建档」时出现，其余什么都不显示（计数、缩略图统计都不占地方）
  function updateStatus() {
    if (!S.boot) return;
    const scanningIds = Object.keys(S.scanning);
    const bar = el('statusBar');
    const scan = el('statusScan');
    if (!bar || !scan) return;
    if (scanningIds.length) {
      const id = Number(scanningIds[0]);
      const d = S.boot.dirs.find((x) => x.id === id);
      scan.innerHTML = '<span class="spin"></span> 正在建档：' + esc(d ? d.name : '文件夹') + ' · ' + esc(S.scanning[id] || '');
      bar.classList.add('on');
    } else {
      scan.innerHTML = '';
      bar.classList.remove('on');
    }
  }
})();
