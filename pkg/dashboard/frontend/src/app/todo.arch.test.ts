// #706 C8 and 4.1: To decide is one list, Home's. No view but Home's map draws it (kit/TodoRail), no page passes it a slice
// of its own (the old of= mode), nothing reads the retired todo.review, and Delivery draws no list of decisions: it links to
// Home with no number. B8: every deliver step of a service no Stage delivers yet is the one DeliverFirst control: it plans the
// CLI's own request (deliverRequest over POST /api/delivery/plan) and proposes that request with the plan's intent digest
// through data/write.ts (send('deliveryPropose')), never a second write path.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = __dirname;
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.(svelte|ts)$/.test(f) && !/\.test\.ts$|typetest/.test(f) ? [p] : []; });
const FILES = walk(APP).map((p) => [relative(APP, p), readFileSync(p, 'utf8').replace(/<!--[\s\S]*?-->/g, '')] as const);
const src = (f: string) => FILES.find(([p]) => p === f)![1];

describe('To decide is Home\'s one list (#706 C8)', () => {
  it('only Home\'s map draws the rail', () => {
    // one file draws it, and that file is the fleet map beside it (the 2D canvas the rail lights)
    const drawers = FILES.filter(([, s]) => /<TodoRail\b/.test(s));
    expect(drawers.length).toBe(1);
    expect(drawers[0][1]).toMatch(/<canvas id="cv"/);
  });
  it('no page passes the rail a slice of its own', () => {
    expect(FILES.filter(([, s]) => /<TodoRail\b[^>]*\bof=/.test(s)).map(([p]) => p)).toEqual([]);
    expect(src('kit/TodoRail.svelte')).not.toMatch(/\bof\?:|\bdecide\?:/);
  });
  it('nothing reads the retired todo.review, todo.own.review or todo.own.fix', () => {
    expect(FILES.filter(([, s]) => /['"]todo\.(review|own\.review|own\.fix)['"]/.test(s)).map(([p]) => p)).toEqual([]);
  });
  it('the rail lists no Fix and no Review lane', () => {
    expect(src('kit/TodoRail.svelte')).not.toMatch(/id="mq-(fix|review)"|todo\.fix|M\.fix|\.review\b/);
  });
});

describe('Delivery links to To decide (#706 4.1)', () => {
  const dlv = () => src('views/delivery/DlvNow.svelte');
  it('draws no rail of decisions', () => {
    expect(dlv()).not.toMatch(/<TodoRail\b|class="mq\b|class="mq /);
  });
  it('reads no To decide fact: its held chips are the fleet\'s decisions.waiting', () => {
    expect(dlv()).not.toMatch(/fact\('todo\./);
  });
  it('links to Home once, with no number', () => {
    const links = [...dlv().matchAll(/<a href="#\/"[^>]*>([^<]*)<\/a>/g)];
    expect(links.length).toBe(1);
    expect(links[0][1]).not.toMatch(/\d/);
  });
});

describe('one deliver step (#706 B8)', () => {
  it('every deliver control is planned with the CLI\'s own request, in the task registry\'s words', () => {
    // a control that delivers a service no Stage delivers yet plans through deliverRequest and words its command from the task
    const controls = FILES.filter(([, s]) => /data-deliver=/.test(s));
    expect(controls.length).toBeGreaterThan(0);
    for (const [p, s] of controls) {
      expect(s, p).toMatch(/readOnce\('deliveryPlan', deliverRequest\(/);
      // proposed through the one Undo-windowed propose (data/delivery deliverFirst), never a send of its own
      expect(s, p).toMatch(/deliverFirst\(\{ \.\.\.deliverRequest\([^)]*\), intentDigest: plan\.intentDigest \}/);
      expect(s, p).toMatch(/import \{[^}]*\bdeliverFirst\b[^}]*\} from '\.\.\/\.\.\/data\/delivery\.ts'/);
      expect(s, p).not.toMatch(/\bfetch\(|api\.deliveryPropose/);
      expect(s, p).toMatch(/DELIVER_TASK = \(TASKS/);
    }
    // no view builds a member request (service and environment, no Stage) inline
    expect(FILES.filter(([, s]) => /'delivery(Plan|Propose)'[^)]*\bservice:[^)]*\benvironment:/.test(s)).map(([p]) => p)).toEqual([]);
  });
  it('Delivery and the service page use it for a service no Stage delivers yet', () => {
    expect(src('views/delivery/DlvNow.svelte')).toMatch(/k="services\.undelivered"[\s\S]*<DeliverFirst\b/);
    expect(src('views/entity/ViewService.svelte')).toMatch(/'services\.undelivered'[\s\S]*<DeliverFirst\b[^>]*\bprimary\b/);
  });
});
