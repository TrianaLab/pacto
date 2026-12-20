import { expect, test, type APIRequestContext, type Locator, type Page } from '@playwright/test';

// Level 6 of the taxonomy in CONTRIBUTING.md, applied to the
// documentation site instead of the dashboard: the real `mkdocs build --strict`
// output, served over HTTP, driven in Chromium.
//
// What the surrounding gates already prove, and therefore what this one must not
// re-prove: `make mermaid-check` parses every fence outside the site, and
// the dashboard renders no bundle documentation as a diagram. Neither
// one loads the MkDocs site, so neither can see the Material theme, the
// integration-doc injection hook, or instant navigation. Those three are the
// whole subject here.

/**
 * Every diagram this gate covers, with labels each one must actually paint.
 *
 * The number of entries per page is asserted against the built HTML, so adding a
 * diagram to one of these pages fails the gate until it is declared here.
 * Coverage cannot rot quietly.
 */
const CORE = {
  path: '/how-pacto-works/',
  diagrams: [
    ['Registry', 'Pacto compares', 'Operational graph', 'How much Pacto saw', 'Agents'],
    ['New revision', 'Semantic diff', 'Release gate', 'Stages', 'A person'],
    ['1 Service', '2 Offering', '3 Interface', '4 Adapter', '5 Producer and scope', 'The platform'],
  ],
};

// In CORE's nav tab: with navigation.tabs the sidebar only lists the current
// tab's pages, so a target in another tab has no visible link to click.
const INSTANT_TARGET = {
  path: '/why-pacto/',
  diagrams: [
    ['orders 2.4.0', 'Without Pacto', 'pacto validate', 'Who breaks'],
    ['Interface tools', 'People and agents', 'OCI registry', 'Your platform'],
  ],
};

// Owned by integrations/kubernetes/docs/installation.md and assembled into the site
// by release/scripts/mkdocs_integration_hook.py. It is here because injected
// pages are the ones no other check looks at.
const INTEGRATION = {
  path: '/integrations/kubernetes/installation/',
  diagrams: [['Prerequisites', 'Pick a profile', 'helm install', 'Verify']],
};

type Covered = typeof CORE;

/**
 * A diagram that renders because a CDN answered is a diagram that stops
 * rendering when the CDN does. Every cross-origin request is aborted, so the
 * site has to be self-sufficient, and the recorded attempts make the dependency
 * itself assertable rather than merely absent.
 */
async function serveOnlyFromTheSite(page: Page, origin: string) {
  const offSite: string[] = [];
  await page.route('**/*', route => {
    const url = route.request().url();
    // Parsed origins compared exactly, never a string prefix: `http://127.0.0.1:43220`
    // starts with the text of `http://127.0.0.1:4322`, so a prefix test would let a
    // whole family of foreign origins through the one barrier this suite rests on.
    if (sameOrigin(url, origin)) return route.continue();
    offSite.push(`${route.request().resourceType()} ${url}`);
    return route.abort();
  });
  return offSite;
}

function sameOrigin(url: string, origin: string) {
  try {
    return new URL(url).origin === origin;
  } catch {
    // Unparseable, and opaque schemes parse to the origin "null" — either way it is
    // not the site, so it does not get to load.
    return false;
  }
}

function watchForErrors(page: Page) {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(`pageerror: ${error.message}`));
  page.on('console', message => {
    // Aborting off-site requests logs its own network failures; those are the
    // point of the abort, not a defect. Anything the diagram runtime says is.
    if (message.type() === 'error' && /mermaid/i.test(message.text())) {
      errors.push(`console: ${message.text()}`);
    }
  });
  return errors;
}

/** How many diagrams the built HTML declares, before any script has run. */
async function declaredDiagrams(request: APIRequestContext, path: string) {
  const response = await request.get(path);
  expect(response.ok(), `${path} is served`).toBe(true);
  return (await response.text()).match(/<figure class="pd-card">/g)?.length ?? 0;
}

/** The label text of a rendered diagram, with the injected stylesheet removed. */
async function renderedText(svg: Locator) {
  return svg.evaluate(element => {
    const copy = element.cloneNode(true) as Element;
    copy.querySelectorAll('style').forEach(style => style.remove());
    return (copy.textContent ?? '').replace(/\s+/g, ' ').trim();
  });
}

async function expectEveryDiagramRendered(page: Page, request: APIRequestContext, covered: Covered) {
  expect(
    await declaredDiagrams(request, covered.path),
    `${covered.path} declares exactly the diagrams this gate covers`,
  ).toBe(covered.diagrams.length);

  // Each diagram is drawn at build time; a left-to-right flow carries a second,
  // top-to-bottom drawing for phones, and exactly one of the two shows.
  const svgs = page.locator('.pd-card .pd-canvas svg.pd-svg:visible');
  await expect(svgs).toHaveCount(covered.diagrams.length);

  // No Mermaid source reached the page, and nothing rendered into Mermaid's
  // error placeholder.
  await expect(page.locator('pre.pd-mermaid, code.language-mermaid')).toHaveCount(0);
  await expect(page.locator('.pd-canvas .error-icon')).toHaveCount(0);

  for (const [index, labels] of covered.diagrams.entries()) {
    const svg = svgs.nth(index);
    await expect(svg).toBeVisible();

    const box = await svg.boundingBox();
    expect(box, `diagram ${index} has a layout box`).not.toBeNull();
    expect(box!.width, `diagram ${index} has width`).toBeGreaterThan(0);
    expect(box!.height, `diagram ${index} has height`).toBeGreaterThan(0);

    const text = await renderedText(svg);
    expect(text, `diagram ${index} is not empty`).not.toBe('');
    expect(text, `diagram ${index} parsed`).not.toContain('Syntax error');
    for (const label of labels) {
      expect(text, `diagram ${index} labels`).toContain(label);
    }
  }
}

test('a core page renders its diagrams from the site itself', async ({ page, request, baseURL }) => {
  const errors = watchForErrors(page);
  const offSite = await serveOnlyFromTheSite(page, new URL(baseURL!).origin);

  await page.goto(CORE.path);
  await expectEveryDiagramRendered(page, request, CORE);

  expect(
    offSite.filter(attempt => attempt.startsWith('script')),
    'no script is fetched from a third party',
  ).toEqual([]);
  expect(errors).toEqual([]);
});

test('a look-alike origin is still off-site', async ({ page, baseURL }) => {
  const offSite = await serveOnlyFromTheSite(page, new URL(baseURL!).origin);
  await page.goto(CORE.path);

  // The whole suite rests on one barrier: nothing loads unless the site served it.
  // Port 43220 starts with the text of port 4322, so a prefix comparison would have
  // called this the site and let it through. Drive the real handler and prove it did
  // not, or every other test here can pass on someone else's runtime.
  const lookAlike = new URL(baseURL!);
  lookAlike.port = `${lookAlike.port}0`;
  const probe = `${lookAlike.origin}/probe.js`;
  await page.evaluate(url => fetch(url).catch(() => {}), probe);

  await expect
    .poll(() => offSite.some(attempt => attempt.endsWith(probe)))
    .toBe(true);
});

test('an injected integration page renders its diagram', async ({ page, request, baseURL }) => {
  const errors = watchForErrors(page);
  await serveOnlyFromTheSite(page, new URL(baseURL!).origin);

  await page.goto(INTEGRATION.path);
  await expectEveryDiagramRendered(page, request, INTEGRATION);
  expect(errors).toEqual([]);
});

test('diagrams render after instant navigation, not only after a full load', async ({
  page,
  request,
  baseURL,
}) => {
  const errors = watchForErrors(page);
  await serveOnlyFromTheSite(page, new URL(baseURL!).origin);

  await page.goto(CORE.path);
  await expectEveryDiagramRendered(page, request, CORE);

  // A full page load destroys the window; instant navigation swaps the container
  // and leaves it standing. This witness is what tells the two apart, so the test
  // cannot quietly degrade into a second direct page load.
  await page.evaluate(() => {
    (window as unknown as { __sameDocument?: true }).__sameDocument = true;
  });

  await page.locator(`.md-nav--primary a[href$="${INSTANT_TARGET.path}"]`).first().click();
  await page.waitForURL(`**${INSTANT_TARGET.path}`);

  expect(
    await page.evaluate(() => (window as unknown as { __sameDocument?: true }).__sameDocument),
    'the click was intercepted by instant navigation rather than reloading the document',
  ).toBe(true);

  await expectEveryDiagramRendered(page, request, INSTANT_TARGET);
  expect(errors).toEqual([]);
});

// ---------------------------------------------------------------------------
// Diagrams that fit. Rendering is not reading: a diagram can paint every label
// and still spill them out of their boxes and over each other. Every page of the
// built site that declares a diagram is opened at a desktop and a phone width in
// both colour schemes, and the geometry the reader sees is measured.

/** Pages of the built site that declare at least one diagram, from its own sitemap. */
let diagramPages: Promise<string[]> | undefined;
function pagesWithDiagrams(request: APIRequestContext) {
  diagramPages ??= (async () => {
    const sitemap = await (await request.get('sitemap.xml')).text();
    const paths = [...sitemap.matchAll(/<loc>([^<]+)<\/loc>/g)].map(m => new URL(m[1]).pathname);
    const found: string[] = [];
    for (const path of paths) {
      if ((await declaredDiagrams(request, path)) > 0) found.push(path);
    }
    return found;
  })();
  return diagramPages;
}

/**
 * Runs in the page. Returns one line per defect in every rendered diagram:
 * a node label outside its shape, two labels overlapping, a label clipped by the
 * diagram, text too faint against the fill behind it, a label long enough to take Mermaid's wrapping path (the path that
 * renders differently across browsers, which is how the landing's labels spilled
 * out of their boxes), text scaled below a readable size, a missing caption, a
 * node with no semantic class, or a drawing off the centre of its column.
 */
function diagramDefects([minFontPx, semanticClasses]: [number, string[]]) {
  type Box = { left: number; top: number; right: number; bottom: number; width: number; height: number };
  const slack = 1;
  const defects: string[] = [];
  const inside = (a: Box, b: Box) =>
    a.left >= b.left - slack && a.top >= b.top - slack && a.right <= b.right + slack && a.bottom <= b.bottom + slack;
  const overlap = (a: Box, b: Box) =>
    Math.min(a.right, b.right) - Math.max(a.left, b.left) > slack &&
    Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) > slack;
  // The painted text, not its wrapper: a Range covers exactly the line boxes, so
  // text overflowing a fixed-width label box is measured where it is drawn.
  const textBox = (label: Element): Box => {
    if (label instanceof SVGElement) return label.getBoundingClientRect();
    const range = document.createRange();
    range.selectNodeContents(label);
    return range.getBoundingClientRect();
  };
  const name = (e: Element) => (e.textContent ?? '').replace(/\s+/g, ' ').trim();
  // Colours as the reader sees them: translucent fills composited over what is
  // behind them, then the WCAG contrast ratio of the text against the result.
  type RGBA = [number, number, number, number];
  // Chromium reports a color-mix() result as `color(srgb r g b / a)` in 0..1.
  const parse = (css: string): RGBA => {
    const n = css.match(/[\d.]+/g)?.map(Number);
    if (css.startsWith('color(srgb') && n && n.length >= 3) {
      return [n[0] * 255, n[1] * 255, n[2] * 255, n[3] ?? 1];
    }
    if (!n || n.length < 3 || !css.startsWith('rgb')) return [0, 0, 0, 0];
    return [n[0], n[1], n[2], n[3] ?? 1];
  };
  const over = (top: RGBA, under: RGBA): RGBA => {
    const a = top[3] + under[3] * (1 - top[3]);
    if (a === 0) return [0, 0, 0, 0];
    const mix = (i: number) => (top[i] * top[3] + under[i] * under[3] * (1 - top[3])) / a;
    return [mix(0), mix(1), mix(2), a];
  };
  const luminance = ([r, g, b]: RGBA) => {
    const lin = (c: number) => ((c /= 255) <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
    return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
  };
  const contrast = (a: RGBA, b: RGBA) => {
    const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
    return (hi + 0.05) / (lo + 0.05);
  };
  const fill = (e: Element) => parse(getComputedStyle(e).fill);
  const page = parse(getComputedStyle(document.body).backgroundColor);
  const center = (b: Box) => [(b.left + b.right) / 2, (b.top + b.bottom) / 2];
  const within = ([x, y]: number[], b: Box) => x >= b.left && x <= b.right && y >= b.top && y <= b.bottom;

  document.querySelectorAll('.pd-card').forEach((card, index) => {
    const host = card.querySelector('.pd-canvas');
    const svg = [...(host?.querySelectorAll('svg.pd-svg') ?? [])].find(s => s.getClientRects().length > 0);
    const at = `diagram ${index}`;
    if (!host || !svg) {
      defects.push(`${at}: not rendered`);
      return;
    }
    // One design for every diagram: a caption that says what to notice, one
    // semantic class on every node, and the drawing centred in the column.
    if (!(card.querySelector('figcaption')?.textContent ?? '').trim()) defects.push(`${at}: has no caption`);
    const column = card.closest('.md-content__inner');
    if (column) {
      const c = column.getBoundingClientRect();
      const pad = getComputedStyle(column);
      const mid = (c.left + parseFloat(pad.paddingLeft) + c.right - parseFloat(pad.paddingRight)) / 2;
      const s = svg.getBoundingClientRect();
      const off = (s.left + s.right) / 2 - mid;
      if (Math.abs(off) > 4) defects.push(`${at}: is ${off.toFixed(1)}px off the centre of its column`);
    }
    svg.querySelectorAll('g.node').forEach(node => {
      if (!semanticClasses.some(k => node.classList.contains(k))) {
        defects.push(`${at}: node "${name(node)}" has none of the classes ${semanticClasses.join(', ')}`);
      }
    });
    const frame = svg.getBoundingClientRect();
    const scale = frame.width / (svg.viewBox.baseVal?.width || frame.width);
    const labels: { text: string; box: Box; edge: boolean }[] = [];
    const clusters = [...svg.querySelectorAll('g.cluster:not(.node)')].map(cluster => {
      const rect = cluster.querySelector('rect');
      return rect ? { rect, box: rect.getBoundingClientRect() } : undefined;
    }).filter(c => c !== undefined);
    // What lies behind a point: the page, then every subgraph containing it, outermost first.
    const backdrop = (point: number[]) =>
      clusters
        .filter(c => within(point, c.box))
        .sort((a, b) => b.box.width * b.box.height - a.box.width * a.box.height)
        .reduce((under, c) => over(fill(c.rect), under), page);
    const readable = (label: Element, text: string, behind: RGBA) => {
      const style = getComputedStyle(label);
      const ink = parse(label instanceof SVGElement ? style.fill : style.color);
      const ratio = contrast(over(ink, behind), behind);
      if (ratio < 4.5) defects.push(`${at}: "${text}" has contrast ${ratio.toFixed(1)}:1 against its fill`);
    };

    svg.querySelectorAll('g.node').forEach(node => {
      const label = node.querySelector('foreignObject span, foreignObject div, text');
      const text = name(node);
      if (!label || !text) return;
      const box = textBox(label);
      if (box.width === 0) return;
      // The node's shape is its largest drawn element outside the label.
      let shape: Box | undefined;
      let shapeEl: Element | undefined;
      let area = 0;
      node.querySelectorAll('rect, polygon, path, circle, ellipse').forEach(el => {
        if (el.closest('.label, foreignObject')) return;
        const r = el.getBoundingClientRect();
        if (r.width * r.height > area) {
          area = r.width * r.height;
          shape = r;
          shapeEl = el;
        }
      });
      const behind = backdrop(center(box));
      readable(label, text, shapeEl ? over(fill(shapeEl), behind) : behind);
      if (shape && !inside(box, shape)) defects.push(`${at}: "${text}" spills out of its shape`);
      // More painted lines than the label's own line breaks means Mermaid wrapped it.
      const style = getComputedStyle(label);
      const lineHeight = (parseFloat(style.lineHeight) || 1.5 * parseFloat(style.fontSize)) * scale;
      const lines = Math.round(box.height / lineHeight);
      if (lines > label.querySelectorAll('br').length + 1) {
        defects.push(`${at}: "${text}" wraps; keep node labels to a few words and put the detail in the prose`);
      }
      const size = parseFloat(style.fontSize) * scale;
      if (size < minFontPx) defects.push(`${at}: "${text}" renders at ${size.toFixed(1)}px, below ${minFontPx}px`);
      labels.push({ text, box, edge: false });
    });

    svg.querySelectorAll('g.cluster:not(.node)').forEach(cluster => {
      const label = cluster.querySelector('.cluster-label span, .cluster-label text, foreignObject span, text');
      const text = label ? name(label) : '';
      if (!label || !text) return;
      const box = textBox(label);
      if (box.width === 0) return;
      readable(label, text, backdrop(center(box)));
      labels.push({ text, box, edge: false });
    });

    svg.querySelectorAll('g.edgeLabel').forEach(edge => {
      const text = name(edge);
      const label = edge.querySelector('foreignObject span, foreignObject div, text');
      if (!label || !text) return;
      const box = textBox(label);
      if (box.width === 0) return;
      labels.push({ text, box, edge: true });
    });

    for (const label of labels) {
      if (!inside(label.box, frame) || !inside(label.box, host.getBoundingClientRect())) {
        defects.push(`${at}: "${label.text}" is clipped by the diagram`);
      }
    }
    for (let i = 0; i < labels.length; i++) {
      for (let j = i + 1; j < labels.length; j++) {
        const [a, b] = [labels[i], labels[j]];
        if (overlap(a.box, b.box)) {
          const kind = a.edge !== b.edge ? 'edge label covers node label' : 'labels overlap';
          defects.push(`${at}: ${kind}: "${a.text}" and "${b.text}"`);
        }
      }
    }
  });
  return defects;
}

// Below this a phone reader zooms to read a label; a diagram that only fits by
// shrinking that far needs a top-to-bottom layout or shorter labels.
const MIN_LABEL_PX = 10;

// The diagram design system's node classes (CONTRIBUTING.md, docs/stylesheets/pacto-diagram.css).
const SEMANTIC_CLASSES = ['actor', 'agent', 'core', 'service', 'registry', 'cluster', 'gate', 'stage', 'external', 'bad', 'unknown'];

for (const width of [1440, 390]) {
  for (const colorScheme of ['light', 'dark'] as const) {
    test(`every diagram fits its labels at ${width}px in ${colorScheme} mode`, async ({ page, request }) => {
      test.setTimeout(300_000);
      await page.setViewportSize({ width, height: 900 });
      await page.emulateMedia({ colorScheme });

      const pages = await pagesWithDiagrams(request);
      expect(pages, 'the landing page is among the diagram pages').toContain('/');

      const defects: string[] = [];
      for (const path of pages) {
        await page.goto(path);
        await expect(page.locator('body')).toHaveAttribute(
          'data-md-color-scheme',
          colorScheme === 'dark' ? 'slate' : 'default',
        );
        await expect(page.locator('.pd-card .pd-canvas svg.pd-svg:visible')).toHaveCount(await declaredDiagrams(request, path));
        await page.evaluate(() => document.fonts.ready);
        for (const defect of await page.evaluate(diagramDefects, [MIN_LABEL_PX, SEMANTIC_CLASSES] as [number, string[]])) {
          defects.push(`${path} ${defect}`);
        }
      }
      expect(defects).toEqual([]);
    });
  }
}
