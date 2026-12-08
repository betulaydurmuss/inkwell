/* inkwell panel: routing, data and the views. */
(function () {
  "use strict";

  const $ = (s, r) => (r || document).querySelector(s);
  const esc = (s) => String(s == null ? "" : s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  const pageEl = $("#page");

  const VIEWS = {
    page: { render: readView, nav: "" },
    edit: { render: editView, nav: "" },
    pages: { render: pagesView },
    tags: { render: tagsView },
    map: { render: mapView },
    changes: { render: changesView },
    search: { render: searchView, nav: "" },
  };

  const state = { meta: null, route: null, seq: 0, dirty: false, editing: null };

  /* ---------- token and API ---------- */
  const params = new URLSearchParams(location.search);
  let token = "";
  try {
    if (params.get("token")) sessionStorage.setItem("inkwell-token", params.get("token"));
    token = sessionStorage.getItem("inkwell-token") || "";
  } catch (e) {
    token = params.get("token") || "";
  }
  const auth = () => (token ? { Authorization: "Bearer " + token } : {});

  async function api(path, opts) {
    opts = opts || {};
    const headers = Object.assign({}, auth());
    if (opts.body) headers["Content-Type"] = "application/json";
    if (opts.method === "PUT") headers["X-Inkwell-Action"] = "1";
    const res = await fetch(path, { method: opts.method || "GET", headers, body: opts.body });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      const err = new Error(data.error || res.status + " " + res.statusText);
      err.status = res.status;
      err.data = data;
      throw err;
    }
    return data;
  }
  const pagePath = (slug) => "/api/pages/" + slug.split("/").map(encodeURIComponent).join("/");

  /* ---------- helpers ---------- */
  function day(iso) {
    const d = new Date(iso);
    return d.toLocaleDateString("en-GB", { day: "numeric", month: "long", year: "numeric" });
  }
  function ago(iso) {
    const s = (Date.now() - new Date(iso).getTime()) / 1000;
    if (s < 90) return "just now";
    if (s < 3600) return Math.round(s / 60) + " minutes ago";
    if (s < 86400) return Math.round(s / 3600) + " hours ago";
    const d = Math.round(s / 86400);
    return d === 1 ? "yesterday" : d < 30 ? d + " days ago" : day(iso);
  }
  const link = (slug, title, cls) => `<a href="#/page/${esc(slug)}"${cls ? ` class="${cls}"` : ""}>${esc(title)}</a>`;
  const plural = (n, one, many) => n + " " + (n === 1 ? one : many);
  function head(title, sub) {
    return `<div class="head"><h1>${esc(title)}</h1>${sub ? `<p>${sub}</p>` : ""}</div>`;
  }
  /* highlight bolds the words of a backlink's passage that name the page. */
  function highlight(text, words) {
    let out = esc(text);
    for (const w of words) {
      if (w.length < 3) continue;
      out = out.replace(new RegExp("\\b(" + w.replace(/[.*+?^${}()|[\]\\]/g, "\\$&") + ")\\b", "gi"), "<mark>$1</mark>");
    }
    return out;
  }

  /* ---------- live updates ---------- */
  function listen() {
    const es = new EventSource("/api/stream" + (token ? "?token=" + encodeURIComponent(token) : ""));
    es.addEventListener("change", (e) => {
      const c = JSON.parse(e.data);
      const r = state.route;
      if (!r) return;
      if (r.view === "edit") {
        if (state.editing && c.slugs.includes(state.editing) && !state.saving) {
          note("This page was changed elsewhere while you were editing.", null);
        }
        return;
      }
      if (r.view === "page" && !c.slugs.includes(r.slug) && !c.slugs.some((s) => (state.links || []).includes(s))) return;
      render();
    });
  }
  function note(text, go) {
    $("#notice-text").textContent = text;
    $("#notice-go").hidden = !go;
    $("#notice").hidden = false;
  }
  $("#notice-go").addEventListener("click", (e) => { e.preventDefault(); $("#notice").hidden = true; render(); });

  /* ---------- router ---------- */
  function parse() {
    const h = location.hash.replace(/^#\/?/, "");
    const [p, query] = h.split("?");
    const q = new URLSearchParams(query || "");
    const parts = p.split("/").filter(Boolean).map(decodeURIComponent);
    const view = parts[0] || "page";
    if (view === "page" || view === "edit") return { view, slug: parts.slice(1).join("/") || (state.meta && state.meta.home) || "", q };
    if (view === "tags" && parts[1]) return { view: "tags", tag: parts.slice(1).join("/"), q };
    return { view: VIEWS[view] ? view : "page", slug: "", q };
  }
  async function render() {
    const route = parse();
    if (state.route && state.route.view === "edit" && state.dirty && !(route.view === "edit" && route.slug === state.route.slug)) {
      if (!confirm("Leave without saving your changes?")) {
        history.replaceState(null, "", "#/edit/" + state.route.slug);
        return;
      }
      state.dirty = false;
    }
    state.route = route;
    const seq = ++state.seq;
    const nav = VIEWS[route.view].nav === undefined ? route.view : VIEWS[route.view].nav;
    document.querySelectorAll(".nav a").forEach((a) => a.classList.toggle("on", a.dataset.page === nav));
    $("#notice").hidden = true;
    try {
      const html = await VIEWS[route.view].render(route);
      if (seq !== state.seq) return;
      pageEl.innerHTML = html;
      const after = VIEWS[route.view].after;
      if (after) after(route);
    } catch (e) {
      if (seq !== state.seq) return;
      pageEl.innerHTML = `<div class="column"><p class="empty">${esc(e.message)}</p></div>`;
    }
  }
  window.addEventListener("hashchange", () => { render(); window.scrollTo(0, 0); });
  window.addEventListener("beforeunload", (e) => { if (state.dirty) e.preventDefault(); });

  /* ---------- reader ---------- */
  async function readView(route) {
    let p;
    try {
      p = await api(pagePath(route.slug));
    } catch (e) {
      if (e.status !== 404) throw e;
      return missingView(e.data);
    }
    if (p.slug !== route.slug) {
      history.replaceState(null, "", "#/page/" + p.slug);
      route.slug = p.slug;
    }
    state.links = p.outgoing.map((o) => o.slug);
    document.title = p.title + " · " + ((state.meta && state.meta.title) || "inkwell");
    const words = [p.title].concat(p.aliases || []).join(" ").split(/\s+/);
    const back = p.backlinks.length
      ? `<h3>Linked from ${p.backlinks.length === 1 ? "one page" : p.backlinks.length + " pages"}</h3><ul>${p.backlinks.map((b) => `<li>${link(b.slug, b.title)}<q>${highlight(b.context, words)}</q></li>`).join("")}</ul>`
      : `<h3>Linked from</h3><p class="empty">Nothing links here yet.</p>`;
    const out = p.outgoing.length
      ? `<h3>Links to</h3><p class="outgoing">${p.outgoing.map((o) => link(o.slug, o.title, o.exists ? "" : "missing")).join("")}</p>`
      : "";
    const outline = p.headings.filter((h) => h.level > 1 && h.level < 4);
    const ro = state.meta && state.meta.read_only;
    VIEWS.page.after = () => {
      const h = route.q.get("h");
      const target = h && document.getElementById(h);
      if (target) target.scrollIntoView();
      pageEl.querySelectorAll(".side a[data-h]").forEach((a) => a.addEventListener("click", (e) => {
        e.preventDefault();
        const t = document.getElementById(a.dataset.h);
        if (t) t.scrollIntoView({ behavior: "smooth" });
      }));
    };
    return `<div class="read">
      <article class="prose">
        ${p.tags.length ? `<p class="tags">${p.tags.map((t) => `<a class="tag" href="#/tags/${esc(t)}">#${esc(t)}</a>`).join("")}</p>` : ""}
        ${p.html}
        <p class="byline"><span>${esc(day(p.modified))}</span><span>${plural(p.words, "word", "words")}</span><span><code>${esc(p.path)}</code></span></p>
        <section class="back">${back}${out}</section>
      </article>
      <aside class="side"><div class="side-in">
        <div class="act">${ro ? "<span>read-only</span>" : `<a href="#/edit/${esc(p.slug)}">Edit this page</a>`}</div>
        ${outline.length ? `<h4>On this page</h4><ol>${outline.map((h) => `<li class="l${h.level}"><a href="#/page/${esc(p.slug)}?h=${esc(h.id)}" data-h="${esc(h.id)}">${esc(h.text)}</a></li>`).join("")}</ol>` : ""}
        <h4>Page</h4>
        <div class="facts">${plural(p.backlinks.length, "page links", "pages link")} here<br>${plural(p.outgoing.filter((o) => o.exists).length, "link", "links")} out${p.outgoing.some((o) => !o.exists) ? `, ${p.outgoing.filter((o) => !o.exists).length} to pages not written yet` : ""}<br>changed ${esc(ago(p.modified))}</div>
      </div></aside>
    </div>`;
  }
  function missingView(data) {
    const ro = state.meta && state.meta.read_only;
    const from = data.wanted_by || [];
    return `<div class="column prose missing-page">
      <h1>${esc(data.slug)}</h1>
      <p>There is no page here yet.${from.length ? ` ${from.length === 1 ? "One page links" : from.length + " pages link"} to it: ${from.map((s) => link(s, s)).join(", ")}.` : ""}</p>
      ${ro ? "" : `<p><a href="#/edit/${esc(data.slug)}">Write it</a></p>`}
    </div>`;
  }

  /* ---------- editor ---------- */
  async function editView(route) {
    let p = null;
    try {
      p = await api(pagePath(route.slug));
      if (p.slug !== route.slug) {
        history.replaceState(null, "", "#/edit/" + p.slug);
        route.slug = p.slug;
      }
    } catch (e) {
      if (e.status !== 404) throw e;
    }
    const title = p ? p.title : route.slug.split("/").pop().replace(/[-_]/g, " ").replace(/^./, (c) => c.toUpperCase());
    const source = p ? p.source : "# " + title + "\n\n";
    state.editing = route.slug;
    state.dirty = false;
    VIEWS.edit.after = () => bindEditor(route.slug, p ? p.hash : "", source);
    return `<div class="edit-bar"><h1>${p ? "Editing " + esc(p.title) : "New page: " + esc(title)}</h1>
        <span class="hint" id="ed-hint"></span>
        <button type="button" id="ed-cancel">Cancel</button><button type="button" class="save" id="ed-save" ${state.meta && state.meta.read_only ? "disabled" : ""}>Save</button></div>
      <div class="editor">
        <textarea id="ed-src" spellcheck="true" aria-label="Markdown source"></textarea>
        <div class="preview prose" id="ed-preview" aria-live="polite"></div>
      </div>`;
  }
  function bindEditor(slug, base, source) {
    const src = $("#ed-src"), prev = $("#ed-preview"), hint = $("#ed-hint"), save = $("#ed-save");
    src.value = source;
    let timer = null, n = 0;
    const show = async () => {
      const mine = ++n;
      try {
        const d = await api("/api/preview", { method: "POST", body: JSON.stringify({ slug, source: src.value }) });
        if (mine !== n) return;
        prev.innerHTML = d.html;
        hint.className = "hint";
        hint.textContent = plural(d.words, "word", "words") + (d.missing.length ? ` · links to ${d.missing.length === 1 ? "a page" : d.missing.length + " pages"} not written yet` : "");
      } catch (e) {
        hint.className = "hint err";
        hint.textContent = e.message;
      }
    };
    src.addEventListener("input", () => {
      state.dirty = src.value !== source;
      clearTimeout(timer);
      timer = setTimeout(show, 250);
    });
    src.addEventListener("keydown", (e) => {
      if ((e.ctrlKey || e.metaKey) && e.key === "s") { e.preventDefault(); save.click(); }
    });
    $("#ed-cancel").addEventListener("click", () => { location.hash = "#/page/" + slug; });
    save.addEventListener("click", async () => {
      save.disabled = true;
      state.saving = true;
      try {
        await api(pagePath(slug), { method: "PUT", body: JSON.stringify({ source: src.value, base }) });
        state.dirty = false;
        location.hash = "#/page/" + slug;
      } catch (e) {
        hint.className = "hint err";
        hint.textContent = e.message;
        save.disabled = false;
      } finally {
        state.saving = false;
      }
    });
    show();
    src.focus();
  }

  /* ---------- pages ---------- */
  async function pagesView() {
    const pages = await api("/api/pages");
    const groups = new Map();
    for (const p of pages) {
      const c = (p.title[0] || "#").toUpperCase();
      const k = /\p{L}/u.test(c) ? c : "#";
      if (!groups.has(k)) groups.set(k, []);
      groups.get(k).push(p);
    }
    const words = pages.reduce((n, p) => n + p.words, 0);
    return head("Pages", `${plural(pages.length, "page", "pages")}, ${words.toLocaleString("en-GB")} words`) +
      `<div class="az">${[...groups].map(([k, ps]) => `<section><h2>${esc(k)}</h2><ul>${ps.map((p) => `<li>${link(p.slug, p.title)}<small>${p.backlinks || ""}</small></li>`).join("")}</ul></section>`).join("")}</div>`;
  }

  /* ---------- tags ---------- */
  async function tagsView(route) {
    if (route.tag) {
      const pages = await api("/api/pages?tag=" + encodeURIComponent(route.tag));
      return `<div class="column">` + head("#" + route.tag, `${plural(pages.length, "page", "pages")} · <a href="#/tags">all tags</a>`) +
        `<ul class="list">${pages.map((p) => `<li>${link(p.slug, p.title)}<small>${esc(ago(p.modified))}</small><p>${p.tags.filter((t) => t !== route.tag).map((t) => `<a class="tag" href="#/tags/${esc(t)}">#${esc(t)}</a>`).join(" ")}</p></li>`).join("")}</ul></div>`;
    }
    const tags = await api("/api/tags");
    return `<div class="column">` + head("Tags", plural(tags.length, "tag", "tags")) +
      `<p class="cloud">${tags.map((t) => `<a href="#/tags/${esc(t.name)}">#${esc(t.name)}</a><small>${t.pages.length}</small>`).join(" ")}</p></div>`;
  }

  /* ---------- map ---------- */
  async function mapView() {
    const g = await api("/api/graph");
    VIEWS.map.after = () => window.InkMap.draw($("#map"), g, (slug) => { location.hash = "#/page/" + slug; });
    return head("Map", `${plural(g.nodes.length, "page", "pages")} and ${plural(g.edges.length, "link", "links")} between them. Bigger dots are linked to more; dashed ones are not written yet.`) +
      `<div id="map"></div>`;
  }

  /* ---------- changes ---------- */
  async function changesView() {
    const c = await api("/api/changes?limit=40");
    const ro = state.meta && state.meta.read_only;
    const recent = c.recent.map((p) => `<li>${link(p.slug, p.title)}<small>${esc(ago(p.modified))}</small></li>`).join("");
    const wanted = c.wanted.length
      ? `<ul class="list">${c.wanted.map((w) => `<li>${link(w.slug, w.slug, "missing")}<small>${plural(w.from.length, "link", "links")}</small><p>from ${w.from.map((s) => link(s, s)).join(", ")}${ro ? "" : ` · <a href="#/edit/${esc(w.slug)}">write it</a>`}</p></li>`).join("")}</ul>`
      : `<p class="empty">Every link leads to a page.</p>`;
    const orphans = c.orphans.length
      ? `<ul class="list">${c.orphans.map((p) => `<li>${link(p.slug, p.title)}<small>${esc(ago(p.modified))}</small></li>`).join("")}</ul>`
      : `<p class="empty">Every page is linked from somewhere.</p>`;
    return head("Changes", "What moved lately, and what needs looking after.") +
      `<div class="two"><section><h3 class="section-label">Recently changed</h3><ul class="list">${recent}</ul></section>
      <section><h3 class="section-label">Wanted</h3>${wanted}<h3 class="section-label">Nothing links here</h3>${orphans}</section></div>`;
  }

  /* ---------- search ---------- */
  async function searchView(route) {
    const q = route.q.get("q") || "";
    $("#q").value = q;
    if (!q.trim()) return `<div class="column">${head("Search", "Type in the box above.")}</div>`;
    const rs = await api("/api/search?q=" + encodeURIComponent(q));
    const snip = (pieces) => pieces.map((p) => (p.hit ? `<mark>${esc(p.text)}</mark>` : esc(p.text))).join("");
    return `<div class="column">` + head("Search", `${plural(rs.length, "page", "pages")} for “${esc(q)}”`) +
      (rs.length ? `<ul class="list">${rs.map((r) => `<li>${link(r.slug, r.title)}<p>${snip(r.snippet)}</p></li>`).join("")}</ul>` : `<p class="empty">Nothing found. ${state.meta && !state.meta.read_only ? `<a href="#/edit/${esc(q.trim().toLowerCase().replace(/[^\p{L}\p{N}]+/gu, "-"))}">Start a page called ${esc(q)}</a>` : ""}</p>`) + "</div>";
  }
  let searchTimer = null;
  $("#q").addEventListener("input", () => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      const v = $("#q").value;
      const target = "#/search?q=" + encodeURIComponent(v);
      if (state.route && state.route.view === "search") history.replaceState(null, "", target), render();
      else if (v.trim()) location.hash = target;
    }, 200);
  });
  $("#find").addEventListener("submit", (e) => { e.preventDefault(); location.hash = "#/search?q=" + encodeURIComponent($("#q").value); });
  document.addEventListener("keydown", (e) => {
    if (e.target.matches("input, textarea")) return;
    if (e.key === "/") { e.preventDefault(); $("#q").focus(); }
    if (e.key === "e" && state.route && state.route.view === "page" && !(state.meta && state.meta.read_only)) location.hash = "#/edit/" + state.route.slug;
  });

  /* ---------- start ---------- */
  async function start() {
    try {
      state.meta = await api("/api/meta");
      const home = await api(pagePath(state.meta.home)).catch(() => null);
      state.meta.title = home ? home.title : "inkwell";
      $("#site").textContent = state.meta.title;
      $("#foot").innerHTML = `<span>${state.meta.mode === "demo" ? "demo: a sample notebook in a temporary folder" : esc(state.meta.dir)}</span>${state.meta.read_only ? "<span>read-only</span>" : ""}<span>inkwell ${esc(state.meta.version)}</span>`;
    } catch (e) {
      pageEl.innerHTML = `<div class="column"><p class="empty">${esc(e.message)}</p></div>`;
      return;
    }
    listen();
    render();
  }
  start();
})();
