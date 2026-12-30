// An Audit log row links its object's page, never the page it is on: there it links the event in the Audit log (D-168).
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import AudRow from './AudRow.svelte';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; location.hash = ''; });
const e = { digest: 'sha256:abc', time: '2026-12-05T10:00:00Z', actor: 'alice', action: 'published', object: 'postgresql', kind: 'application/vnd.pacto.block.offering.v1', registry: 'r', repository: 'offerings/postgresql', tags: ['1.2.0'] } as never;
const row = (ev: never = e) => { const u = document.createElement('ul'); document.body.append(u); apps.push(mount(AudRow, { target: u, props: { e: ev, mini: true } })); flushSync(); return u; };
const href = (ev: never = e) => row(ev).querySelector('.aud-l1 a')!.getAttribute('href');

describe('AudRow', () => {
  it('links the object page from elsewhere and the event on the object page itself', () => {
    location.hash = '#/audit';
    expect(href()).toBe('#/offerings/postgresql');
    location.hash = '#/offerings/postgresql';
    expect(href(), 'the one exact record link (recordHref)').toBe('#/audit?focus=sha256%3Aabc');
  });
  it("opens the object its name names in a per-view log as in the global one (R16-11, RC52)", () => {
    location.hash = '#/teams/data';
    const u = document.createElement('ul'); document.body.append(u); apps.push(mount(AudRow, { target: u, props: { e, mini: true, back: 'data' } })); flushSync();
    expect(u.querySelector('.aud-l1 a')!.getAttribute('href'), "a team's log names postgresql: it opens postgresql, never its record").toBe('#/offerings/postgresql');
  });
  it('opens a proposal on its impact and says in words why a refusal was refused', async () => {
    const p = { ...(e as object), action: 'proposed', object: 'payments-api', kind: 'application/vnd.pacto.bundle.v1+tar', repository: 'acme/payments-api' };
    location.hash = '#/services/payments-api';
    expect(href(p as never)).toBe('#/services/payments-api/changes?proposal=oci%3A%2F%2Fr%2Facme%2Fpayments-api%40sha256%3Aabc');
    const r = row({ ...p, action: 'refused', kind: 'application/vnd.pacto.decision.v1', subject: 'sha256:abc', code: 'DependencyRangeBroken' } as never);
    const c = r.querySelector<HTMLElement>('.aud-code')!;
    expect(c.dataset.code).toBe('DependencyRangeBroken');
    await vi.waitFor(() => expect(c.textContent).not.toBe(''));
    expect(c.textContent).not.toContain('DependencyRangeBroken'); // the refusal in words, never its code (raw-code)
  });
  // W9: an approval row says what its signed record accepted, in the served words (acceptedSaid)
  it('says what an approval accepted', () => {
    const said = 'accepting the unknown of the vulnerability check gate (pacto.vulnerabilities)';
    const r = row({ ...(e as object), action: 'approved', words: 'approved', accepted: ['vuln/pacto.vulnerabilities'], acceptedSaid: said } as never);
    const a = r.querySelector<HTMLElement>('.aud-l1 [data-accepted]')!;
    expect(a.dataset.accepted).toBe('1');
    expect(a.textContent).toBe(`, ${said}`);
    expect(row().querySelector('[data-accepted]'), 'a row that accepted nothing says nothing').toBeNull();
  });
  // an approval row says what its signed record approved past, in the served words (approvedPastSaid)
  it('says what an approval approved past', () => {
    const said = 'approving past the failure of the progressive rollout gate (pacto.errorbudget)';
    const r = row({ ...(e as object), action: 'approved', words: 'approved', approvedPast: ['budget/pacto.errorbudget'], approvedPastSaid: said } as never);
    const a = r.querySelector<HTMLElement>('.aud-l1 [data-approved-past]')!;
    expect(a.dataset.approvedPast).toBe('1');
    expect(a.textContent).toBe(`, ${said}`);
    expect(row().querySelector('[data-approved-past]'), 'a row that approved past nothing says nothing').toBeNull();
  });
});
