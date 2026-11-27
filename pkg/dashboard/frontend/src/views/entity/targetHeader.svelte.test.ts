/**
 * The target page header and its body tell one truth (#600 P22, Review Focus 3): the
 * header state is the status strip's worst part, and no second verdict is written.
 */
import { describe, it, expect, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { headerAndBodyAgree } from '../../lib/status.ts';

const { detailFn } = vi.hoisted(() => ({ detailFn: vi.fn() }));
vi.mock('../../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../lib/api.ts')>();
  return { ...actual, api: { fleetEntityDetail: (...a: unknown[]) => detailFn(...a) } };
});

// @ts-expect-error — Svelte component has no declaration file
import FleetEntityView from '../FleetEntityView.svelte';

const KEY = 'c1/payments/Deployment/api';
const part = (name: string, state: string, reason = '') => ({ name, state, reason });
const STATUS = { parts: [part('contract', 'ok'), part('runtime', 'err', 'PORT_NOT_DECLARED on interfaces[0].port'), part('dependencies', 'ok'), part('health', 'ok'), part('readiness', 'unknown')], worst: 1, reason: 'PORT_NOT_DECLARED on interfaces[0].port' };

describe('target page header', () => {
  it('headerAndBodyAgree: the header state is the strip worst part', async () => {
    detailFn.mockResolvedValue({
      meta: { asOf: '2026-11-25T10:00:00Z', completeness: 'complete', sources: [] },
      entity: { kind: 'target', key: KEY, label: 'api', href: `/fleet/targets/${encodeURIComponent(KEY)}` },
      status: 'Compliant', entityStatus: STATUS, actions: [],
      target: { linkState: 'unresolved', identity: {}, findings: { count: 0, total: 0, items: [] } },
    });
    const target = document.body.appendChild(document.createElement('div'));
    const c = mount(FleetEntityView, { target, props: { kind: 'target', entityKey: KEY, refreshTick: 0 } });
    await vi.waitFor(() => expect(target.querySelector('.tgt-entity')).toBeTruthy());
    flushSync();
    const header = target.querySelector('[data-testid="header-state"]') as HTMLElement;
    expect(header.dataset.state).toBe('err');
    expect(headerAndBodyAgree(STATUS as never, header.dataset.state!)).toBe(true);
    expect(target.querySelector('[data-testid="status-strip"] .ss-worst')?.getAttribute('data-part')).toBe('runtime');
    // The compliance word would be a second verdict beside the strip.
    expect(target.querySelector('.page-hd')?.textContent).not.toContain('Compliant');
    unmount(c);
    target.remove();
  });
});
