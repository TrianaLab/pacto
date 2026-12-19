"""MkDocs hook: every diagram is drawn at build time and shipped as inline SVG.

A ```mermaid fence renders as `<pre class="pd-mermaid">` (mkdocs.yml). On each
page (on_page_content) this hook replaces it with `<figure class="pd-card">`: a
placeholder for the drawing, the one-line caption the fence names in a
`%% caption: ...` comment and, on a page with details, the "Select a box or arrow
for details" hint. No Mermaid source is left in the page, so a reader without
JavaScript sees the drawing and the caption, never the diagram's text.

Drawing happens once per build. The first page written (on_post_page) draws every
fence of the build that the cache does not hold, in one run of
release/scripts/render_diagrams.mjs, and each later page reuses the result. The
renderer runs the Mermaid that pkg/dashboard/frontend locks in the Chromium of
the Playwright that package locks; a runner with no Chromium yet (`npm ci
--ignore-scripts` installs none) gets it from `npx playwright install chromium`
on first use. A flow written left to right comes back as two drawings, one that
fits the desktop column and one that fits a phone, and CSS shows the one that
fits. Light and dark come from CSS variables on the page, so one drawing serves
both.

Drawings are cached under .cache/diagrams/, keyed by the fence and the renderer
(the Mermaid package file and render_diagrams.mjs), so a rebuild that changed no
diagram starts no browser. The reader's browser never downloads Mermaid:
javascripts/pacto-diagram.js only wires boxes, arrows and the details drawer on
the static SVG.

A missing Mermaid package is a hard error before any page converts, and so is a
diagram with no caption: the caption tells the reader what to notice, and it
stays in the HTML for search, print and readers without JavaScript.

Details for boxes and arrows follow the fence as a `<div class="pd-details"
markdown>` of `<section data-for="key" markdown>` blocks, each opening with an h2
(the drawer's title). Their headings keep their anchors, so an old deep link
still lands, but they leave the page's table of contents: the drawer is where a
reader meets them.
"""
from __future__ import annotations

import hashlib
import html
import json
import os
import re
import subprocess

from mkdocs.exceptions import PluginError

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
FRONTEND = os.path.join(ROOT, "pkg", "dashboard", "frontend")
MERMAID_PKG = os.path.join(FRONTEND, "node_modules", "mermaid", "package.json")
RENDERER = os.path.join(ROOT, "release", "scripts", "render_diagrams.mjs")
CACHE = os.path.join(ROOT, ".cache", "diagrams")

FENCE = re.compile(r'<pre class="pd-mermaid"><code>(.*?)</code></pre>', re.S)
CAPTION = re.compile(r"^\s*%%\s*caption:\s*(.+?)\s*$", re.M)
PLACEHOLDER = re.compile(r"<!--pd-diagram:([0-9a-f]+)-->")
DETAILS = re.compile(r'<div class="pd-details">.*?</section>\s*</div>', re.S)
DETAIL_HEADING_ID = re.compile(r'<h[2-6] id="([^"]+)"')

# id -> Mermaid source, for every diagram of the current build.
_pending: dict[str, str] = {}
_drawn: dict[str, dict] = {}


def renderer_version() -> str:
    if not os.path.isfile(MERMAID_PKG):
        raise PluginError(
            "diagram renderer missing: pkg/dashboard/frontend/node_modules/mermaid\n"
            "The docs site draws its diagrams at build time with the frontend's pinned "
            "Mermaid, so that dependency has to be installed first:\n"
            "  make docs-build   (or: cd pkg/dashboard/frontend && npm ci)"
        )
    h = hashlib.sha256()
    for path in (MERMAID_PKG, RENDERER):
        with open(path, "rb") as fh:
            h.update(fh.read())
    return h.hexdigest()


def on_pre_build(config):
    _pending.clear()
    _drawn.clear()
    renderer_version()  # fail before converting a single page


def card(source: str, where: str, version: str, hint: bool) -> str:
    """One rendered fence, as the figure the drawing goes into."""
    code = html.unescape(source).strip()
    caption = CAPTION.search(code)
    if not caption:
        raise PluginError(
            f"{where}: a mermaid diagram has no caption. Add one line after the "
            "diagram type, for example `%% caption: Each consumer gets its own verdict.`"
        )
    key = hashlib.sha256((version + code).encode()).hexdigest()[:16]
    _pending[key] = code
    return (
        '<figure class="pd-card">'
        f"<!--pd-diagram:{key}-->"
        + ('<p class="pd-hint">Select a box or arrow for details</p>' if hint else "")
        + f"<figcaption>{html.escape(caption.group(1), quote=False)}</figcaption>"
        "</figure>"
    )


def drop_from_toc(items, ids: set[str]):
    """The table of contents without the entries whose anchor is in `ids`."""
    kept = []
    for item in items:
        item.children = drop_from_toc(item.children, ids)
        if item.id not in ids:
            kept.append(item)
    return kept


def on_page_content(content, page, config, files):
    version = renderer_version()
    hint = '<div class="pd-details">' in content
    content = FENCE.sub(lambda m: card(m.group(1), page.file.src_uri, version, hint), content)
    ids = {i for block in DETAILS.findall(content) for i in DETAIL_HEADING_ID.findall(block)}
    if ids:
        page.toc.items = drop_from_toc(page.toc.items, ids)
    return content


def draw_pending() -> None:
    os.makedirs(CACHE, exist_ok=True)
    missing = []
    for key, code in _pending.items():
        if key in _drawn:
            continue
        path = os.path.join(CACHE, key + ".json")
        if os.path.isfile(path):
            with open(path, encoding="utf-8") as fh:
                _drawn[key] = json.load(fh)
        else:
            missing.append({"id": "pd-" + key, "code": code})
    if not missing:
        return
    proc = subprocess.run(
        ["node", RENDERER], input=json.dumps(missing), capture_output=True, text=True, cwd=ROOT
    )
    if proc.returncode != 0:
        raise PluginError(f"drawing the diagrams failed:\n{proc.stderr.strip()}")
    for item_id, drawing in json.loads(proc.stdout).items():
        key = item_id.removeprefix("pd-")
        with open(os.path.join(CACHE, key + ".json"), "w", encoding="utf-8") as fh:
            json.dump(drawing, fh)
        _drawn[key] = drawing


def canvas(key: str) -> str:
    """The drawing: left to right on a desktop when one fits, top to bottom otherwise."""
    d = _drawn[key]
    if not d.get("wide"):
        return f'<div class="pd-canvas">{d["tall"]}</div>'
    return (
        '<div class="pd-canvas pd-flip">'
        f'<div class="pd-v pd-v-wide">{d["wide"]}</div>'
        f'<div class="pd-v pd-v-tall">{d["tall"]}</div>'
        "</div>"
    )


def on_post_page(output, page, config):
    if not PLACEHOLDER.search(output):
        return output
    draw_pending()
    return PLACEHOLDER.sub(lambda m: canvas(m.group(1)), output)
