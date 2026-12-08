/* inkwell map: the pages as dots and the links between them as threads,
   laid out by a small force simulation. */
(function () {
  "use strict";

  const NS = "http://www.w3.org/2000/svg";
  const el = (name, attrs) => {
    const e = document.createElementNS(NS, name);
    for (const k in attrs) e.setAttribute(k, attrs[k]);
    return e;
  };

  /* layout places nodes so that linked pages sit together and the rest
     keep their distance. It starts from a circle, so the same wiki comes
     out the same every time. */
  function layout(nodes, edges, w, h) {
    const n = nodes.length;
    nodes.forEach((d, i) => {
      const a = (2 * Math.PI * i) / Math.max(n, 1);
      d.x = w / 2 + Math.cos(a) * w * 0.3;
      d.y = h / 2 + Math.sin(a) * h * 0.3;
      d.vx = 0; d.vy = 0;
    });
    const k = Math.sqrt((w * h) / Math.max(n, 1)) * 0.8;
    const degree = new Map(nodes.map((d) => [d, 0]));
    for (const e of edges) { degree.set(e.s, degree.get(e.s) + 1); degree.set(e.t, degree.get(e.t) + 1); }
    for (let step = 0; step < 320; step++) {
      const heat = 1 - step / 320;
      for (let i = 0; i < n; i++) {
        const a = nodes[i];
        for (let j = i + 1; j < n; j++) {
          const b = nodes[j];
          let dx = a.x - b.x, dy = a.y - b.y;
          const d2 = Math.max(dx * dx + dy * dy, 1);
          // Far apart, they no longer push; a lone page then stays near the rest.
          if (d2 > 9 * k * k) continue;
          const f = (k * k) / d2;
          a.vx += dx * f * 0.02; a.vy += dy * f * 0.02;
          b.vx -= dx * f * 0.02; b.vy -= dy * f * 0.02;
        }
      }
      for (const e of edges) {
        const dx = e.t.x - e.s.x, dy = e.t.y - e.s.y;
        const d = Math.sqrt(dx * dx + dy * dy) || 1;
        const f = (d - k) / d * 0.04;
        e.s.vx += dx * f; e.s.vy += dy * f;
        e.t.vx -= dx * f; e.t.vy -= dy * f;
      }
      for (const d of nodes) {
        const pull = degree.get(d) ? 0.004 : 0.03;
        d.vx += (w / 2 - d.x) * pull;
        d.vy += (h / 2 - d.y) * pull;
        d.x += Math.max(-20, Math.min(20, d.vx)) * heat;
        d.y += Math.max(-20, Math.min(20, d.vy)) * heat;
        d.vx *= 0.6; d.vy *= 0.6;
      }
    }
    // Fit the drawing to the frame, leaving room on the right for labels.
    let x0 = Infinity, x1 = -Infinity, y0 = Infinity, y1 = -Infinity;
    for (const d of nodes) {
      x0 = Math.min(x0, d.x); x1 = Math.max(x1, d.x);
      y0 = Math.min(y0, d.y); y1 = Math.max(y1, d.y);
    }
    const sx = (w - 220) / Math.max(x1 - x0, 1), sy = (h - 60) / Math.max(y1 - y0, 1);
    const sc = Math.min(sx, sy, 3);
    const ox = (w - 160 - (x1 - x0) * sc) / 2, oy = (h - (y1 - y0) * sc) / 2;
    for (const d of nodes) {
      d.x = ox + (d.x - x0) * sc;
      d.y = oy + (d.y - y0) * sc;
    }
  }

  // name turns the slug of a page not written yet into a readable title.
  function name(slug) {
    const s = slug.split("/").pop().replace(/-/g, " ");
    return s.charAt(0).toUpperCase() + s.slice(1);
  }

  /* draw fills an element with the map of a graph from /api/graph. open is
     called with a slug when a dot is clicked. */
  function draw(host, graph, open) {
    const W = 1000, H = 620;
    const nodes = graph.nodes.map((p) => ({ slug: p.slug, title: p.title, size: p.backlinks + p.links, back: p.backlinks, want: false }));
    for (const w of graph.wanted) nodes.push({ slug: w.slug, title: name(w.slug), size: w.from.length, back: w.from.length, want: true });
    const by = new Map(nodes.map((d) => [d.slug, d]));
    const edges = [];
    for (const e of graph.edges) if (by.has(e.from) && by.has(e.to)) edges.push({ s: by.get(e.from), t: by.get(e.to) });
    for (const w of graph.wanted) for (const f of w.from) if (by.has(f)) edges.push({ s: by.get(f), t: by.get(w.slug), want: true });
    layout(nodes, edges, W, H);

    const svg = el("svg", { class: "map", viewBox: `0 0 ${W} ${H}`, role: "img", "aria-label": "Map of the pages and the links between them" });
    const lines = edges.map((e) => {
      const l = el("line", { x1: e.s.x.toFixed(1), y1: e.s.y.toFixed(1), x2: e.t.x.toFixed(1), y2: e.t.y.toFixed(1) });
      svg.appendChild(l);
      return { e, l };
    });
    const labels = new Map();
    const dots = new Map();
    for (const d of nodes) {
      const r = 2.5 + Math.sqrt(d.size) * 1.4;
      const c = el("circle", { cx: d.x.toFixed(1), cy: d.y.toFixed(1), r: r.toFixed(1), class: d.want ? "want" : "", tabindex: "0" });
      const title = el("title", {});
      title.textContent = d.want ? `${d.title} (not written yet)` : `${d.title}: linked from ${d.back}`;
      c.appendChild(title);
      svg.appendChild(c);
      dots.set(d.slug, c);
      const t = el("text", { x: (d.x + r + 4).toFixed(1), y: (d.y + 4).toFixed(1) });
      t.textContent = d.title;
      svg.appendChild(t);
      labels.set(d.slug, t);
      const go = () => open(d.slug);
      c.addEventListener("click", go);
      c.addEventListener("keydown", (ev) => { if (ev.key === "Enter") go(); });
      c.addEventListener("mouseenter", () => light(d.slug, true));
      c.addEventListener("mouseleave", () => light(d.slug, false));
      c.addEventListener("focus", () => light(d.slug, true));
      c.addEventListener("blur", () => light(d.slug, false));
    }
    function light(slug, on) {
      for (const { e, l } of lines) {
        if (e.s.slug === slug || e.t.slug === slug) {
          l.classList.toggle("hot", on);
          labels.get(e.s.slug).classList.toggle("hot", on);
          labels.get(e.t.slug).classList.toggle("hot", on);
        }
      }
      dots.get(slug).classList.toggle("hot", on && !by.get(slug).want);
      labels.get(slug).classList.toggle("hot", on);
    }
    host.replaceChildren(svg);
  }

  window.InkMap = { draw, layout };
})();
