// R12-07 (RC86), R15-fields: a shared block is offered only when the registry holds it and the server says it fits the
// target (GET /api/fleet/gateway-fit, pkg/prereq SharedFit, whose cases TestSharedFit holds). Whatever the Add list offers
// is held by the registry and was answered '' by the server; an answer still read never reads as fits.
import { describe, it, expect } from 'vitest';
import { sharedOffered } from './catalog.ts';

describe('R12-07: the Add list offers a shared block only from the registry and only when the server says it fits (RC86)', () => {
  const registry = { held: 'oci://reg/held', short: 'oci://reg/short', unread: 'oci://reg/unread' };
  const fits = { held: '', short: 'not offered: its certificate covers only bookings.apps.example.io, not payments-webhooks.test.apps.example.io', gone: '' };
  const all = sharedOffered(['held', 'short', 'unread', 'gone'].map((n) => ({ n })), registry, fits);
  it('offers what the registry holds and the server fits, and says the server\'s reason for the rest', () => {
    expect(all.filter((x) => !x.why).map((x) => x.n)).toEqual(['held']);
    expect(all.find((x) => x.n === 'short')?.why, 'the server\'s words').toBe(fits.short);
    expect(all.find((x) => x.n === 'gone')?.why).toBe('not offered: the registry holds no published revision of it');
  });
  it('unknown never reads as fits: an answer still read is not offered', () => {
    expect(all.find((x) => x.n === 'unread')?.why).toMatch(/^not offered yet/);
  });
});
