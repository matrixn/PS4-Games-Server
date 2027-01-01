// SPDX-License-Identifier: GPL-2.0-only
'use strict';

// Simplified equirectangular continent outlines (lon/lat mapped to 1000x500 SVG viewBox).
// Self-contained vector data so the World Map works offline with strict CSP.
const PLAYARR_WORLD_PATHS = [
  // North America
  'M80,95 L130,68 L205,62 L270,74 L302,102 L275,130 L245,152 L222,190 L238,215 L212,232 L182,212 L160,185 L125,165 L95,135 Z',
  // Greenland
  'M318,40 L375,35 L408,58 L382,92 L338,94 L318,68 Z',
  // South America
  'M238,238 L280,235 L322,265 L340,305 L318,358 L288,410 L262,438 L248,408 L240,348 L228,285 Z',
  // Europe
  'M460,82 L510,66 L565,70 L592,98 L580,126 L548,136 L512,140 L488,150 L465,142 L455,112 Z',
  // UK & Ireland
  'M452,96 L465,92 L470,114 L455,118 Z',
  // Africa
  'M466,162 L528,154 L575,178 L602,218 L606,268 L576,326 L542,368 L516,356 L496,304 L468,256 L448,214 Z',
  // Asia
  'M582,68 L675,58 L785,62 L878,86 L908,118 L875,152 L832,175 L808,218 L770,228 L732,210 L702,226 L670,206 L632,188 L595,165 L580,126 Z',
  // Japan
  'M866,142 L884,132 L890,156 L872,172 Z',
  // Indonesia / SE Asia islands
  'M778,242 L828,248 L848,266 L802,270 L772,256 Z',
  // Australia
  'M798,308 L868,300 L908,330 L898,376 L852,390 L806,374 L788,338 Z',
  // New Zealand
  'M922,388 L938,382 L934,408 L918,414 Z'
];

(function () {
  const regionNames = (typeof Intl !== 'undefined' && Intl.DisplayNames)
    ? new Intl.DisplayNames(['en'], { type: 'region' })
    : null;

  function countryName(cc) {
    if (!cc || cc.length !== 2) return cc || '';
    const u = cc.toUpperCase();
    try { return regionNames ? (regionNames.of(u) || u) : u; } catch { return u; }
  }

  function flagImg(cc, extraTitle) {
    if (!cc || cc.length !== 2) return null;
    const u = cc.toUpperCase(), l = cc.toLowerCase();
    const img = document.createElement('img');
    img.src = `https://flagcdn.com/w20/${l}.png`;
    img.srcset = `https://flagcdn.com/w40/${l}.png 2x`;
    img.alt = u;
    img.width = 20;
    img.height = 15;
    img.loading = 'lazy';
    img.className = 'flag-img';
    img.title = extraTitle || `${countryName(u)} (${u})`;
    img.onerror = () => {
      const fb = document.createElement('span');
      fb.className = 'chip';
      fb.textContent = u;
      fb.title = img.title;
      img.replaceWith(fb);
    };
    return img;
  }

  function fmtSpeed(bps) {
    if (!bps || bps <= 0) return '—';
    const mb = bps / (1024 * 1024);
    return mb >= 1 ? mb.toFixed(1) + ' MB/s' : (bps / 1024).toFixed(0) + ' KB/s';
  }

  function relTime(iso) {
    if (!iso) return '—';
    const ms = Date.now() - Date.parse(iso);
    if (!Number.isFinite(ms) || ms < 0) return String(iso).slice(0, 19).replace('T', ' ');
    const s = Math.floor(ms / 1000);
    if (s < 60) return s + 's ago';
    const m = Math.floor(s / 60);
    if (m < 60) return m + 'm ago';
    const h = Math.floor(m / 60);
    if (h < 48) return h + 'h ago';
    return Math.floor(h / 24) + 'd ago';
  }

  function svgEl(tag, attrs) {
    const n = document.createElementNS('http://www.w3.org/2000/svg', tag);
    for (const [k, v] of Object.entries(attrs || {})) n.setAttribute(k, String(v));
    return n;
  }

  function buildWorldMap(pins, onSelect) {
    const wrap = document.createElement('div');
    wrap.className = 'world-map-wrap';
    const svg = svgEl('svg', { viewBox: '0 0 1000 500', class: 'world-map-svg', role: 'img', 'aria-label': 'World client connections map' });

    // Background + subtle graticule lines
    svg.append(svgEl('rect', { x: 0, y: 0, width: 1000, height: 500, rx: 10, fill: '#0b1220' }));
    for (let x = 100; x < 1000; x += 100) {
      svg.append(svgEl('line', { x1: x, y1: 0, x2: x, y2: 500, stroke: 'rgba(148,163,184,0.08)', 'stroke-width': 1 }));
    }
    for (let y = 100; y < 500; y += 100) {
      svg.append(svgEl('line', { x1: 0, y1: y, x2: 1000, y2: y, stroke: 'rgba(148,163,184,0.08)', 'stroke-width': 1 }));
    }
    // Equator
    svg.append(svgEl('line', { x1: 0, y1: 250, x2: 1000, y2: 250, stroke: 'rgba(56,189,248,0.12)', 'stroke-dasharray': '4 4', 'stroke-width': 1 }));

    // Continents
    for (const d of PLAYARR_WORLD_PATHS) {
      svg.append(svgEl('path', {
        d,
        fill: '#1e293b',
        stroke: 'rgba(148,163,184,0.28)',
        'stroke-width': 1.2,
        'stroke-linejoin': 'round'
      }));
    }

    // Pins
    for (const pin of (pins || [])) {
      const x = Math.max(8, Math.min(992, ((pin.lon + 180) / 360) * 1000));
      const y = Math.max(8, Math.min(492, ((90 - pin.lat) / 180) * 500));
      const color = pin.online ? '#22c55e' : (pin.is_ps4_app ? '#38bdf8' : '#a78bfa');
      const r = Math.min(13, Math.max(5, 5 + Math.log2((pin.downloads || 0) + 1) * 1.6));

      const g = svgEl('g', { class: 'map-pin', style: 'cursor:pointer' });
      const title = svgEl('title');
      const loc = [pin.city, countryName(pin.country)].filter(Boolean).join(', ');
      title.textContent = `${pin.alias ? pin.alias + ' — ' : ''}${pin.ip} · ${loc}${pin.isp ? ' · ' + pin.isp : ''} · ${pin.downloads || 0} download(s)`;
      g.append(title);
      g.append(svgEl('circle', { cx: x.toFixed(1), cy: y.toFixed(1), r: (r + 5).toFixed(1), fill: color, opacity: pin.online ? 0.28 : 0.14 }));
      g.append(svgEl('circle', { cx: x.toFixed(1), cy: y.toFixed(1), r: r.toFixed(1), fill: color, stroke: '#0b1220', 'stroke-width': 1.5 }));
      g.addEventListener('click', () => { if (onSelect) onSelect(pin); });
      svg.append(g);
    }

    wrap.append(svg);
    return wrap;
  }

  function buildTrafficChart(buckets, formatSize) {
    const W = 900, H = 220, padL = 56, padR = 16, padT = 18, padB = 34;
    const plotW = W - padL - padR, plotH = H - padT - padB;
    const svg = svgEl('svg', { viewBox: `0 0 ${W} ${H}`, class: 'chart-svg', role: 'img', 'aria-label': 'Download traffic chart' });
    const maxBytes = Math.max(1, ...(buckets || []).map(b => b.bytes || 0));

    // Horizontal gridlines
    for (let i = 0; i <= 3; i++) {
      const y = padT + (plotH * i) / 3;
      const val = maxBytes * (1 - i / 3);
      svg.append(svgEl('line', { x1: padL, y1: y, x2: W - padR, y2: y, stroke: 'rgba(148,163,184,0.12)', 'stroke-width': 1 }));
      const lbl = svgEl('text', { x: padL - 8, y: y + 4, 'text-anchor': 'end', fill: '#94a3b8', 'font-size': 10 });
      lbl.textContent = maxBytes <= 1 ? '0' : formatSize(val);
      svg.append(lbl);
    }

    const n = (buckets || []).length;
    if (n > 0) {
      const slot = plotW / n;
      const barW = Math.max(4, Math.min(34, slot * 0.68));
      const stepLabel = n > 14 ? Math.ceil(n / 10) : 1;
      buckets.forEach((b, i) => {
        const bh = maxBytes <= 1 ? 0 : Math.max((b.bytes || 0) > 0 ? 3 : 0, ((b.bytes || 0) / maxBytes) * plotH);
        const x = padL + i * slot + (slot - barW) / 2;
        const y = padT + plotH - bh;
        const rect = svgEl('rect', { x: x.toFixed(1), y: y.toFixed(1), width: barW.toFixed(1), height: bh.toFixed(1), rx: 3, fill: '#38bdf8', opacity: (b.bytes || 0) > 0 ? 0.9 : 0.15 });
        const tip = svgEl('title');
        tip.textContent = `${b.label}: ${formatSize(b.bytes || 0)} · ${b.downloads || 0} download(s) · ${b.unique_ips || 0} IP(s)`;
        rect.append(tip);
        svg.append(rect);

        if (i % stepLabel === 0 || i === n - 1) {
          const tx = svgEl('text', { x: (x + barW / 2).toFixed(1), y: H - 10, 'text-anchor': 'middle', fill: '#94a3b8', 'font-size': 10 });
          tx.textContent = b.label;
          svg.append(tx);
        }
      });
    }
    return svg;
  }

  window.playarrAnalyticsPage = async function ({ content, api, el, button, formatSize, notify }) {
    let range = '7d';
    const top = el('div', undefined, 'row');
    top.style.marginBottom = '16px';
    top.style.gap = '8px';
    top.style.flexWrap = 'wrap';
    const rangeSel = el('select');
    for (const [v, lbl] of [['24h', 'Last 24 hours'], ['7d', 'Last 7 days'], ['30d', 'Last 30 days']]) {
      const o = el('option', lbl); o.value = v; if (v === range) o.selected = true; rangeSel.append(o);
    }
    const refreshBtn = button('Refresh', load, 'primary');
    const geoBtn = button('Retry Missing Geo-IP', async () => {
      const r = await api('clients/geo-refresh', 'POST', {});
      notify(`Queued ${r.queued || 0} WAN IP(s) for Geo-IP refresh.`);
      setTimeout(load, 2500);
    });
    const kpiWrap = el('div', undefined, 'stats'); kpiWrap.style.marginBottom = '16px';
    const mapPanel = el('div', undefined, 'panel'); mapPanel.style.marginBottom = '16px';
    const mapDetail = el('div', undefined, 'muted'); mapDetail.style.marginTop = '8px'; mapDetail.style.fontSize = '12.5px';
    const chartPanel = el('div', undefined, 'panel'); chartPanel.style.marginBottom = '16px';
    const grid = el('div', undefined, 'analytics-grid');
    const gamesPanel = el('div', undefined, 'panel');
    const verPanel = el('div', undefined, 'panel');
    const countriesPanel = el('div', undefined, 'panel'); countriesPanel.style.marginTop = '16px';

    grid.append(gamesPanel, verPanel);
    top.append(rangeSel, refreshBtn, geoBtn);
    content.append(top, kpiWrap, mapPanel, chartPanel, grid, countriesPanel);

    rangeSel.onchange = () => { range = rangeSel.value; load(); };

    async function load() {
      const d = await api('analytics?range=' + encodeURIComponent(range));
      const s = d.summary || {};

      kpiWrap.replaceChildren();
      for (const [v, l] of [
        [formatSize(s.total_bytes || 0), `traffic (${range})`],
        [s.total_downloads || 0, 'downloads'],
        [fmtSpeed(s.peak_speed_bps), 'peak speed'],
        [s.unique_ips || 0, 'active IPs'],
        [s.countries || 0, 'countries'],
        [s.outdated_count || 0, `outdated (latest: ${s.latest_version || '—'})`]
      ]) {
        const st = el('div', undefined, 'stat'); st.append(el('strong', String(v)), el('span', l)); kpiWrap.append(st);
      }

      // World map
      mapPanel.replaceChildren();
      const mh = el('div'); mh.style.display = 'flex'; mh.style.justifyContent = 'space-between'; mh.style.alignItems = 'center'; mh.style.flexWrap = 'wrap'; mh.style.gap = '8px'; mh.style.marginBottom = '10px';
      mh.append(el('h2', `Interactive World Map (${(d.pins || []).length} geolocated IPs)`));
      const legend = el('div'); legend.style.display = 'flex'; legend.style.gap = '12px'; legend.style.fontSize = '11.5px'; legend.className = 'muted';
      for (const [c, t] of [['#22c55e', 'Online now'], ['#38bdf8', 'PS4 App'], ['#a78bfa', 'Web / Other']]) {
        const sp = el('span'); sp.style.display = 'inline-flex'; sp.style.alignItems = 'center'; sp.style.gap = '5px';
        const dot = el('span'); dot.style.width = '8px'; dot.style.height = '8px'; dot.style.borderRadius = '50%'; dot.style.background = c; dot.style.display = 'inline-block';
        sp.append(dot, document.createTextNode(t)); legend.append(sp);
      }
      mh.append(legend);
      mapDetail.textContent = (d.pins || []).length
        ? 'Click a pin on the map to inspect its IP, city, ISP, and downloads.'
        : 'No geolocated WAN coordinates cached yet. Click "Retry Missing Geo-IP" after public clients connect.';
      mapPanel.append(mh, buildWorldMap(d.pins || [], pin => {
        mapDetail.replaceChildren();
        const fb = flagImg(pin.country);
        if (fb) mapDetail.append(fb, document.createTextNode(' '));
        mapDetail.append(
          el('strong', (pin.alias ? pin.alias + ' · ' : '') + pin.ip),
          document.createTextNode(` — ${[pin.city, countryName(pin.country)].filter(Boolean).join(', ')}${pin.isp ? ' · ' + pin.isp : ''} · ${pin.downloads || 0} download(s) · ${formatSize(pin.bytes || 0)} · last seen ${relTime(pin.last_seen)}`)
        );
      }), mapDetail);

      // Traffic chart
      chartPanel.replaceChildren();
      chartPanel.append(el('h2', `Download Traffic (${range})`), buildTrafficChart(d.buckets || [], formatSize));

      // Top 10 Games
      gamesPanel.replaceChildren();
      gamesPanel.append(el('h2', `Top 10 Downloaded Games (${range})`));
      const tg = d.top_games || [];
      if (!tg.length) {
        gamesPanel.append(el('p', 'No downloads recorded in this period yet.', 'muted'));
      } else {
        const maxG = Math.max(1, ...tg.map(x => x.downloads || 0));
        const list = el('div', undefined, 'bar-list');
        for (const g of tg) {
          const row = el('div', undefined, 'bar-row');
          const lbl = el('div', undefined, 'bar-label');
          lbl.append(el('strong', g.title || g.title_id || 'PKG'), el('span', `${g.downloads} dl · ${formatSize(g.bytes || 0)}`, 'muted'));
          const track = el('div', undefined, 'bar-track');
          const fill = el('div', undefined, 'bar-fill');
          fill.style.width = Math.max(4, Math.round(((g.downloads || 0) / maxG) * 100)) + '%';
          track.append(fill);
          row.append(lbl, track);
          list.append(row);
        }
        gamesPanel.append(list);
      }

      // Version adoption (#9)
      verPanel.replaceChildren();
      verPanel.append(el('h2', 'PS4 Client Version Adoption'));
      const vers = d.versions || [];
      if (!vers.length) {
        verPanel.append(el('p', 'No PS4 console version reports recorded yet.', 'muted'));
      } else {
        const list = el('div', undefined, 'bar-list');
        for (const v of vers) {
          const row = el('div', undefined, 'bar-row');
          const lbl = el('div', undefined, 'bar-label');
          const left = el('span');
          left.append(el('strong', v.version));
          if (v.latest) {
            const b = el('span', 'Latest', 'chip'); b.style.marginLeft = '6px'; b.style.color = '#34d399'; left.append(b);
          } else if (v.outdated) {
            const b = el('span', 'Outdated', 'chip'); b.style.marginLeft = '6px'; b.style.color = '#fbbf24'; left.append(b);
          }
          lbl.append(left, el('span', `${v.consoles} console(s) · ${v.ips} IP(s) (${v.pct}%)`, 'muted'));
          const track = el('div', undefined, 'bar-track');
          const fill = el('div', undefined, 'bar-fill');
          fill.style.width = Math.max(3, v.pct) + '%';
          fill.style.background = v.latest ? '#22c55e' : (v.outdated ? '#f59e0b' : '#38bdf8');
          track.append(fill);
          row.append(lbl, track);
          list.append(row);
        }
        verPanel.append(list);
      }

      // Countries breakdown table
      countriesPanel.replaceChildren();
      countriesPanel.append(el('h2', 'Traffic by Country'));
      const cs = d.countries || [];
      if (!cs.length) {
        countriesPanel.append(el('p', 'No public country data recorded yet.', 'muted'));
      } else {
        const tbl = el('table', undefined, 'sonarr-table');
        tbl.innerHTML = '<thead><tr><th>Country</th><th>Cities</th><th>IPs</th><th>Downloads</th><th>Traffic</th></tr></thead>';
        const tb = el('tbody');
        for (const c of cs) {
          const tr = el('tr');
          const tdC = el('td');
          const fb = flagImg(c.country);
          if (fb) tdC.append(fb, document.createTextNode(' '));
          tdC.append(document.createTextNode(countryName(c.country)));
          tr.append(tdC, el('td', (c.cities || []).join(', ') || '—'), el('td', String(c.ips || 0)), el('td', String(c.downloads || 0)), el('td', formatSize(c.bytes || 0)));
          tb.append(tr);
        }
        tbl.append(tb);
        countriesPanel.append(tbl);
      }
    }

    await load();
  };

  window.playarrDownloadsPage = async function ({ content, api, el, button, formatSize }) {
    let q = '', country = '', pkgType = 'all', range = '30d';
    const top = el('div', undefined, 'row');
    top.style.marginBottom = '16px';
    top.style.gap = '8px';
    top.style.flexWrap = 'wrap';

    const search = el('input'); search.type = 'search'; search.placeholder = 'Search game, IP, alias, user, city, ISP…'; search.style.minWidth = '240px';
    const ccIn = el('input'); ccIn.type = 'text'; ccIn.placeholder = 'Country (RO)'; ccIn.style.width = '110px';
    const typeSel = el('select');
    for (const [v, l] of [['all', 'All types'], ['game', 'Games'], ['update', 'Updates'], ['dlc', 'DLC'], ['client_pkg', 'Client PKG']]) {
      const o = el('option', l); o.value = v; typeSel.append(o);
    }
    const rangeSel = el('select');
    for (const [v, l] of [['24h', 'Last 24h'], ['7d', 'Last 7 days'], ['30d', 'Last 30 days'], ['all', 'All time']]) {
      const o = el('option', l); o.value = v; if (v === range) o.selected = true; rangeSel.append(o);
    }
    const refreshBtn = button('Apply', load, 'primary');
    const csvLink = el('a', 'Export CSV', 'button-link');
    csvLink.href = '/api/v1/downloads/export.csv';
    const kpiWrap = el('div', undefined, 'stats'); kpiWrap.style.marginBottom = '16px';
    const body = el('div', undefined, 'panel');

    top.append(search, ccIn, typeSel, rangeSel, refreshBtn, csvLink);
    content.append(top, kpiWrap, body);

    function params() {
      const p = new URLSearchParams();
      if (q.trim()) p.set('q', q.trim());
      if (country.trim()) p.set('country', country.trim().toUpperCase());
      if (pkgType !== 'all') p.set('type', pkgType);
      p.set('range', range);
      return p.toString();
    }
    search.oninput = () => { q = search.value; };
    search.onkeydown = e => { if (e.key === 'Enter') load(); };
    ccIn.oninput = () => { country = ccIn.value; };
    typeSel.onchange = () => { pkgType = typeSel.value; load(); };
    rangeSel.onchange = () => { range = rangeSel.value; load(); };

    async function load() {
      const qs = params();
      csvLink.href = '/api/v1/downloads/export.csv?' + qs;
      const d = await api('downloads/history?' + qs);
      const s = d.summary || {};
      kpiWrap.replaceChildren();
      for (const [v, l] of [
        [s.total_downloads || 0, 'downloads'],
        [s.completed || 0, 'completed'],
        [formatSize(s.total_bytes || 0), 'total volume'],
        [fmtSpeed(s.peak_speed_bps), 'peak speed'],
        [s.countries || 0, 'countries']
      ]) {
        const st = el('div', undefined, 'stat'); st.append(el('strong', String(v)), el('span', l)); kpiWrap.append(st);
      }

      body.replaceChildren();
      const rows = d.downloads || [];
      body.append(el('h2', `Download Log (${rows.length}${s.truncated ? '+' : ''})`));
      if (!rows.length) {
        body.append(el('p', 'No downloads matching your filters yet.', 'muted'));
        return;
      }
      const tbl = el('table', undefined, 'sonarr-table');
      tbl.innerHTML = '<thead><tr><th>When</th><th>IP / Location</th><th>User / Console</th><th>Game / Package</th><th>Size</th><th>Speed</th><th>Status</th></tr></thead>';
      const tb = el('tbody');
      for (const e of rows) {
        const tr = el('tr');
        const tdT = el('td', relTime(e.at)); tdT.title = e.at || '';
        const tdIP = el('td');
        const line = el('div'); line.style.display = 'flex'; line.style.alignItems = 'center'; line.style.gap = '6px'; line.style.flexWrap = 'wrap';
        const fb = flagImg(e.country, [countryName(e.country), e.city, e.isp].filter(Boolean).join(' · '));
        if (fb) line.append(fb);
        if (e.alias) line.append(el('span', e.alias, 'alias-chip'));
        line.append(el('code', e.ip));
        tdIP.append(line);
        if (e.city || e.isp) tdIP.append(el('div', [e.city, e.isp].filter(Boolean).join(' · '), 'muted'));
        const tdU = el('td', e.user_name || e.user_email || e.device_name || 'Anonymous');
        const tdG = el('td'); tdG.append(el('strong', e.title || e.title_id || 'PKG'));
        if (e.title_id || e.version || e.type) tdG.append(el('div', [e.title_id, e.type, e.version ? 'v' + e.version : ''].filter(Boolean).join(' · '), 'muted'));
        const tdSz = el('td', formatSize(e.bytes || 0));
        const tdSp = el('td', fmtSpeed(e.avg_speed_bps));
        const tdSt = el('td');
        const stBadge = el('span', e.completed ? 'Completed' : 'Partial', 'chip');
        stBadge.style.color = e.completed ? '#34d399' : '#fbbf24';
        tdSt.append(stBadge);
        tr.append(tdT, tdIP, tdU, tdG, tdSz, tdSp, tdSt);
        tb.append(tr);
      }
      tbl.append(tb);
      body.append(tbl);
    }

    await load();
  };
})();
