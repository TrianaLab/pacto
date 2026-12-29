import { test, expect, type Page } from '@playwright/test';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import * as yaml from 'js-yaml';
import { appReady, settle } from './page';
import { lexiconLint, type PageCopy } from '../src/app/kit/vocab';

// LEXICON LINT (#600 M16 phase 2). Every demo route (route-map.yaml and extra-routes.yaml) renders at 1280x800 and its
// copy goes through lexiconLint (kit/vocab.ts): a banned word, a machine string outside Code or Details, no H1, a first
// line of 15 words or more or an Oxford comma fails it. The frame (sidebar, top bar) is read once, on Home.
// lexicon-known.json is a ratchet: the rules each route still breaks before the zone that owns it is rebuilt. A route
// that breaks a rule its entry lacks fails, and so does an entry for a rule the route no longer breaks (delete it). The
// redesign ends with the ledger empty.
const HERE = path.dirname(fileURLToPath(import.meta.url));
const FN = path.join(HERE, '..', 'e2e-functional');
type Route = { id: string; dashboard: string };
const ROUTES: Route[] = ['route-map.yaml', 'extra-routes.yaml'].flatMap((f) => (yaml.load(fs.readFileSync(path.join(FN, f), 'utf8')) as { routes: Route[] }).routes);
const KNOWN_FILE = path.join(HERE, 'lexicon-known.json');
const KNOWN: Record<string, string[]> = JSON.parse(fs.readFileSync(KNOWN_FILE, 'utf8'));

// the copy a person reads in root (or in the page outside root when frame is set): Code (pre, code, textarea, .codeview)
// is no copy; a Details fold's body holds machine strings, so bare leaves it out
function readCopy(page: Page, frame: boolean): Promise<PageCopy> {
  return page.evaluate((frame) => {
    const main = document.querySelector('main')!;
    // a chart's legend and labels are read too, even inside an SVG hidden from assistive technology (its figure carries
    // the same words as text): the lint once missed a legend that said held
    const vis0 = (e: Element) => e.checkVisibility?.({ visibilityProperty: true }) && !e.closest('[inert], #pacto-signin') && (!e.closest('[aria-hidden=true]') || !!e.closest('svg'));
    // a closed fold's body is copy the reader opens (its summary says what is inside), so it is read too, but a Details or
    // Code fold holds machine strings: the lint once missed a team page's Delivery fold that said held
    const MACHINE = /^(Details|Code|Show the change|Show the declarations|Advanced|Agent\b|Ask an agent\b)/;
    const folded = (e: Element): boolean => { const d = e.closest('details:not([open])'); if (!d || e.closest('summary')) return false; const s = d.querySelector(':scope > summary')?.textContent?.trim() ?? ''; return !MACHINE.test(s) && (vis0(d) || (!!d.parentElement && folded(d.parentElement))); };
    const vis = (e: Element) => vis0(e) || folded(e);
    const text: string[] = [], bare: string[] = [];
    const w = document.createTreeWalker(frame ? document.body : main, NodeFilter.SHOW_TEXT);
    for (let n = w.nextNode(); n; n = w.nextNode()) {
      const e = n.parentElement;
      if (!e || (frame && main.contains(e)) || e.closest('pre, code, textarea, script, style, .codeview, .visually-hidden, .sr-only') || !vis(e)) continue;
      const t = (n.textContent ?? '').replace(/\s+/g, ' ').trim();
      if (!t) continue;
      text.push(t);
      if (!e.closest('details') || e.closest('summary')) bare.push(t);
    }
    const join = (a: string[]) => a.join(' ').replace(/ ([,.;:])/g, '$1');
    // the page keeps its H1 under an open dialog (the drill, the Declare panel make it inert): it still names the page
    const h1 = [...main.querySelectorAll('h1')].filter((h) => h.checkVisibility?.({ visibilityProperty: true })).map((h) => (h as HTMLElement).innerText.trim());
    // the first line is the sentence itself: the links that end it (Home's doors, data-door, and Learn more with its
    // hidden "about ..." words, which innerText keeps because clip still renders them) are links, not part of the sentence
    const p0 = frame ? null : (main.querySelector('h1 ~ p.purpose, .ph + p, h1 ~ p') as HTMLElement | null);
    const p1 = p0?.cloneNode(true) as HTMLElement | undefined;
    p1?.querySelectorAll('a.learn, a[data-door], .visually-hidden, .sr-only').forEach((x) => x.remove());
    const first = (p1?.textContent ?? '').replace(/\s+/g, ' ').trim();
    // a machine string lives in one text node: bare keeps each node on its own line, so an entity named pacto beside
    // its parameters (the starter catalog's Pacto offering) never reads as a CLI line across two nodes
    return { text: join(text), bare: bare.join('\n'), h1: frame ? ['frame'] : h1, first };
  }, frame);
}

const check = (id: string, c: PageCopy) => {
  const hits = lexiconLint(c);
  const got = [...new Set(hits.map((h) => h.rule))].sort();
  const known = [...(KNOWN[id] ?? [])].sort();
  const added = hits.filter((h) => !known.includes(h.rule)).map((h) => `${h.rule}: ${h.sample}`);
  const fixed = known.filter((r) => !got.includes(r));
  expect(added, `${id} breaks the lexicon (kit/vocab.ts)`).toEqual([]);
  expect(fixed, `${id} no longer breaks these: delete them from e2e/lexicon-known.json`).toEqual([]);
};

test.describe('lexicon lint', () => {
  test.use({ viewport: { width: 1280, height: 800 } });
  test('the ledger names only routes the suite renders', () => {
    const ids = new Set(['frame', ...ROUTES.map((r) => r.id)]);
    expect(Object.keys(KNOWN).filter((k) => !ids.has(k))).toEqual([]);
    expect(Object.entries(KNOWN).filter(([, v]) => !v.length).map(([k]) => k), 'an entry with no rule left is deleted').toEqual([]);
    // the redesign ended with the ledger empty (#600 M16 phase 13b-1): a new defect is fixed, never parked here
    expect(Object.keys(KNOWN), 'e2e/lexicon-known.json stays empty').toEqual([]);
  });
  test('the frame', async ({ page }) => {
    await appReady(page, '/index.html?live=0' + '#/');
    await settle(page);
    check('frame', await readCopy(page, true));
  });
  for (const r of ROUTES) {
    test(r.id, async ({ page }) => {
      await appReady(page, '/index.html?live=0' + r.dashboard);
      await settle(page);
      check(r.id, await readCopy(page, false));
    });
  }
});
