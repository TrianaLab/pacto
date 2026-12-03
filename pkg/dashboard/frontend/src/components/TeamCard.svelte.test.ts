/**
 * The Team card (#600 Decision 13, P23): fixed member rows from real sources only, real
 * contact links, the source of each member in one word, and long names that wrap.
 */
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
// @ts-expect-error — Svelte component has no declaration file
import TeamCard from './TeamCard.svelte';

const meta = { asOf: '2026-11-25T10:00:00Z', completeness: 'complete' };
const member = (identity: string, extra: Record<string, unknown> = {}) => ({
  identity, role: 'member', provenance: 'declared', sources: ['contract-contact'], asOf: '2026-11-25T09:00:00Z', ...extra,
});
const team = (over: Record<string, unknown> = {}) => ({
  meta, owner: { kind: 'owner', key: 'team:payments', label: 'payments' }, members: [], contacts: [], approvals: [], pending: [],
  hidden: { services: 0, members: 0 }, relations: { callers: [], callees: [], offerings: [] }, ...over,
});

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });
const render = (t: Record<string, unknown>) => {
  app = mount(TeamCard, { target: document.body, props: { team: t } });
  flushSync();
  return document.body;
};
const text = (el: Element | null) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();

describe('TeamCard', () => {
  it('shows one row for an owner only a DRI names, and invents no contact or chip', () => {
    const el = render(team({ members: [member('carol', { role: 'dri', sources: ['contract-dri'] })] }));
    const rows = el.querySelectorAll('[data-testid="team-member"]');
    expect(rows).toHaveLength(1);
    expect(text(rows[0].querySelector('[data-testid="team-role"]'))).toBe('DRI');
    expect(rows[0].querySelector('a.tc-name')?.getAttribute('href')).toBe('#/fleet/people/carol');
    // No email, no subject: no copy control and no mail link.
    expect(rows[0].querySelector('.copyable, .tc-mail')).toBeNull();
    expect(text(el.querySelector('[data-testid="team-from"]'))).toContain('Membership from the contracts');
    expect(el.querySelector('[data-testid="team-contacts"]')).toBeNull();
    expect(text(el)).toContain('No contract of this team declares a contact.');
    expect(text(el)).toContain('No owner-policy rule names this team.');
  });

  it('draws six fixed rows, a 40-character name whole, provenance words and real links only', () => {
    const long = 'alexandra.konstantinopoulou-platform.eng';
    expect(long).toHaveLength(40);
    const el = render(team({
      members: [
        member('carol', { role: 'dri', sources: ['contract-dri'] }),
        member('bob@x.io', { email: 'bob@x.io' }),
        member('ivy@x.io', { email: 'ivy@x.io', sources: ['owner-policy'], subject: 'ivy@x.io', issuer: 'https://login.acme.dev' }),
        member('frank', { provenance: 'observed', sources: ['record'] }),
        member(long),
        member('gina', { sources: ['contract-contact', 'record'] }),
      ],
      contacts: [{ type: 'email', value: 'payments@x.io', purpose: 'ownership' }, { type: 'chat', value: '#payments' }, { type: 'web', value: 'https://wiki/payments' }],
      approvals: ['Signers from https://idp whose subject matches ^ivy@x\\.io$ count as members of payments, who may set the owner of its services'],
    }));
    const rows = [...el.querySelectorAll('[data-testid="team-member"]')];
    expect(rows).toHaveLength(6);
    expect(rows.map((r) => text(r.querySelector('[data-testid="team-provenance"]')))).toEqual(['contract', 'contract', 'owner policy', 'record', 'contract', 'contract']);
    expect(text(rows[3].querySelector('[data-testid="team-role"]'))).toBe('member (from a record)');
    expect(rows[3].getAttribute('data-provenance')).toBe('observed');
    expect(text(rows[4].querySelector('.tc-name'))).toBe(long);
    expect(rows[1].querySelector('.tc-mail')?.getAttribute('href')).toBe('mailto:bob@x.io');
    expect(text(rows[2])).toContain('oidc ivy@x.io @ login.acme.dev');
    const links = [...el.querySelectorAll('[data-testid="team-contacts"] a')].map((a) => a.getAttribute('href'));
    expect(links).toEqual(['mailto:payments@x.io', 'https://wiki/payments']);
    // The chat channel is no link: it is copyable text.
    expect(text(el.querySelector('[data-testid="team-contacts"]'))).toContain('#payments');
    expect(text(el.querySelector('[data-testid="team-approvals"]'))).toContain('count as members of payments');
  });

  it('pages the members past twelve as cards', () => {
    const el = render(team({ members: Array.from({ length: 15 }, (_, i) => member(`person-${String(i).padStart(2, '0')}`)) }));
    expect(el.querySelectorAll('[data-testid="team-member"]')).toHaveLength(12);
    expect(el.querySelectorAll('[data-testid="team-more"] li')).toHaveLength(3);
  });

  it('says who may approve is unknown when the owner policy could not be read', () => {
    const el = render(team({ meta: { ...meta, limitations: [{ code: 'OWNER_POLICY_UNREAD', message: 'x' }] } }));
    expect(text(el)).toContain('who may approve for this team is unknown');
  });
});
