// SPDX-License-Identifier: GPL-2.0-only
'use strict';

// Interactive dark-mode World Map powered by self-hosted Leaflet 1.9.4 + CartoDB Dark Matter tiles.
let playarrActiveMap = null;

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

  function buildWorldMap(pins, onSelect, formatSize) {
    if (playarrActiveMap) {
      try { playarrActiveMap.remove(); } catch {}
      playarrActiveMap = null;
    }
    const wrap = document.createElement('div');
    wrap.className = 'world-map-wrap';
    const canvas = document.createElement('div');
    canvas.className = 'world-map-leaflet';
    wrap.append(canvas);

    if (typeof window.L === 'undefined') {
      const msg = document.createElement('div');
      msg.style.padding = '24px';
      msg.className = 'muted';
      msg.textContent = 'Leaflet map library failed to load. Hard-refresh (Ctrl+F5).';
      wrap.append(msg);
      return wrap;
    }

    setTimeout(() => {
      if (!canvas.isConnected) return;
      const map = window.L.map(canvas, {
        center: [30, 12],
        zoom: 2,
        minZoom: 2,
        maxZoom: 18,
        worldCopyJump: true,
        scrollWheelZoom: true
      });
      playarrActiveMap = map;

      window.L.tileLayer('https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Dark_Gray_Base/MapServer/tile/{z}/{y}/{x}', {
        attribution: 'Tiles &copy; Esri',
        maxZoom: 16
      }).addTo(map);

      const latLngs = [];
      for (const pin of (pins || [])) {
        if (!Number.isFinite(pin.lat) || !Number.isFinite(pin.lon)) continue;
        const ll = [pin.lat, pin.lon];
        latLngs.push(ll);
        const color = pin.online ? '#22c55e' : (pin.is_ps4_app ? '#38bdf8' : '#a78bfa');
        const radius = Math.min(14, Math.max(7, 6 + Math.log2((pin.downloads || 0) + 1) * 1.8));

        // Soft outer glow halo
        window.L.circleMarker(ll, {
          radius: radius + 6,
          color: color,
          weight: 0,
          fillColor: color,
          fillOpacity: pin.online ? 0.28 : 0.14,
          interactive: false
        }).addTo(map);

        const marker = window.L.circleMarker(ll, {
          radius,
          color: '#0b1220',
          weight: 2,
          fillColor: color,
          fillOpacity: 0.95
        }).addTo(map);

        const pop = document.createElement('div');
        const title = document.createElement('div');
        title.style.display = 'flex';
        title.style.alignItems = 'center';
        title.style.gap = '6px';
        title.style.marginBottom = '4px';
        const fb = flagImg(pin.country);
        if (fb) title.append(fb);
        const strong = document.createElement('strong');
        strong.textContent = (pin.alias ? pin.alias + ' · ' : '') + pin.ip;
        title.append(strong);
        pop.append(title);

        const loc = [pin.city, countryName(pin.country)].filter(Boolean).join(', ');
        const info = document.createElement('div');
        info.style.opacity = '0.85';
        info.textContent = `${loc}${pin.isp ? ' · ' + pin.isp : ''}`;
        pop.append(info);

        const stats = document.createElement('div');
        stats.style.marginTop = '4px';
        stats.style.fontSize = '11.5px';
        stats.style.opacity = '0.75';
        stats.textContent = `${pin.online ? '🟢 Online · ' : ''}${pin.downloads || 0} download(s) · ${formatSize(pin.bytes || 0)} · ${relTime(pin.last_seen)}`;
        pop.append(stats);

        marker.bindPopup(pop);
        marker.on('click', () => { if (onSelect) onSelect(pin); });
      }

      if (latLngs.length === 1) {
        map.setView(latLngs[0], 6);
      } else if (latLngs.length > 1) {
        map.fitBounds(window.L.latLngBounds(latLngs), { padding: [50, 50], maxZoom: 7 });
      }
      setTimeout(() => { try { map.invalidateSize(); } catch {} }, 120);
    }, 20);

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
      }, formatSize), mapDetail);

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
