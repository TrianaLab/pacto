import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, flushSync } from 'svelte';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
// @ts-expect-error js-yaml ships no type declarations
import { load } from 'js-yaml';
import { fullDetailFixture } from '../testkit.svelte.ts';

/**
 * Field homes (pkg/dashboard/field-homes.yaml, #600): every contract field and detail
 * payload attribute has a home page and section. pkg/dashboard/field_homes_test.go
 * keeps the record total; this test keeps the pages honest. Each page in
 * ENFORCED_PAGES is rendered with a fixture that carries every field and must render
 * one element with data-field="<id>" for every home on it: the id is the schema path
 * for a contract field and "<payload>:<path>" for a payload attribute. A page phase
 * adds its page once it renders all its homes; the final gate requires every page.
 *
 * One element may render several fields: data-field holds their ids separated by
 * spaces. A reference rendered as a link (an EntityLink) carries
 * data-field-ref="<payload>:<path>": its attributes are the linked entity's, whose own
 * page renders them, so the link is their home here. A page phase that enforces only
 * some sections of a page lists them; the page's last phase drops the list.
 */

type Home = { today?: string; container?: string; home?: { page: string; section: string } };
const doc = load(readFileSync(join(process.cwd(), '..', 'field-homes.yaml'), 'utf8')) as {
  schema: Record<string, Home>;
  api: Record<string, Record<string, Home>>;
};

/** A page renderer mounts the page into target with full fixtures and resolves once
 *  it has rendered. */
export type PageRenderer = (target: HTMLElement) => Promise<void>;

/** The pages whose homes are enforced, keyed by the page name field-homes.yaml uses. */
export const ENFORCED_PAGES: Record<string, { render: PageRenderer; sections?: string[] }> = {
  // P16 enforces the service page's core; P17 drops the section list.
  service: { render: renderService, sections: ['header', 'status', 'attention', 'focus', 'where-it-runs'] },
};

const { detailFn, attentionFn } = vi.hoisted(() => ({ detailFn: vi.fn(), attentionFn: vi.fn() }));
vi.mock('./api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./api.ts')>();
  const none = () => Promise.reject(new Error('not served in this test'));
  return { ...actual, api: new Proxy({}, { get: (_, k) => (k === 'fleetEntityDetail' ? detailFn : k === 'fleetAttention' ? attentionFn : none) }) };
});

/** renderService mounts the service page over full fixtures; its contribution is left
 *  out, since a contributed service draws its own section (P17). */
async function renderService(target: HTMLElement): Promise<void> {
  const service = await fullDetailFixture('ProductServiceDetail');
  delete service.contribution;
  const entity: Record<string, unknown> = { ...(await fullDetailFixture('ProductRef')), kind: 'service', declaration: 'declared' };
  detailFn.mockResolvedValue({ entity, service, entityStatus: await fullDetailFixture('Fleet.EntityStatus'), meta: await fullDetailFixture('Fleet.ProductMeta'), actions: [] });
  attentionFn.mockResolvedValue({ items: [await fullDetailFixture('ProductAttentionItem')], total: 1, meta: { asOf: '2026-11-25T10:00:00Z', completeness: 'complete' } });
  // @ts-expect-error — Svelte component has no declaration file
  const { default: FleetEntityView } = await import('../views/FleetEntityView.svelte');
  mount(FleetEntityView, { target, props: { kind: 'service', entityKey: String(entity.key), refreshTick: 0 } });
  await vi.waitFor(() => expect(target.querySelector('.svc-entity')).toBeTruthy());
  flushSync();
}

/** rendered says whether the page renders the field id: its own data-field token, or
 *  the reference link of one of its ancestors' paths. */
function rendered(target: HTMLElement, id: string): boolean {
  if (target.querySelector(`[data-field~="${CSS.escape(id)}"]`)) return true;
  return Array.from(target.querySelectorAll('[data-field-ref]')).some((el) => id.startsWith(`${el.getAttribute('data-field-ref')}.`));
}

const homes = [
  ...Object.entries(doc.schema).map(([path, h]) => ({ id: path, h })),
  ...Object.entries(doc.api).flatMap(([payload, entries]) =>
    Object.entries(entries).map(([path, h]) => ({ id: `${payload}:${path}`, h }))),
].filter(({ h }) => h.home);

const pages = new Set(homes.map(({ h }) => h.home!.page));

/** valueAt reads a field-homes path ([] takes the first item, {} the first value). */
function valueAt(root: unknown, path: string): unknown {
  let cur: unknown = root;
  for (const part of path.split('.')) {
    const key = part.replace(/(\[\]|\{\})$/, '');
    cur = (cur as Record<string, unknown> | undefined)?.[key];
    if (part.endsWith('[]')) cur = (cur as unknown[] | undefined)?.[0];
    if (part.endsWith('{}')) cur = Object.values((cur as object | undefined) ?? {})[0];
  }
  return cur;
}

describe('field homes', () => {
  it('enforces only pages field-homes.yaml names', () => {
    for (const page of Object.keys(ENFORCED_PAGES)) expect(pages).toContain(page);
  });

  it.each(Object.keys(doc.api))('fullDetailFixture carries every attribute of %s', async (payload) => {
    const fixture = await fullDetailFixture(payload);
    const missing = Object.entries(doc.api[payload])
      .filter(([path, h]) => h.home && valueAt(fixture, path) === undefined)
      .map(([path]) => path);
    expect(missing).toEqual([]);
  });

  describe.each(Object.entries(ENFORCED_PAGES))('page %s', (page, { render, sections }) => {
    let target: HTMLElement;
    afterEach(() => target?.remove());

    it('renders a data-field element for every home on it', async () => {
      target = document.body.appendChild(document.createElement('div'));
      await render(target);
      const missing = homes
        .filter(({ h }) => h.home!.page === page && (!sections || sections.includes(h.home!.section)))
        .filter(({ id }) => !rendered(target, id))
        .map(({ id }) => id);
      expect(missing).toEqual([]);
    });
  });
});
