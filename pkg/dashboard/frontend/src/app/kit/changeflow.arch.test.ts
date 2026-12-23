// P6 (R4-31, RC50): every publish, accept, declare and ask a view starts opens ChangeFlow, whose review and done state
// are projected from the planned change. A file that publishes (write or send of a publish, accept, declare or ask
// operation, or a block flow) renders <ChangeFlow>, or is a data-layer mechanism, or is named below as a view still to
// move (round 5 work: each entry is an open R4-31 instance, so the list only shrinks and a new publish path fails here).
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((n) => { const p = join(d, n); return statSync(p).isDirectory() ? files(p) : /\.(ts|svelte)$/.test(n) && !/\.test\.ts$/.test(n) ? [p] : []; });
const PUBLISHES = /(write|send)\('(blockPublish|blockPublishSet|blockDraftPublish|blockDraftAsk|fleetDeclareAccept|fleetAcceptExecute|fleetCreateServiceAccept)'|createBlockFlow\(/;
// the mechanisms themselves: the one write path, the flow, the ordered publish, the proposal and the action registry's plans
const MECHANISM = ['kit/propose.ts', 'data/blockSet.ts', 'data/blockFlow.svelte.ts', 'data/api/drafts.ts', 'data/api/arrives.ts', 'data/api/home.ts'];
// views that still publish through a flow of their own (open R4-31 instances): move each onto ChangeFlow and drop it here
const TO_MOVE = ['kit/Declare.svelte', 'kit/DelMenu.svelte', 'views/arrives/ImportCanonical.svelte', 'views/arrives/CfView.svelte', 'views/arrives/ImplEdit.svelte', 'views/arrives/BuildAdvanced.svelte', 'views/arrives/ViewSettings.svelte', 'views/arrives/Bundled.svelte', 'views/arrives/CfOther.svelte', 'views/ops/ViewConnect.svelte', 'views/ops/Producers.svelte'];

describe('P6: every publish opens ChangeFlow (RC50)', () => {
  const hits = files(APP).filter((f) => PUBLISHES.test(readFileSync(f, 'utf8'))).map((f) => relative(APP, f));
  it('no publishing view outside ChangeFlow but the ones named to move', () => {
    const bad = hits.filter((r) => !MECHANISM.includes(r) && !TO_MOVE.includes(r) && !readFileSync(join(APP, r), 'utf8').includes('<ChangeFlow'));
    expect(bad, 'render the publish through kit/ChangeFlow.svelte').toEqual([]);
  });
  it('the list of views to move only names views that still need it', () => {
    expect(TO_MOVE.filter((r) => !hits.includes(r) || readFileSync(join(APP, r), 'utf8').includes('<ChangeFlow'))).toEqual([]);
  });
});
