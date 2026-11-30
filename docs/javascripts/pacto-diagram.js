/* Pacto diagram component: boxes and arrows that open their details.
 *
 * Every diagram arrives as inline SVG, drawn at build time from a ```mermaid fence
 * by release/scripts/mkdocs_mermaid_hook.py:
 *   <figure class="pd-card"> <div class="pd-canvas"> <svg class="pd-svg"> ... </figure>
 * Details for boxes and arrows follow it, written in Markdown:
 *   <div class="pd-details">
 *     <section data-for="registry" data-kicker="Source"> <h2>Registry</h2> ... </section>
 *     <section data-for="registry-to-graph" data-kicker="Feeds the graph" data-tone="bad"> ... </section>
 *   </div>
 * Without this script, in print and for search those sections read as normal
 * text under the diagram. With it they leave the page and open in a drawer.
 *
 * A node's key is its Mermaid id; an arrow's key is "<from>-to-<to>". Ids use
 * letters and digits only, so Mermaid's edge ids (L_from_to_0) parse back. The key
 * is the URL hash of the open drawer; a hash naming a heading inside a section
 * opens that section, so deep links into the old prose still land.
 */
(function () {
  "use strict";

  const NARROW = matchMedia("(max-width: 640px)");
  const KINDS = ["actor", "agent", "service", "core", "registry", "cluster", "gate", "stage", "external", "bad", "unknown"];
  const items = new Map(); // key -> [{el, kind, partners}], one per drawing (desktop and phone)
  let drawer, lastTrigger = null, openKey = null, shifted = null, wired = false;
  let pushed = false; // the open drawer added a history entry of its own
  let backing = false; // closing it went back, and the browser has not arrived yet
  let pending = null; // a box opened while that step back is still landing
  let pagePath = null; // the page the drawings belong to

  const details = (key) => document.querySelector(`.pd-details section[data-for="${CSS.escape(key)}"]`);
  const visible = (el) => el.getClientRects().length > 0;
  // The label as read aloud: a line break between two words is a space.
  const textOf = (g) => {
    const l = g.querySelector(".nodeLabel") || g;
    const w = document.createTreeWalker(l, NodeFilter.SHOW_TEXT);
    const parts = [];
    while (w.nextNode()) parts.push(w.currentNode.nodeValue);
    return parts.join(" ").trim().replace(/\s+/g, " ");
  };

  function enhance(svg) {
    const nodes = new Map();
    for (const g of svg.querySelectorAll("g.node")) {
      const m = (g.id || "").match(/flowchart-([A-Za-z0-9]+)-\d+$/);
      if (m) nodes.set(m[1], g);
    }
    // Boxes, in document order: they come first in the tab order.
    for (const [key, g] of nodes) {
      const d = details(key);
      if (!d) continue;
      const kind = KINDS.find((k) => g.classList.contains(k)) || "service";
      wire(g, key, kind, `${textOf(g)}. ${d.dataset.kicker || ""}`.trim());
    }
    // Arrows: the wide transparent twin of each path, drawn after the boxes.
    for (const hit of svg.querySelectorAll("path.pd-hit")) {
      const m = (hit.dataset.id || "").match(/L_([A-Za-z0-9]+)_([A-Za-z0-9]+)_\d+$/);
      if (!m) continue;
      const key = `${m[1]}-to-${m[2]}`, d = details(key);
      if (!d) continue;
      const path = svg.querySelector(`path.flowchart-link[data-id="${hit.dataset.id}"]`);
      const lab = svg.querySelector(`.edgeLabel .label[data-id="${hit.dataset.id}"]`);
      const le = lab && lab.closest(".edgeLabel");
      const tone = d.dataset.tone || "";
      if (tone) [path, le].forEach((e) => e && e.classList.add(`tone-${tone}`));
      if (le) le.classList.add("pd-wired");
      const from = nodes.has(m[1]) ? textOf(nodes.get(m[1])) : m[1];
      const to = nodes.has(m[2]) ? textOf(nodes.get(m[2])) : m[2];
      const text = le ? le.textContent.trim() : "";
      wire(hit, key, "edge", `Arrow from ${from} to ${to}${text ? ": " + text : ""}`, [path, le]);
      if (le) {
        le.addEventListener("click", () => open(key, hit));
        le.addEventListener("mouseenter", () => hot([path, le, hit], true));
        le.addEventListener("mouseleave", () => hot([path, le, hit], false));
      }
    }
  }

  function hot(els, on) {
    els.forEach((e) => e && e.classList.toggle("is-hot", on));
  }

  function wire(el, key, kind, name, partners = []) {
    el.classList.add("pd-item");
    el.setAttribute("tabindex", "0");
    el.setAttribute("role", "button");
    el.setAttribute("aria-label", name);
    el.setAttribute("aria-haspopup", "dialog");
    el.dataset.key = key;
    if (!items.has(key)) items.set(key, []);
    items.get(key).push({ el, kind, partners });
    el.addEventListener("click", () => open(key, el));
    el.addEventListener("keydown", (e) => {
      if (e.key === "Enter" || e.key === " ") { e.preventDefault(); open(key, el); }
    });
    if (partners.length) {
      el.addEventListener("mouseenter", () => hot(partners, true));
      el.addEventListener("mouseleave", () => hot(partners, false));
      el.addEventListener("focus", () => hot(partners, true));
      el.addEventListener("blur", () => hot(partners, false));
    }
  }

  // The drawing the reader sees: the desktop and the phone drawing both carry the item.
  const shown = (key) => {
    const list = items.get(key) || [];
    return list.find((it) => visible(it.el)) || list[0];
  };

  function buildDrawer() {
    drawer = document.createElement("div");
    drawer.className = "pd-drawer";
    drawer.setAttribute("role", "dialog");
    drawer.setAttribute("aria-modal", "false");
    drawer.setAttribute("aria-labelledby", "pd-title");
    drawer.inert = true;
    drawer.innerHTML = `
      <div class="pd-sheet md-typeset">
        <span class="pd-grip" aria-hidden="true"></span>
        <button type="button" class="pd-close" aria-label="Close details">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"/></svg>
        </button>
        <p class="pd-kicker"><span class="pd-swatch" aria-hidden="true"></span><span class="pd-kicker-text"></span></p>
        <h2 id="pd-title" class="pd-title" tabindex="-1"></h2>
        <div class="pd-body"></div>
      </div>`;
    document.body.appendChild(drawer);
    drawer.querySelector(".pd-close").addEventListener("click", () => close(true));
  }

  // The drawer is laid over the page and never moves it; when it would cover the
  // selected item, the drawing slides left (a transform, so nothing reflows).
  function keepInView(el) {
    unshift();
    if (NARROW.matches) return;
    const svg = el.ownerSVGElement || el.closest("svg");
    const sheet = drawer.querySelector(".pd-sheet").getBoundingClientRect();
    const box = el.getBoundingClientRect();
    const over = box.right + 16 - (innerWidth - sheet.width);
    if (over <= 0) return;
    const room = svg.getBoundingClientRect().left - 8;
    const dx = Math.min(over, Math.max(0, room));
    if (dx <= 0) return;
    svg.style.transform = `translateX(${-dx}px)`;
    shifted = svg;
  }

  function unshift() {
    if (shifted) shifted.style.transform = "";
    shifted = null;
  }

  function open(key, trigger, fromHash) {
    // A hash event can arrive late, after the step that caused it was overtaken.
    // The drawer it names is already open, or a step back is still landing and
    // brings a hash event of its own: either way it changes nothing, and the box
    // the reader opened keeps the focus to return to.
    if (fromHash && (key === openKey || backing)) return;
    // Going back is asynchronous: a box opened before it lands opens after it,
    // so its new history entry never races the one being taken back.
    if (backing) { pending = () => open(key, trigger, fromHash); return; }
    const it = shown(key), d = details(key);
    if (!it || !d) return;
    const prev = openKey && shown(openKey);
    if (prev) { prev.el.classList.remove("is-open"); hot(prev.partners, false); }
    const wasOpen = !!openKey;
    openKey = key;
    lastTrigger = trigger || it.el;
    it.el.classList.add("is-open");
    hot(it.partners, true);
    drawer.dataset.kind = it.kind;
    drawer.dataset.tone = d.dataset.tone || "";
    drawer.querySelector(".pd-kicker-text").textContent = d.dataset.kicker || "";
    const h = d.querySelector("h2");
    drawer.querySelector(".pd-title").textContent = h ? h.textContent.replace(/¶$/, "").trim() : key;
    const body = drawer.querySelector(".pd-body");
    body.innerHTML = "";
    for (const c of d.children) if (c !== h) body.appendChild(c.cloneNode(true));
    // Ids stay unique on the page, and the empty line-number anchors of a code
    // block point back at the hidden copy.
    body.querySelectorAll('a[name^="__codelineno"]').forEach((n) => n.remove());
    body.querySelectorAll("[id]").forEach((n) => n.removeAttribute("id"));
    // The onward-link look belongs to the drawer's "next" list only: the last
    // list, when every item opens with a link. A list of facts keeps its bullets.
    const last = body.lastElementChild;
    const opensWithLink = (li) => {
      const first = [...li.childNodes].find((n) => n.nodeType !== 3 || n.nodeValue.trim());
      return !!first && (first.nodeName === "A" || (first.nodeName === "P" && opensWithLink(first)));
    };
    if (last && last.tagName === "UL" && [...last.children].every(opensWithLink)) last.classList.add("pd-next");
    drawer.inert = false;
    drawer.classList.add("is-open");
    // scrollable-focus.js gives a code block that scrolls sideways a tab stop; it
    // measures again on resize, which reaches the copies in the drawer.
    requestAnimationFrame(() => dispatchEvent(new Event("resize")));
    drawer.querySelector(".pd-sheet").scrollTop = 0;
    keepInView(it.el);
    // The first box opened adds a history entry, so the back button closes an open drawer.
    if (!fromHash && location.hash.slice(1) !== key) {
      if (wasOpen) history.replaceState(history.state, "", `#${key}`);
      else { history.pushState({ pd: 1 }, "", `#${key}`); pushed = true; }
    }
    if (!fromHash) drawer.querySelector(".pd-title").focus({ preventScroll: true });
    try { localStorage.setItem("pd-hint-seen", "1"); } catch (e) { /* private mode */ }
    document.querySelectorAll(".pd-hint").forEach((n) => n.classList.add("is-done"));
  }

  function close(returnFocus, fromHistory) {
    if (!openKey) return;
    const it = shown(openKey);
    if (it) { it.el.classList.remove("is-open"); hot(it.partners, false); }
    const focusWasInside = drawer.contains(document.activeElement);
    drawer.classList.remove("is-open");
    drawer.inert = true;
    openKey = null;
    unshift();
    // A drawer the reader opened added one history entry; closing it by Escape,
    // the close button or a click outside takes that entry back, so Back never
    // steps over a closed drawer. A drawer opened from a link added none, so its
    // hash is dropped in place.
    if (fromHistory) pushed = false;
    else if (pushed) { pushed = false; backing = true; history.back(); }
    else history.replaceState(null, "", location.pathname + location.search);
    if ((returnFocus || focusWasInside) && lastTrigger && lastTrigger.isConnected) lastTrigger.focus({ preventScroll: true });
  }

  // A hash is a key, or the anchor of a heading inside a details section.
  function keyOf(hash) {
    if (!hash) return null;
    if (items.has(hash)) return hash;
    const target = document.getElementById(hash);
    const section = target && target.closest(".pd-details section[data-for]");
    return section && items.has(section.dataset.for) ? section.dataset.for : null;
  }

  function fromHash() {
    const key = keyOf(decodeURIComponent(location.hash.slice(1)));
    if (key) open(key, null, true);
    else close(false, true);
  }

  // Runs on the first load and again after every instant navigation, which swaps
  // the page content and leaves the window standing.
  function page() {
    if (openKey) close(false, true);
    pushed = backing = false;
    pending = null;
    pagePath = location.pathname;
    items.clear();
    if (!drawer || !drawer.isConnected) buildDrawer();
    let seen = false;
    try { seen = localStorage.getItem("pd-hint-seen") === "1"; } catch (e) { /* private mode */ }
    if (seen) document.querySelectorAll(".pd-hint").forEach((n) => n.classList.add("is-done"));
    document.querySelectorAll(".pd-card svg.pd-svg").forEach(enhance);
    if (location.hash) fromHash();
  }

  // navigation.tracking rewrites the hash to the heading in view on every
  // scroll. While a drawer is open the hash is the drawer's, so a rewrite that
  // would drop it waits until the drawer closes.
  // ponytail: wraps history.replaceState; drop it if the theme gains a hook for this.
  const replaceState = history.replaceState.bind(history);
  function keepDrawerHash() {
    history.replaceState = function (state, title, url) {
      if (openKey && url !== undefined && new URL(String(url), location.href).hash !== `#${openKey}`) return;
      return replaceState(state, title, url);
    };
  }

  function start() {
    if (wired) return;
    wired = true;
    keepDrawerHash();
    if (window.document$) window.document$.subscribe(page);
    else page();
    document.addEventListener("keydown", (e) => { if (e.key === "Escape" && openKey) close(true); });
    document.addEventListener("pointerdown", (e) => {
      if (!openKey || drawer.contains(e.target) || e.target.closest(".pd-item, .pd-edge-label")) return;
      close(false);
    });
    // A step through history that only opens or closes a drawer stays on this
    // page: the theme's instant navigation would reload it on the first popstate
    // it sees, even for a hash. overrides/main.html adds a popstate listener ahead
    // of the theme's that asks this one and keeps such a step from the theme;
    // hashchange still follows and opens or closes the drawer.
    window.pdOwnsHistoryStep = () => {
      const own = backing || !!openKey || !!keyOf(decodeURIComponent(location.hash.slice(1)));
      backing = false;
      const next = pending;
      pending = null;
      if (next) setTimeout(next);
      return own && location.pathname === pagePath;
    };
    window.addEventListener("hashchange", fromHash);
    // The phone and desktop drawings are different elements: reopen on the one shown.
    NARROW.addEventListener("change", () => {
      const k = openKey, p = pushed;
      if (k) { close(false, true); open(k, null, true); pushed = p; }
    });
  }

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", start);
  else start();
})();
