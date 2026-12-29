// Access between services (#452 composable blocks), every fact the server's: who serves a name, the ask's edit and the
// entries a draft's plan adds.
import { it, expect, vi, afterEach } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { api } from '../../../lib/api.ts';
import { forget } from '../core.ts';

const proposed = vi.hoisted(() => ({ calls: [] as unknown[] }));
vi.mock('../../kit/propose.ts', () => ({ propose: vi.fn(async (cs: unknown[]) => { proposed.calls.push(...cs); return ''; }) }));

const { servingServices, askForAccess, accessAsks } = await import('./access.ts');

afterEach(() => { vi.restoreAllMocks(); forget(); proposed.calls = []; });

it('lists the services that serve a name as the server answers it (fleet serves), null when the fleet does not answer', async () => {
  const q = vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ key: 'obs-payments', label: 'obs-payments' }, { key: 'obs-platform', label: 'obs-platform' }] } as never);
  expect(await servingServices('otlp')).toEqual(['obs-payments', 'obs-platform']);
  expect(q).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['service'], serves: 'otlp' }));
  q.mockRejectedValue(new Error('down'));
  expect(await servingServices('ui')).toBeNull();
});

it('asks for access with the edit the refusal serves, and asks nothing for a next step that names none', async () => {
  const edit = { remove_configuration_refs: ['lgtm'], add_configuration_refs: [{ name: 'lgtm', values: { ingest: { allow: ['payments/refunds', 'payments/cart@dev'] } } }] };
  await askForAccess({ service: 'obs-platform', edit: JSON.stringify(edit) });
  expect(proposed.calls).toEqual([{ kind: 'service', name: 'obs-platform', edit }]);
  await expect(askForAccess({ service: 'obs-platform' })).rejects.toThrow(/names no allow entry/);
});

it('finds the asks for access on a service: a pending draft whose plan admits a service that sends here and is not admitted', async () => {
  const sends = [{ service: 'payments/cart', label: 'payments/cart', via: 'observability.backend', admitted: false }, { service: 'payments/refunds', label: 'payments/refunds', via: 'observability.backend', admitted: true }];
  const drafts = [{ id: 'd1', kind: 'service', name: 'obs-platform', notPublishable: 'you planned it yourself' }, { id: 'd2', kind: 'service', name: 'other' }] as never;
  vi.spyOn(api, 'blockDraftPlan').mockResolvedValue({ kind: 'service', name: 'obs-platform', admits: [{ entry: 'payments/cart@dev', admits: 'payments/cart' }, { entry: 'payments/refunds', admits: 'payments/refunds' }] } as never);
  expect(await accessAsks('obs-platform', sends as never, drafts)).toEqual([{ id: 'd1', entry: 'payments/cart@dev', notPublishable: 'you planned it yourself' }]);
  expect(await accessAsks('obs-platform', [], drafts)).toEqual([]);
});

// The class guard (root review 18, items 1, 3 to 6): who serves a name, who an allow entry admits, how a service is
// labelled, how a composed service folds and who owns what a person makes are the server's. No app source groups a
// provision by partOf or sharedBy, parses an allow entry or a service key into a label, asks blockGet who serves a name
// or picks an owner from the person's first team.
it('no app source computes the composed, access or owner facts the server serves', () => {
  const root = join(__dirname, '..', '..', '..');
  const files: string[] = [];
  const walk = (d: string) => { for (const f of readdirSync(d)) { const p = join(d, f); if (statSync(p).isDirectory()) walk(p); else if (/\.(ts|svelte)$/.test(f) && !/\.test\.ts$|testkit/.test(f)) files.push(p); } };
  walk(root);
  const banned: [RegExp, string][] = [
    [/\.(partOf|sharedBy)\b/, 'groups a provision by its changes\' partOf or sharedBy (fleet ServiceParts serves the fold)'],
    [/\[a-z0-9-\]\+\\\/\(\[a-z0-9-\]\+\)/, 'parses an allow entry (the plan serves admits)'],
    [/serves\s*\?\?\s*\[\]\)\.some/, 'asks a block who serves a name (fleet entities serves answers it)'],
    [/Object\.values\([^)]*values[^)]*\)[^\n]*\.has\(/, 'reads a value naming a block as a use on the client (the plan says what uses what: plan.says)'],
    [/text: `Combine \$\{/, 'writes a Review sentence the plan did not say (said: the shared planning state until plan.says answers)'],
    [/export (function|const) combined(Words|Canvas)\b/, 'builds a combined block\'s draft or words on the client (one change, planned by the server)'],
    [/\bself\??\.owner\b/, 'reads a second owner default (/api/me owner, scope.owner, is the one)'],
    [/\b(owner|value)\s*=\s*(untrack\(\(\) => )?scope\.teams\[0\]/, 'starts an owner on the person\'s first team (scope.owner is the one owner default)'],
    [/actor\(\)\.teams\[0\]/, 'picks an owner from the person\'s first team (session self.owner serves it)'],
    [/\.businessDomain\b[\s\S]{0,120}`\$\{\w+\}\/\$\{\w+\}`/, 'builds a <domain>/<name> label (fleet sendsHere label serves it)'],
  ];
  // a flow whose plan says its sentences (ChangeFlow said) writes none of its own beside them
  const said = files.filter((f) => (readFileSync(f, 'utf8').match(/<ChangeFlow\b[^>]*>/g) ?? []).some((tag) => /\bsaid=\{/.test(tag) && !/\bsentences=\{\[\]\}/.test(tag))).map((f) => `${f.slice(root.length + 1)}: writes sentences beside the plan's own (said)`);
  const hits = [...said, ...files.flatMap((f) => { const t = readFileSync(f, 'utf8'); return banned.filter(([re]) => re.test(t)).map(([, why]) => `${f.slice(root.length + 1)}: ${why}`); })];
  expect(hits).toEqual([]);
});
