// gitpulse dashboard. Plain JavaScript, no build step. Data comes from
// /api/state; /api/events announces new versions over server-sent events.
(function () {
  "use strict";

  // ---------- token, theme ----------
  const params = new URLSearchParams(location.search);
  if (params.get("token")) {
    sessionStorage.setItem("gitpulse-token", params.get("token"));
  }
  const token = sessionStorage.getItem("gitpulse-token") || "";
  const root = document.documentElement;
  const savedTheme = localStorage.getItem("gitpulse-theme");
  if (savedTheme === "light" || savedTheme === "dark") root.dataset.theme = savedTheme;
  else if (matchMedia("(prefers-color-scheme: light)").matches) root.dataset.theme = "light";
  const reduced = matchMedia("(prefers-reduced-motion: reduce)").matches;

  const $ = (sel, el) => (el || document).querySelector(sel);
  const $$ = (sel, el) => Array.from((el || document).querySelectorAll(sel));
  const SVGNS = "http://www.w3.org/2000/svg";

  let state = null;
  let version = -1;
  const ui = { size: "size", color: "heat", focus: "", filter: "" };

  // ---------- formatting ----------
  function esc(s) {
    return String(s == null ? "" : s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  }
  const nf = new Intl.NumberFormat("en-US");
  const num = (n) => nf.format(n || 0);
  const pct = (f) => Math.round((f || 0) * 100) + "%";
  const day = (iso) => (iso ? iso.slice(0, 10) : "-");
  function ago(days) {
    if (days <= 0) return "today";
    if (days === 1) return "yesterday";
    if (days < 60) return days + " days ago";
    if (days < 730) return Math.round(days / 30.44) + " months ago";
    return Math.round(days / 365.25) + " years ago";
  }
  function daysBetween(a, b) {
    return Math.max(0, Math.floor((new Date(b) - new Date(a)) / 86400000));
  }
  function splitPath(p) {
    const i = p.lastIndexOf("/");
    return i < 0 ? ["", p] : [p.slice(0, i + 1), p.slice(i + 1)];
  }
  function pathHTML(p) {
    const [d, f] = splitPath(p);
    return '<span class="dir">' + esc(d) + "</span>" + esc(f);
  }

  // ---------- colour ----------
  const DARK_STOPS = [[0, [23, 59, 54]], [0.25, [22, 112, 95]], [0.5, [37, 191, 159]], [0.72, [243, 162, 107]], [1, [255, 90, 79]]];
  const LIGHT_STOPS = [[0, [207, 233, 225]], [0.25, [127, 208, 187]], [0.5, [31, 174, 144]], [0.72, [243, 154, 99]], [1, [239, 75, 66]]];
  function heatRGB(h) {
    const stops = root.dataset.theme === "light" ? LIGHT_STOPS : DARK_STOPS;
    h = Math.max(0, Math.min(1, h || 0));
    for (let i = 1; i < stops.length; i++) {
      if (h <= stops[i][0]) {
        const [p0, c0] = stops[i - 1];
        const [p1, c1] = stops[i];
        const t = (h - p0) / (p1 - p0);
        return c0.map((v, k) => Math.round(v + (c1[k] - v) * t));
      }
    }
    return stops[stops.length - 1][1];
  }
  const heatColor = (h) => "rgb(" + heatRGB(h).join(",") + ")";
  function heatInk(h) {
    const [r, g, b] = heatRGB(h);
    return 0.299 * r + 0.587 * g + 0.114 * b > 150;
  }
  function rampCSS() {
    const stops = [0, 0.25, 0.5, 0.72, 1].map((p) => heatColor(p) + " " + p * 100 + "%");
    return "linear-gradient(90deg," + stops.join(",") + ")";
  }
  const AUTHOR_COLORS = ["#2dd4bf", "#f59e7b", "#a78bfa", "#fbbf24", "#60a5fa", "#f472b6", "#a3e635", "#94a3b8", "#fb7185", "#38bdf8"];
  function authorColor(email) {
    const list = state ? state.report.authors : [];
    const i = list.findIndex((a) => a.email === email);
    return AUTHOR_COLORS[(i < 0 ? 7 : i) % AUTHOR_COLORS.length];
  }
  function authorName(email) {
    const a = state && state.report.authors.find((x) => x.email === email);
    return (a && a.name) || email || "-";
  }
  function initials(name) {
    const parts = String(name || "?").replace(/@.*/, "").split(/[\s._-]+/).filter(Boolean);
    return ((parts[0] || "?")[0] + (parts[1] ? parts[1][0] : "")).toUpperCase();
  }
  function avatar(email, cls) {
    return '<span class="avatar ' + (cls || "") + '" style="background:' + authorColor(email) + '" aria-hidden="true">' + esc(initials(authorName(email))) + "</span>";
  }

  // ---------- svg helpers ----------
  function svgEl(tag, attrs, parent) {
    const n = document.createElementNS(SVGNS, tag);
    for (const k in attrs) n.setAttribute(k, attrs[k]);
    if (parent) parent.appendChild(n);
    return n;
  }
  function newSVG(container, w, h) {
    container.innerHTML = "";
    const s = svgEl("svg", { viewBox: "0 0 " + w + " " + h, preserveAspectRatio: "none" });
    container.appendChild(s);
    return s;
  }
  function sparkline(values, color, w, h) {
    const max = Math.max(1, ...values);
    const step = values.length > 1 ? w / (values.length - 1) : w;
    const pts = values.map((v, i) => [i * step, h - (v / max) * (h - 4) - 2]);
    const line = pts.map((p, i) => (i ? "L" : "M") + p[0].toFixed(1) + " " + p[1].toFixed(1)).join("");
    const area = line + "L" + w + " " + h + "L0 " + h + "Z";
    const id = "sg" + Math.random().toString(36).slice(2, 8);
    return '<svg viewBox="0 0 ' + w + " " + h + '" preserveAspectRatio="none"><defs><linearGradient id="' + id + '" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="' + color + '" stop-opacity=".35"/><stop offset="1" stop-color="' + color + '" stop-opacity="0"/></linearGradient></defs>' +
      '<path d="' + area + '" fill="url(#' + id + ')"/><path class="line draw" style="--len:600;stroke:' + color + '" d="' + line + '" vector-effect="non-scaling-stroke"/></svg>';
  }

  // ---------- tooltip ----------
  const tip = $("#tooltip");
  function showTip(html, ev) {
    tip.innerHTML = html;
    tip.hidden = false;
    moveTip(ev);
  }
  function moveTip(ev) {
    const pad = 14;
    let x = ev.clientX + pad;
    let y = ev.clientY + pad;
    const r = tip.getBoundingClientRect();
    if (x + r.width > innerWidth - 8) x = ev.clientX - r.width - pad;
    if (y + r.height > innerHeight - 8) y = ev.clientY - r.height - pad;
    tip.style.left = x + "px";
    tip.style.top = y + "px";
  }
  const hideTip = () => { tip.hidden = true; };

  // ---------- empty state ----------
  function emptyHTML(text) {
    return '<div class="empty"><svg viewBox="0 0 120 90" aria-hidden="true"><rect class="e-box" x="6" y="6" width="56" height="78" rx="6"/><rect class="e-box" x="68" y="6" width="46" height="36" rx="6"/><rect class="e-box" x="68" y="48" width="46" height="36" rx="6"/><rect class="e-fill" x="74" y="54" width="14" height="10" rx="2"/></svg><div>' + esc(text) + "</div></div>";
  }

  // ---------- squarified treemap ----------
  function worst(row, side) {
    let s = 0, mx = -Infinity, mn = Infinity;
    for (const r of row) { s += r.a; mx = Math.max(mx, r.a); mn = Math.min(mn, r.a); }
    const s2 = s * s, side2 = side * side;
    return Math.max((side2 * mx) / s2, s2 / (side2 * mn));
  }
  function flush(row, x, y, w, h, place) {
    const s = row.reduce((t, r) => t + r.a, 0);
    if (w >= h) {
      const cw = s / h;
      let cy = y;
      for (const r of row) { const ih = r.a / cw; place(r, x, cy, cw, ih); cy += ih; }
      return [x + cw, y, w - cw, h];
    }
    const rh = s / w;
    let cx = x;
    for (const r of row) { const iw = r.a / rh; place(r, cx, y, iw, rh); cx += iw; }
    return [x, y + rh, w, h - rh];
  }
  function squarify(items, x, y, w, h, place) {
    const total = items.reduce((t, i) => t + i.v, 0);
    if (!total || w <= 0 || h <= 0) return;
    const scale = (w * h) / total;
    const rest = items.map((i) => Object.assign({}, i, { a: i.v * scale }));
    let row = [];
    while (rest.length) {
      const side = Math.min(w, h);
      const it = rest[0];
      if (!row.length || worst(row.concat(it), side) <= worst(row, side)) {
        row.push(it);
        rest.shift();
        continue;
      }
      [x, y, w, h] = flush(row, x, y, w, h, place);
      row = [];
    }
    if (row.length) flush(row, x, y, w, h, place);
  }
  function nodeValue(n, key) {
    if (!n.children || !n.children.length) return Math.max(1, n[key] || 0);
    let s = 0;
    for (const c of n.children) s += nodeValue(c, key);
    return s;
  }
  function findNode(n, path) {
    if (!path || n.path === path) return n;
    for (const c of n.children || []) {
      if (path === c.path || path.startsWith(c.path + "/")) return findNode(c, path);
    }
    return n;
  }
  function layoutTree(node, x, y, w, h, depth, out, key, mini) {
    const leaf = !node.children || !node.children.length;
    if (leaf) { out.push({ n: node, x, y, w, h, depth, leaf: true }); return; }
    let ix = x, iy = y, iw = w, ih = h;
    if (depth > 0) {
      out.push({ n: node, x, y, w, h, depth, leaf: false });
      const head = !mini && w > 70 && h > 40 ? 17 : 0;
      const pad = mini ? 1.5 : 3;
      ix += pad; iy += pad + head; iw -= 2 * pad; ih -= 2 * pad + head;
    }
    if (iw < 2 || ih < 2) return;
    const kids = node.children.map((c) => ({ c, v: nodeValue(c, key) })).sort((a, b) => b.v - a.v);
    squarify(kids, ix, iy, iw, ih, (k, rx, ry, rw, rh) => layoutTree(k.c, rx, ry, rw, rh, depth + 1, out, key, mini));
  }

  function drawTreemap(container, opts) {
    const tree = state.report.tree;
    const w = Math.max(200, container.clientWidth);
    const h = Math.max(160, container.clientHeight);
    const svg = newSVG(container, w, h);
    const base = opts.mini ? tree : findNode(tree, ui.focus);
    if (!base || !base.files) {
      container.innerHTML = emptyHTML("No files in this history yet.");
      return;
    }
    const cells = [];
    layoutTree(base, 0, 0, w, h, 0, cells, opts.mini ? "size" : ui.size, opts.mini);
    const hot = state.hotHeat;
    let i = 0;
    for (const c of cells) {
      if (c.w < 0.5 || c.h < 0.5) continue;
      const g = svgEl("g", { class: "tm-cell", style: "animation-delay:" + Math.min(600, i++ * 3) + "ms" }, svg);
      if (!c.leaf) {
        const r = svgEl("rect", { class: "tm-dir", x: c.x, y: c.y, width: c.w, height: c.h, rx: 4 }, g);
        if (!opts.mini && c.w > 70 && c.h > 40) {
          const t = svgEl("text", { class: "tm-dir-label", x: c.x + 6, y: c.y + 13 }, g);
          t.textContent = clip(c.n.name + "/", (c.w - 12) / 6.8);
          r.style.cursor = "zoom-in";
          t.style.pointerEvents = "none";
          r.addEventListener("click", () => { ui.focus = c.n.path; renderTreemap(); });
        }
        continue;
      }
      const f = c.n;
      const fill = ui.color === "owner" && !opts.mini ? authorColor(f.owner) : heatColor(f.heat);
      const rect = svgEl("rect", {
        class: "tm-file", x: c.x + 0.5, y: c.y + 0.5, width: Math.max(0, c.w - 1), height: Math.max(0, c.h - 1), rx: 3,
        fill, "data-path": f.path,
      }, g);
      if (ui.color === "owner" && !opts.mini) rect.setAttribute("fill-opacity", (0.35 + 0.65 * (f.ownerShare || 0)).toFixed(2));
      if (f.heat >= hot && c.w > 12 && c.h > 12 && ui.color === "heat") {
        svgEl("rect", { class: "tm-hot-ring", x: c.x + 2, y: c.y + 2, width: c.w - 4, height: c.h - 4, rx: 3 }, g);
      }
      if (!opts.mini && c.w > 58 && c.h > 20) {
        const dark = ui.color === "heat" && heatInk(f.heat);
        const t = svgEl("text", { class: "tm-label" + (dark ? " dark" : ""), x: c.x + 6, y: c.y + 15 }, g);
        t.textContent = clip(f.name, (c.w - 10) / 6.4);
        if (c.h > 36) {
          const s = svgEl("tspan", { class: "tm-sub", x: c.x + 6, dy: 14 }, t);
          s.textContent = f.changes + " commits";
        }
      }
      rect.addEventListener("mousemove", (ev) => {
        showTip("<b>" + esc(f.path) + "</b><span class=\"meta\">" + f.changes + " commits &middot; " + num(f.size) + " lines changed &middot; heat " + f.heat.toFixed(2) + "</span><span class=\"meta\">owner " + esc(authorName(f.owner)) + " (" + pct(f.ownerShare) + ")</span>", ev);
        const hv = $("#tm-hover");
        if (hv && !opts.mini) hv.textContent = f.path;
      });
      rect.addEventListener("mouseleave", hideTip);
      rect.addEventListener("click", () => (opts.mini ? (location.hash = "#/treemap") : openFile(f.path)));
    }
  }
  function clip(s, n) {
    n = Math.floor(n);
    if (n < 2) return "";
    return s.length > n ? s.slice(0, Math.max(1, n - 1)) + "…" : s;
  }

  // ---------- pages ----------
  function renderOverview() {
    const r = state.report, s = r.summary;
    $("#ov-lede").innerHTML = s.commits
      ? num(s.commits) + " commits by " + s.authors + " authors across " + num(s.files) + " files, " + num(s.spanDays) + " days of history."
      : "No commits found.";
    $("#ov-period").innerHTML = s.commits ? "<strong>" + day(s.first) + " &rarr; " + day(s.last) + "</strong>as of " + day(s.asOf) : "";

    const weeks = r.activity.weeks.map((w) => w.commits);
    const active = r.authors.filter((a) => a.idleDays < state.inactiveDays).length;
    const live = r.files.filter((f) => !f.gone);
    const topFiles = live.slice(0, 28);
    const shareBar = r.authors.map((a) => '<i style="flex:' + a.commits + ";background:" + authorColor(a.email) + '"></i>').join("");
    const soloPct = s.files ? s.soloFiles / s.files : 0;
    const busNames = r.busFactor.authors.map(authorName);
    const kpis = [
      { label: "Commits", value: num(s.commits), sub: '<span class="delta"><span class="a">+' + num(s.added) + '</span> <span class="d">-' + num(s.deleted) + "</span></span> lines", viz: sparkline(weeks.length ? weeks : [0, 0], "#22b89c", 200, 34) },
      { label: "Authors", value: s.authors, sub: active + " active in the last " + state.inactiveDays + " days", viz: '<div style="display:flex;gap:2px;height:10px;margin-top:14px;border-radius:5px;overflow:hidden">' + shareBar + "</div>" },
      { label: "Hotspots", value: s.hotspots, small: "of " + num(s.files), sub: "files with heat of " + state.hotHeat + " or more", viz: '<div style="display:grid;grid-template-columns:repeat(14,1fr);gap:2px;margin-top:4px">' + topFiles.map((f) => '<i title="' + esc(f.path) + '" style="height:13px;border-radius:2px;background:' + heatColor(f.heat) + '"></i>').join("") + "</div>" },
      { label: "Bus factor", value: s.busFactor, warn: s.busFactor <= 2, sub: busNames.length ? esc(busNames.join(", ")) : "no files yet", viz: busDots(s.busFactor, s.authors) },
      { label: "Single-owner files", value: s.soloFiles, warn: soloPct > 0.4, small: pct(soloPct), sub: s.orphaned + " with an inactive owner", viz: ringBar(soloPct, s.orphaned / Math.max(1, s.files)) },
    ];
    $("#kpis").innerHTML = kpis.map((k) => '<article class="card kpi' + (k.warn ? " warn" : "") + '"><div class="kpi-label">' + k.label + '</div><div class="kpi-value">' + k.value + (k.small ? "<small>" + k.small + "</small>" : "") + '</div><div class="kpi-sub">' + k.sub + '</div><div class="kpi-viz">' + k.viz + "</div></article>").join("");

    drawWeekly($("#ov-pulse"), r.activity.weeks, false);
    $("#ov-signals").innerHTML = signals().map((g) => '<li><span class="sig-icon ' + g.kind + '">' + g.icon + "</span><div><strong>" + g.title + "</strong><span>" + g.text + "</span></div></li>").join("") || "<li>" + emptyHTML("Nothing to report yet.") + "</li>";

    const hot = live.slice(0, 8);
    $("#ov-hot").innerHTML = hot.map((f, i) => '<li data-path="' + esc(f.path) + '"><span class="rank">' + (i + 1) + '</span><span class="path">' + pathHTML(f.path) + '</span><span class="heatbar"><i style="width:' + Math.max(4, f.heat * 100) + "%;background:" + heatColor(f.heat) + ";animation-delay:" + i * 60 + 'ms"></i></span><span class="num">' + f.commits + "</span></li>").join("") || emptyHTML("No files yet.");
    $$("#ov-hot li[data-path]").forEach((li) => li.addEventListener("click", () => openFile(li.dataset.path)));
    drawTreemap($("#ov-map"), { mini: true });
  }

  function busDots(value, total) {
    let out = '<svg viewBox="0 0 200 34">';
    const n = Math.max(1, total);
    const gap = Math.min(26, 190 / n);
    for (let i = 0; i < n; i++) {
      const on = i < value;
      out += '<circle cx="' + (8 + i * gap) + '" cy="17" r="7" fill="' + (on ? (value <= 2 ? "#ff6b5e" : "#f2b552") : "none") + '" stroke="' + (on ? "none" : "currentColor") + '" stroke-opacity=".3"/>';
    }
    return out + "</svg>";
  }
  function ringBar(f, orphan) {
    return '<div style="display:flex;height:10px;margin-top:14px;border-radius:5px;overflow:hidden;background:var(--line)"><i style="flex:' + orphan + ';background:#ff6b5e"></i><i style="flex:' + Math.max(0, f - orphan) + ';background:#f2b552"></i><i style="flex:' + (1 - f) + '"></i></div>';
  }

  function signals() {
    const r = state.report, s = r.summary, out = [];
    if (!s.commits) return out;
    const live = r.files.filter((f) => !f.gone);
    const top = live[0];
    if (top) out.push({ kind: "hot", icon: "!", title: esc(top.path) + " is the hottest file", text: top.commits + " commits and " + num(top.churn) + " lines changed; " + pct(top.commits / s.commits) + " of all commits touch it." });
    const names = r.busFactor.authors.map(authorName);
    out.push(s.busFactor <= 2
      ? { kind: "risk", icon: s.busFactor, title: "Bus factor of " + s.busFactor, text: "Losing " + esc(names.join(" and ")) + " would orphan more than half of the files." }
      : { kind: "ok", icon: s.busFactor, title: "Bus factor of " + s.busFactor, text: "Knowledge is spread: " + esc(names.join(", ")) + " would all have to leave before half the files lose their keepers." });
    const gone = r.authors.filter((a) => a.idleDays >= state.inactiveDays && a.owned > 0);
    for (const a of gone.slice(0, 2)) {
      out.push({ kind: "risk", icon: "?", title: a.owned + " files belong to " + esc(a.name || a.email), text: "Their last commit was " + a.idleDays + " days ago; " + a.solo + " of those files have no second keeper." });
    }
    const lead = r.authors.slice().sort((x, y) => y.owned - x.owned)[0];
    if (lead && s.files) out.push({ kind: lead.owned / s.files > 0.5 ? "risk" : "ok", icon: initials(lead.name), title: esc(lead.name || lead.email) + " owns " + lead.owned + " of " + s.files + " files", text: pct(lead.owned / s.files) + " of the live files have them as the top author." });
    const wk = r.activity.weekdays;
    const total = wk.reduce((a, b) => a + b, 0) || 1;
    const weekend = (wk[5] + wk[6]) / total;
    const busiest = wk.indexOf(Math.max(...wk));
    out.push({ kind: weekend > 0.2 ? "risk" : "ok", icon: "☀", title: pct(1 - weekend) + " of commits land on weekdays", text: ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"][busiest] + " is the busiest day; median file idle time is " + s.medianIdleDays + " days." });
    return out.slice(0, 5);
  }

  function drawWeekly(container, weeks, detailed) {
    if (!weeks.length) { container.innerHTML = emptyHTML("No weekly activity yet."); return; }
    const w = Math.max(320, container.clientWidth), h = container.clientHeight || 220;
    const m = { l: 30, r: 8, t: 10, b: 22 };
    const svg = newSVG(container, w, h);
    const defs = svgEl("defs", {}, svg);
    const lg = svgEl("linearGradient", { id: "band-grad", x1: 0, y1: 0, x2: 0, y2: 1 }, defs);
    svgEl("stop", { offset: 0, "stop-color": "#22b89c", "stop-opacity": 0.22 }, lg);
    svgEl("stop", { offset: 1, "stop-color": "#22b89c", "stop-opacity": 0 }, lg);
    const iw = w - m.l - m.r, ih = h - m.t - m.b;
    const maxC = Math.max(1, ...weeks.map((x) => x.commits));
    const maxL = Math.max(1, ...weeks.map((x) => x.churn));
    const bw = iw / weeks.length;
    const ax = svgEl("g", { class: "axis" }, svg);
    const ticks = niceTicks(maxC);
    for (const t of ticks) {
      const y = m.t + ih - (t / maxC) * ih;
      svgEl("line", { class: "gridline", x1: m.l, x2: w - m.r, y1: y, y2: y }, ax);
      const tx = svgEl("text", { x: m.l - 6, y: y + 3, "text-anchor": "end" }, ax);
      tx.textContent = t;
    }
    // churn band
    let band = "M" + m.l + " " + (m.t + ih);
    weeks.forEach((x, i) => { band += "L" + (m.l + i * bw + bw / 2).toFixed(1) + " " + (m.t + ih - (x.churn / maxL) * ih * 0.9).toFixed(1); });
    band += "L" + (m.l + iw) + " " + (m.t + ih) + "Z";
    svgEl("path", { class: "band", d: band }, svg);
    const peak = maxC;
    weeks.forEach((x, i) => {
      const bh = (x.commits / maxC) * ih;
      const b = svgEl("rect", {
        class: "bar grow" + (x.commits === peak ? " hot" : ""), x: m.l + i * bw + bw * 0.16, y: m.t + ih - bh,
        width: Math.max(1, bw * 0.68), height: bh, rx: Math.min(3, bw * 0.2), style: "animation-delay:" + i * 12 + "ms",
      }, svg);
      b.addEventListener("mousemove", (ev) => showTip("<b>week of " + x.start + "</b><span class=\"meta\">" + x.commits + " commits &middot; " + num(x.churn) + " lines &middot; " + x.authors + " authors</span>", ev));
      b.addEventListener("mouseleave", hideTip);
    });
    // month labels
    let lastMonth = "";
    weeks.forEach((x, i) => {
      const mo = x.start.slice(0, 7);
      if (mo !== lastMonth) {
        lastMonth = mo;
        const t = svgEl("text", { x: m.l + i * bw, y: h - 6 }, ax);
        t.textContent = new Date(x.start + "T00:00:00Z").toLocaleString("en-US", { month: "short", timeZone: "UTC" }) + (detailed || mo.endsWith("-01") ? " " + mo.slice(2, 4) : "");
      }
    });
  }
  function niceTicks(max) {
    const step = max <= 5 ? 1 : max <= 12 ? 2 : max <= 30 ? 5 : Math.ceil(max / 5 / 5) * 5;
    const out = [];
    for (let v = step; v <= max; v += step) out.push(v);
    return out;
  }

  function renderTreemap() {
    const tm = $("#treemap");
    drawTreemap(tm, { mini: false });
    const crumbs = ["<button type=\"button\" data-p=\"\">repo</button>"];
    if (ui.focus) {
      const parts = ui.focus.split("/");
      parts.forEach((p, i) => crumbs.push("<button type=\"button\" data-p=\"" + esc(parts.slice(0, i + 1).join("/")) + "\">" + esc(p) + "</button>"));
    }
    $("#tm-crumbs").innerHTML = crumbs.join("<span>/</span>") + (ui.focus ? "" : '<span class="hint">&nbsp; click a directory to zoom in</span>');
    $$("#tm-crumbs button").forEach((b) => b.addEventListener("click", () => { ui.focus = b.dataset.p; renderTreemap(); }));
    $("#tm-legend").innerHTML = ui.color === "heat"
      ? '<span>rarely changed</span><span class="ramp" style="background:' + rampCSS() + '"></span><span>hotspot</span>'
      : state.report.authors.slice(0, 8).map((a) => '<span class="chip"><i style="background:' + authorColor(a.email) + '"></i>' + esc(a.name || a.email) + "</span>").join("");
    renderStrip();
  }

  function renderStrip() {
    const recent = state.report.recent;
    const track = $("#strip-track");
    if (!recent.length) { track.innerHTML = '<span class="hint">No commits yet.</span>'; return; }
    const maxChurn = Math.max(1, ...recent.map((c) => c.added + c.deleted));
    const pill = (c, i) => '<div class="commit-pill" data-i="' + i + '" style="--c:' + authorColor(c.email) + '"><span class="cp-top"><span>' + esc(c.hash) + "</span><span>" + esc(c.author) + "</span><span>" + day(c.when) + '</span></span><span class="cp-subj">' + esc(c.subject) + '</span><span class="cp-churn" style="width:' + Math.max(8, (Math.log1p(c.added + c.deleted) / Math.log1p(maxChurn)) * 100) + '%"></span></div>';
    const html = recent.map(pill).join("");
    track.innerHTML = html + (reduced ? "" : html);
    track.style.setProperty("--flow", Math.max(40, recent.length * 2.2) + "s");
    const tm = $("#treemap");
    $$(".commit-pill", track).forEach((el) => {
      const c = recent[+el.dataset.i];
      el.addEventListener("mouseenter", (ev) => {
        const set = new Set(c.paths || []);
        tm.classList.add("dim");
        $$(".tm-file", tm).forEach((r) => r.classList.toggle("lit", set.has(r.dataset.path)));
        showTip("<b>" + esc(c.hash) + "</b> " + esc(c.subject) + '<span class="meta">' + esc(c.author) + " &middot; " + c.files + ' files &middot; <span class="delta"><span class="a">+' + c.added + '</span> <span class="d">-' + c.deleted + "</span></span></span>", ev);
      });
      el.addEventListener("mousemove", moveTip);
      el.addEventListener("mouseleave", () => { tm.classList.remove("dim"); hideTip(); });
    });
  }

  function renderHotspots() {
    const r = state.report;
    const q = ui.filter.toLowerCase();
    const live = r.files.filter((f) => !f.gone && (!q || f.path.toLowerCase().includes(q)));
    const maxChurn = Math.max(1, ...live.map((f) => f.churn));
    const rows = live.slice(0, 120).map((f, i) => '<tr data-path="' + esc(f.path) + '"><td class="num rank">' + (i + 1) + '</td><td class="path">' + pathHTML(f.path) + '</td><td class="num">' + f.commits +
      '</td><td><div class="churn"><span class="split" style="width:' + Math.max(10, (f.churn / maxChurn) * 90) + 'px"><i class="add" style="flex:' + f.added + '"></i><i class="del" style="flex:' + f.deleted + '"></i></span>' + num(f.churn) + "</div></td>" +
      '<td><span class="heat-chip"><i style="background:' + heatColor(f.heat) + '"></i>' + f.heat.toFixed(2) + "</span></td>" +
      '<td><span class="who">' + avatar(f.owner) + esc(authorName(f.owner)) + ' <span class="share">' + pct(f.authors[0] ? f.authors[0].share : 0) + "</span></span></td>" +
      '<td class="num meta">' + ago(f.idleDays) + "</td></tr>").join("");
    $("#hot-table tbody").innerHTML = rows;
    const empty = $("#hot-empty");
    empty.hidden = live.length > 0;
    if (!live.length) empty.innerHTML = emptyHTML(q ? "No file matches “" + ui.filter + "”." : "No files in this history yet.");
    $$("#hot-table tbody tr").forEach((tr) => tr.addEventListener("click", () => openFile(tr.dataset.path)));
    $("#largest").innerHTML = r.largest.map((c) => "<li>" + avatar(c.email) + '<div style="min-width:0"><div class="subj">' + esc(c.subject) + '</div><div class="meta mono">' + esc(c.hash) + " &middot; " + esc(c.author) + " &middot; " + day(c.when) + " &middot; " + c.files + ' files</div></div><span class="delta"><span class="a">+' + num(c.added) + '</span> <span class="d">-' + num(c.deleted) + "</span></span></li>").join("") || emptyHTML("No commits yet.");
  }

  function renderOwnership() {
    const r = state.report, s = r.summary;
    const total = Math.max(1, s.commits);
    // ring: one arc per author, sized by share of commits
    const R = 100, C = 2 * Math.PI * R;
    let off = 0;
    let arcs = "";
    r.authors.forEach((a, i) => {
      const len = (a.commits / total) * C;
      const inBus = r.busFactor.authors.includes(a.email);
      arcs += '<circle class="arc" r="' + (inBus ? R : R - 2) + '" cx="125" cy="125" stroke="' + authorColor(a.email) + '" stroke-width="' + (inBus ? 18 : 10) + '" stroke-dasharray="' + Math.max(0, len - 4).toFixed(1) + " " + C.toFixed(1) + '" stroke-dashoffset="' + (-off).toFixed(1) + '" transform="rotate(-90 125 125)" style="--len:' + C.toFixed(0) + ";animation-delay:" + i * 120 + 'ms"><title>' + esc(a.name) + " " + pct(a.share) + "</title></circle>";
      off += len;
    });
    const names = r.busFactor.authors.map(authorName);
    $("#bus").innerHTML = '<svg viewBox="0 0 250 250" aria-label="Bus factor ' + s.busFactor + '"><circle r="' + R + '" cx="125" cy="125" fill="none" stroke="var(--line)" stroke-width="18"/>' + arcs +
      '<text class="bus-num" x="125" y="140" text-anchor="middle">' + s.busFactor + '</text><text class="bus-cap" x="125" y="165" text-anchor="middle">bus factor</text></svg>' +
      "<p>" + (names.length ? "If " + esc(names.join(", ")) + " left, more than half of the " + r.busFactor.files + " live files would have no keeper." : "No live files yet.") + "</p>" +
      '<div class="legend-row">' + r.authors.map((a) => '<span><i style="background:' + authorColor(a.email) + '"></i>' + esc(a.name || a.email) + " " + pct(a.share) + "</span>").join("") + "</div>";

    $("#auth-hint").textContent = s.authors + " people, ranked by commits";
    const maxShare = Math.max(0.01, ...r.authors.map((a) => a.share));
    $("#authors").innerHTML = r.authors.map((a, i) => {
      const gone = a.idleDays >= state.inactiveDays;
      const inBus = r.busFactor.authors.includes(a.email);
      return '<div class="author">' + avatar(a.email, "lg") + "<div><h3>" + esc(a.name || a.email) + (gone ? '<span class="badge gone">inactive ' + a.idleDays + "d</span>" : "") + (inBus ? '<span class="badge bus">key person</span>' : "") + '</h3><div class="meta">' + esc(a.email) + " &middot; last commit " + day(a.last) + "</div></div>" +
        '<div class="stats"><div><b>' + a.commits + "</b>commits</div><div><b>" + a.owned + "</b>files owned</div><div><b>" + a.solo + "</b>single-owner</div></div>" +
        '<div class="sharebar"><i style="width:' + (a.share / maxShare) * 100 + "%;background:" + authorColor(a.email) + ";animation-delay:" + i * 80 + 'ms"></i></div></div>';
    }).join("") || emptyHTML("No authors yet.");

    // directory x author matrix
    const dirs = new Map();
    for (const f of r.files) {
      if (f.gone) continue;
      const top = f.path.includes("/") ? f.path.split("/")[0] + "/" : "(root)";
      const d = dirs.get(top) || { total: 0, by: {} };
      for (const sh of f.authors) { d.total += sh.commits; d.by[sh.email] = (d.by[sh.email] || 0) + sh.commits; }
      dirs.set(top, d);
    }
    const list = Array.from(dirs.entries()).sort((a, b) => b[1].total - a[1].total).slice(0, 10);
    const authors = r.authors.slice(0, 7);
    if (!list.length) $("#matrix").innerHTML = emptyHTML("No directories yet.");
    else {
      let t = "<table><thead><tr><th></th>" + authors.map((a) => "<th>" + esc(a.name || a.email) + "</th>").join("") + "</tr></thead><tbody>";
      for (const [name, d] of list) {
        t += '<tr><th class="dir">' + esc(name) + "</th>";
        for (const a of authors) {
          const f = (d.by[a.email] || 0) / d.total;
          const col = authorColor(a.email);
          t += '<td style="background:' + col + Math.round(Math.min(1, 0.06 + f) * 255).toString(16).padStart(2, "0") + '" title="' + esc(a.name) + " " + pct(f) + " of " + esc(name) + '">' + (f >= 0.05 ? pct(f) : "") + "</td>";
        }
        t += "</tr>";
      }
      $("#matrix").innerHTML = t + "</tbody></table>";
    }

    const idle = Object.fromEntries(r.authors.map((a) => [a.email, a.idleDays]));
    const orphan = r.solo.filter((f) => idle[f.owner] >= state.inactiveDays).length;
    $("#solo-hint").textContent = r.solo.length + " files, " + orphan + " with an inactive owner";
    const solo = r.solo.slice().sort((a, b) => (idle[b.owner] >= state.inactiveDays) - (idle[a.owner] >= state.inactiveDays) || b.score - a.score);
    $("#solo").innerHTML = solo.map((f) => '<li class="' + (idle[f.owner] >= state.inactiveDays ? "orphan" : "") + '" data-path="' + esc(f.path) + '"><span class="path">' + pathHTML(f.path) + '</span><span class="who">' + avatar(f.owner) + '</span><span class="share">' + pct(f.authors[0].share) + " &middot; " + f.commits + "c</span></li>").join("") || "<li>" + emptyHTML("Every file has more than one keeper.") + "</li>";
    $$("#solo li[data-path]").forEach((li) => li.addEventListener("click", () => openFile(li.dataset.path)));
  }

  function renderTimeline() {
    const r = state.report, a = r.activity;
    const busiest = a.weeks.reduce((b, w) => (w.commits > b.commits ? w : b), { commits: -1 });
    $("#weeks-hint").textContent = a.weeks.length ? a.weeks.length + " weeks; busiest was the week of " + busiest.start + " with " + busiest.commits + " commits" : "";
    drawWeekly($("#weeks"), a.weeks, true);

    // punchcard
    const pc = $("#punch");
    const w = Math.max(520, pc.clientWidth), h = 250;
    const svg = newSVG(pc, w, h);
    svg.setAttribute("preserveAspectRatio", "xMidYMid meet");
    const days = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];
    const ml = 40, mt = 10, cw = (w - ml - 8) / 24, ch = (h - mt - 26) / 7;
    let max = 1;
    a.punchcard.forEach((row) => row.forEach((v) => { max = Math.max(max, v); }));
    days.forEach((d, i) => { const t = svgEl("text", { x: 0, y: mt + i * ch + ch / 2 + 4 }, svg); t.textContent = d; });
    for (let hr = 0; hr < 24; hr += 3) { const t = svgEl("text", { x: ml + hr * cw + cw / 2, y: h - 6, "text-anchor": "middle" }, svg); t.textContent = String(hr).padStart(2, "0"); }
    a.punchcard.forEach((row, di) => row.forEach((v, hr) => {
      const cx = ml + hr * cw + cw / 2, cy = mt + di * ch + ch / 2;
      svgEl("circle", { cx, cy, r: 1.2, fill: "var(--line-2)" }, svg);
      if (!v) return;
      const c = svgEl("circle", { class: "dot" + (v === max ? " peak" : ""), cx, cy, r: Math.max(2, Math.sqrt(v / max) * Math.min(cw, ch) * 0.46), "fill-opacity": 0.35 + 0.65 * (v / max) }, svg);
      c.addEventListener("mousemove", (ev) => showTip("<b>" + days[di] + " " + String(hr).padStart(2, "0") + ":00</b><span class=\"meta\">" + v + " commits</span>", ev));
      c.addEventListener("mouseleave", hideTip);
    }));

    const maxD = Math.max(1, ...a.weekdays);
    $("#weekdays").innerHTML = a.weekdays.map((v, i) => '<div class="day-row' + (i >= 5 ? " weekend" : "") + '"><span>' + days[i] + '</span><span class="track"><i style="width:' + (v / maxD) * 100 + "%;animation-delay:" + i * 60 + 'ms"></i></span><span class="num">' + v + "</span></div>").join("") +
      '<div class="meta" style="margin-top:6px">Peak hour: ' + String(a.hours.indexOf(Math.max(...a.hours))).padStart(2, "0") + ":00 &middot; " + a.hours.slice(0, 7).reduce((x, y) => x + y, 0) + " commits between midnight and 07:00</div>";

    const bars = (list, color) => {
      const mx = Math.max(1, ...list.map((b) => b.files));
      return list.map((b) => '<div class="day-row" style="grid-template-columns:86px 1fr 34px"><span class="meta">' + esc(b.label) + '</span><span class="track"><i style="width:' + (b.files / mx) * 100 + "%;background:" + color + '"></i></span><span class="num">' + b.files + "</span></div>").join("");
    };
    $("#ages").innerHTML = "<div><h3>Age (first change)</h3>" + bars(r.ages, "linear-gradient(90deg,#135b52,#22b89c)") + "</div><div><h3>Idle (last change)</h3>" + bars(r.idle, "linear-gradient(90deg,#8a4a3a,#ff6b5e)") + "</div>";

    $("#recent").innerHTML = r.recent.slice(0, 9).map((c) => "<li>" + avatar(c.email) + '<div style="min-width:0"><div class="subj">' + esc(c.subject) + '</div><div class="meta mono">' + esc(c.hash) + " &middot; " + esc(c.author) + " &middot; " + esc(c.when.slice(0, 16).replace("T", " ")) + '</div></div><span class="delta"><span class="a">+' + c.added + '</span> <span class="d">-' + c.deleted + "</span></span></li>").join("") || emptyHTML("No commits yet.");
  }

  // ---------- drawer ----------
  function openFile(path) {
    const f = state.report.files.find((x) => x.path === path);
    if (!f) return;
    const idle = Object.fromEntries(state.report.authors.map((a) => [a.email, a.idleDays]));
    $("#dr-title").textContent = f.path;
    const touches = state.report.recent.filter((c) => (c.paths || []).includes(f.path)).slice(0, 6);
    let notes = "";
    if (f.heat >= state.hotHeat) notes += '<div class="dr-note">Hotspot: heat ' + f.heat.toFixed(2) + ". This file changes more than almost anything else in the repository.</div>";
    if (f.authors[0] && f.authors[0].share >= 0.8) {
      notes += '<div class="dr-note">' + esc(authorName(f.owner)) + " made " + pct(f.authors[0].share) + " of its commits" + (idle[f.owner] >= state.inactiveDays ? " and has been inactive for " + idle[f.owner] + " days" : "") + ". Nobody else knows it well.</div>";
    } else if (f.authors.length > 1) {
      notes += '<div class="dr-note ok">' + f.authors.length + " people have worked on this file; knowledge is shared.</div>";
    }
    $("#dr-body").innerHTML = '<div class="dr-stats"><div><b>' + f.commits + "</b>commits</div><div><b>" + num(f.churn) + '</b>lines changed</div><div><b style="color:' + heatColor(f.heat) + '">' + f.heat.toFixed(2) + "</b>heat</div><div><b>" + ago(f.ageDays).replace(" ago", "") + "</b>old</div><div><b>" + ago(f.idleDays) + "</b>last change</div><div><b>" + f.authors.length + "</b>authors</div></div>" +
      '<div class="dr-section">Authors</div>' + f.authors.map((a) => '<div class="dr-share">' + avatar(a.email) + '<span class="track"><i style="width:' + a.share * 100 + "%;background:" + authorColor(a.email) + '"></i></span><span class="num">' + pct(a.share) + "</span></div>").join("") +
      notes +
      '<div class="dr-section">First and last change</div><div class="meta">' + day(f.first) + " &rarr; " + day(f.last) + ' &middot; <span class="delta"><span class="a">+' + num(f.added) + '</span> <span class="d">-' + num(f.deleted) + "</span></span></div>" +
      (touches.length ? '<div class="dr-section">Recent commits</div><ol class="recent">' + touches.map((c) => "<li>" + avatar(c.email) + '<div style="min-width:0"><div class="subj">' + esc(c.subject) + '</div><div class="meta mono">' + esc(c.hash) + " &middot; " + day(c.when) + "</div></div><span></span></li>").join("") + "</ol>" : "");
    const d = $("#drawer");
    d.classList.add("open");
    d.setAttribute("aria-hidden", "false");
    $("#drawer-close").focus({ preventScroll: true });
  }
  function closeDrawer() {
    const d = $("#drawer");
    d.classList.remove("open");
    d.setAttribute("aria-hidden", "true");
  }
  $("#drawer-close").addEventListener("click", closeDrawer);
  addEventListener("keydown", (e) => { if (e.key === "Escape") closeDrawer(); });

  // ---------- routing ----------
  const pages = ["overview", "treemap", "hotspots", "ownership", "timeline", "about"];
  const renderers = { overview: renderOverview, treemap: renderTreemap, hotspots: renderHotspots, ownership: renderOwnership, timeline: renderTimeline, about: () => {} };
  function current() {
    const p = (location.hash.replace(/^#\/?/, "").split(/[?/]/)[0] || "overview");
    return pages.includes(p) ? p : "overview";
  }
  function route() {
    const p = current();
    $$(".page").forEach((s) => { s.hidden = s.dataset.page !== p; });
    $$(".nav a").forEach((a) => (a.dataset.route === p ? a.setAttribute("aria-current", "page") : a.removeAttribute("aria-current")));
    document.title = "gitpulse · " + p.charAt(0).toUpperCase() + p.slice(1);
    hideTip();
    if (state) renderers[p]();
  }
  addEventListener("hashchange", route);
  let resizeTimer = 0;
  addEventListener("resize", () => {
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(() => state && renderers[current()](), 150);
  });

  // ---------- controls ----------
  $$("[data-size]").forEach((b) => b.addEventListener("click", () => {
    ui.size = b.dataset.size;
    $$("[data-size]").forEach((x) => x.setAttribute("aria-pressed", String(x === b)));
    renderTreemap();
  }));
  $$("[data-color]").forEach((b) => b.addEventListener("click", () => {
    ui.color = b.dataset.color;
    $$("[data-color]").forEach((x) => x.setAttribute("aria-pressed", String(x === b)));
    renderTreemap();
  }));
  $("#hot-filter").addEventListener("input", (e) => { ui.filter = e.target.value; renderHotspots(); });
  $("#theme-toggle").addEventListener("click", () => {
    root.dataset.theme = root.dataset.theme === "dark" ? "light" : "dark";
    localStorage.setItem("gitpulse-theme", root.dataset.theme);
    if (state) renderers[current()]();
  });

  // ---------- data ----------
  function setLive(kind, text) {
    const l = $("#live");
    l.dataset.state = kind;
    $("#live-text").textContent = text;
  }
  function banner(text, cls) {
    const b = $("#banner");
    b.hidden = !text;
    b.className = "banner " + (cls || "");
    b.textContent = text || "";
  }
  async function load() {
    try {
      const res = await fetch("api/state", { headers: { "X-Gitpulse-Token": token }, cache: "no-store" });
      if (res.status === 401) {
        banner("This dashboard needs its access token. Open the address printed by 'gitpulse serve', which ends in ?token=...");
        setLive("down", "no token");
        return;
      }
      state = await res.json();
      version = state.version;
      $("#source-value").textContent = state.source || "-";
      $("#source-value").title = state.source || "";
      if (state.error) banner("Could not read the history: " + state.error);
      else if (state.demo) banner("Demo mode: a fictional team's history from testdata/demo.log. Run 'gitpulse serve -repo <dir>' for a real repository.", "demo");
      else banner("");
      route();
    } catch (err) {
      banner("Could not reach the gitpulse server: " + err.message);
      setLive("down", "offline");
    }
  }
  function listen() {
    if (!window.EventSource) return;
    const es = new EventSource("api/events?token=" + encodeURIComponent(token));
    es.addEventListener("open", () => setLive("live", "live"));
    es.addEventListener("state", (e) => {
      setLive("live", "live");
      try {
        if (JSON.parse(e.data).version !== version) load();
      } catch (_) { /* ignore malformed events */ }
    });
    es.addEventListener("error", () => setLive("down", "reconnecting"));
  }
  route();
  load().then(listen);
})();
