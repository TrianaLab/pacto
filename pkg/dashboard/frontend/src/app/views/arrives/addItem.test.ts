// RC70 (audit r6 R6-36) class detector: every kind of the builder's Add list says on itself what a click does, connect or
// start, never a silent place; the duplicate-kind warning names what the service already uses of that kind; and the
// builder's Add list reads every entry's title and kind from this one rule (no second wording in ServiceBuilder).
import { it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { ADD_KINDS, addKindOf, addSays, addHintOf, dupKindWarn, kindWordOf } from './addItem.ts';

it('says, for every Add list kind, that a click connects it (or starts a new service), never that it only places it', () => {
  for (const k of ADD_KINDS) {
    const s = addSays(k, 'payments-webhooks', 'fraud');
    expect(s, k).toMatch(k === 'start' ? /starts a new service/ : /connect|routes/);
    expect(s, k).not.toMatch(/^Placed|Drag .* onto it/);
  }
  expect(addHintOf('payments-webhooks')).toMatch(/connects it: an offering payments-webhooks uses, a service it calls/);
});

it('files each entry under one kind', () => {
  const att = (o?: string) => o === 'certificate';
  expect(addKindOf({ gp: {} }, att)).toBe('start');
  expect(addKindOf({ svc: 'fraud' }, att)).toBe('call');
  expect(addKindOf({ svc: 'edge', gw: true }, att)).toBe('route');
  expect(addKindOf({ offering: 'certificate' }, att)).toBe('attach');
  expect(addKindOf({ offering: 'cache' }, att)).toBe('use');
});

it('warns when the service already uses something of the same kind, and only then', () => {
  const uses = [{ name: 'redis', model: 'offering-cache' }, { name: 'postgresql', model: 'offering-database' }];
  expect(dupKindWarn('payments-worker', 'cache', 'offering-cache', uses)).toBe('payments-worker already uses redis, a cache: add cache only if it needs another one.');
  expect(dupKindWarn('payments-worker', 'sqs', 'offering-queue', uses)).toBe('');
  expect(dupKindWarn('payments-worker', 'certificate', 'certificate', uses), 'no kind a service uses').toBe('');
  expect(kindWordOf('offering-bucket')).toBe('a bucket');
});

it('the builder reads every Add list title and the hint from addItem.ts', () => {
  const src = readFileSync(join(__dirname, 'ServiceBuilder.svelte'), 'utf8');
  expect(src).toContain('addHintOf(scope)');
  expect(src, 'call').toContain('data-cb-adds="call"');
  // R12-07: a shared gateway adds a route only when it is offered; one not offered adds nothing (muted with its reason)
  expect(src, 'route').toContain(`data-cb-adds={x.why ? undefined : 'route'}`);
  expect(src).toContain('data-cb-adds={addKindOf(');
  expect(src, 'no hand-written click wording').not.toMatch(/A click adds to \$\{scope\};|Place \{x\.n\} to call it/);
});

// R7-20 (RC70): one click on an Add list entry has one outcome. Every Add list handler connects through placeService or
// place, which join once; none joins a second time after them (a gateway said "Connected" and "They are connected already"
// for one click), and a route through a gateway lands the focus on the route, with its addresses.
it('every Add list handler connects once, and a route lands on the connection', () => {
  const src = readFileSync(join(__dirname, 'ServiceBuilder.svelte'), 'utf8');
  const body = (fn: string) => { const i = src.indexOf(`function ${fn}(`); return src.slice(i, src.indexOf('\n  }\n', i)); };
  for (const fn of ['routeThrough', 'placeService']) expect(body(fn).match(/\bjoin\(/g)?.length ?? 0, fn).toBeLessThanOrEqual(1);
  // routeThrough draws the route itself (a route is no call), so the placeService it calls must not join as well
  if (/\bjoin\(/.test(body('routeThrough'))) expect(body('routeThrough'), 'routeThrough places without the call').toMatch(/placeService\(g, false\)/);
  expect(body('placeService'), 'placeService joins only when asked to call').toMatch(/if \(call && /);
  expect(body('routeThrough')).toMatch(/selectEdge\(e\.id\)/); // the one way a connection is selected (selectEdge)
});

// R14-33 (RC-minor): every builder sentence that names a kind with an article reads it through the one article rule
import { withArticle } from '../../kit/words.ts';
it('says an http-route, an offering, a cache and a user', () => {
  expect(['http-route', 'offering', 'SQL database', 'cache', 'user', 'eu-prod cluster', 'grpc-route'].map(withArticle)).toEqual(['an http-route', 'an offering', 'an SQL database', 'a cache', 'a user', 'a eu-prod cluster', 'a grpc-route']);
  for (const f of ['ServiceBuilder.svelte', 'canvas.ts', 'addItem.ts']) expect(readFileSync(join(__dirname, f), 'utf8'), f).not.toMatch(/[`'"](?:Add )?a \$\{/);
});
