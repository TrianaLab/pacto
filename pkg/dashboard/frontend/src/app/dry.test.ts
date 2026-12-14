// The product DRY audit (#600 M15l, services group): one surface per object, one flow per action, every action where people
// look for it. Each guard names its finding (docs: the 2026-12-10 product DRY audit) and fails if the duplicate comes back.
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, existsSync } from 'node:fs';
import { join, relative } from 'node:path';
import { RETIRED } from './kit/words.ts';

const APP = __dirname;
const src = (rel: string) => readFileSync(join(APP, rel), 'utf8');
const walk = (dir: string, ext: RegExp): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name), ext) : ext.test(e.name) && !/\.test\.ts$/.test(e.name) ? [join(dir, e.name)] : []));
const files = walk(APP, /\.(svelte|ts)$/).map((f) => ({ rel: relative(APP, f).split('\\').join('/'), src: readFileSync(f, 'utf8') }));

describe('the owner of a contract (P1, P2, P9, P10, P20)', () => {
  it('has one Change owner dialog, and it publishes through the block flow', () => {
    expect(existsSync(join(APP, 'views/offerings/ContractEdit.svelte')), 'a second owner editor').toBe(false);
    const ed = src('views/entity/OwnerEdit.svelte');
    expect(ed).toMatch(/createBlockFlow\(/);
    // it ends through ChangeFlow, which publishes the plan it reviewed
    expect(ed).toMatch(/<ChangeFlow \{flow\}/);
    expect(src('kit/ChangeFlow.svelte')).toMatch(/flow\.publish\(\)/);
    expect(ed, 'no edit ends at the CLI').not.toMatch(/run pacto publish/);
  });
  it('is reachable from every page that shows an owner: the entity, its contract, its team and a claimed external', () => {
    for (const f of ['views/entity/ViewService.svelte', 'views/entity/ViewContract.svelte', 'views/entity/ViewOwner.svelte', 'views/entity/ViewExternal.svelte', 'views/arrives/BuildOfferPage.svelte', 'views/arrives/BuildGoldenPage.svelte', 'views/arrives/CanonEdit.svelte'])
      expect(src(f), f).toMatch(/<OwnerEdit\b/);
  });
  it("shows a service's contact routes on its page, read only", () => {
    expect(src('views/entity/ViewService.svelte')).toMatch(/<ContactLinks links=\{m\.contacts\.map\(contactLink\)\}/);
  });
});

describe('a held decision (P7)', () => {
  it('opens its decision page from the team page, never the Stage list that ignores it', () => {
    const o = src('views/entity/ViewOwner.svelte');
    expect(o).toMatch(/#\/delivery\/decisions\/\$\{encodeURIComponent\(x\.name\)\}/);
    expect(o).not.toMatch(/#\/delivery\/stages/);
  });
});

describe('one word per concept', () => {
  it('says no word the audit retired on any page', () => {
    const hits = files.filter((f) => f.rel !== 'kit/words.ts').flatMap((f) => RETIRED.filter(([re]) => re.test(f.src)).map(([re, w]) => `${f.rel}: ${re} (say ${w})`));
    expect(hits).toEqual([]);
  });
});

describe('every data-act button works on every page (P6)', () => {
  it('installs each acting handler once, at boot, and no area chunk installs one', () => {
    const main = src('main.ts');
    const installers = files.filter((f) => f.rel.startsWith('data/api/')).flatMap((f) => [...f.src.matchAll(/export function (install\w+)\(/g)].map((m) => m[1])).filter((n) => n !== 'installPalette' && n !== 'installSettingsActs');
    expect(installers).toEqual(expect.arrayContaining(['installAccept', 'installDrafts']));
    for (const n of installers) {
      expect(main, `${n} is installed at boot`).toMatch(new RegExp(`\\b${n}\\(\\);`));
      expect(files.filter((f) => f.rel !== 'main.ts' && new RegExp(`\\b${n}\\(\\);`).test(f.src)).map((f) => f.rel), `${n} is installed outside main.ts`).toEqual([]);
    }
  });
});

describe('declaring what Pacto inferred (P3)', () => {
  it('opens the one Declare dialog from every page that declares an inferred kind', () => {
    for (const f of ['views/arrives/BuildOfferPage.svelte', 'views/entity/ViewExternal.svelte', 'views/entity/ViewInferred.svelte', 'views/arrives/CfView.svelte']) expect(src(f), f).toMatch(/<Declare\b/);
    // nothing else plans a declaration in a view or writes one: no second plan-and-sign beside the dialog (an inferred
    // service's page reads its plan in data/api/entity.ts)
    const strays = files.filter((f) => f.rel !== 'kit/Declare.svelte' && !f.rel.endsWith('.test.ts') && (/api\.fleetDeclareAccept\(/.test(f.src) || (f.rel.endsWith('.svelte') && /api\.fleetDeclare\(/.test(f.src)))).map((f) => f.rel);
    expect(strays).toEqual([]);
    expect(files.some((f) => /data-act="claim:/.test(f.src)), 'a second take-ownership flow').toBe(false);
  });
});

describe('going back and deciding (P4, P5, P17)', () => {
  it('proposes an operation only after the acting kit\'s undo window, and keeps one promote flow', () => {
    const ops = src('views/entity/OpsGroup.svelte');
    expect(ops).toMatch(/windowed\(\(\) => api\.deliveryPropose\(/);
    expect(ops.match(/api\.deliveryPropose\(/g)?.length, 'every proposal goes through the window').toBe(1);
    expect(files.some((f) => /`promote:\$\{/.test(f.src)), 'a second promote flow nobody renders').toBe(false);
  });
  it('withdraws a request through one confirm, with the verb its button says', () => {
    const d = src('views/delivery/DlvDecision.svelte');
    expect(d).not.toMatch(/withdrawDlg/);
    expect(d).toMatch(/data-act=\{D\.withdraw\}>Withdraw request</);
    expect(src('views/arrives/ViewSettings.svelte')).not.toMatch(/withdraw:[^"]*">Revoke</);
  });
});

describe('pending drafts beside their object (P8)', () => {
  it('lists an object\'s drafts on every page a draft row opens', () => {
    for (const f of ['views/entity/ViewService.svelte', 'views/arrives/BuildOfferPage.svelte', 'views/arrives/BuildGoldenPage.svelte', 'views/arrives/CanonEdit.svelte', 'views/arrives/ViewBuild.svelte'])
      expect(src(f), f).toMatch(/<PendingDrafts\b/);
  });
});

// #600 M16 phase 13d, the sweep for concepts drawn more than one way: each has one kit component and its call sites use it
describe('one rendering per concept', () => {
  it('draws a status word only through kit/Sw.svelte', () => {
    const bad = files.filter((f) => f.rel !== 'kit/Sw.svelte' && /class="stw"/.test(f.src)).map((f) => f.rel);
    expect(bad).toEqual([]);
  });
  it('draws a to do list only through kit/TodoRail.svelte, on Home and on every entity page that has one', () => {
    for (const f of ['map/FleetMap.svelte', 'views/entity/ViewService.svelte', 'views/entity/ViewOwner.svelte', 'views/delivery/ViewStage.svelte', 'views/arrives/BuildOfferPage.svelte']) expect(src(f), f).toMatch(/<TodoRail\b/);
    expect(src('views/entity/ViewService.svelte'), 'no local todoRow snippet').not.toMatch(/todoRow/);
  });
  it('draws a calm empty state only through kit/Calm.svelte', () => {
    expect(files.filter((f) => f.rel !== 'kit/Calm.svelte' && /class="calm"><span class="g g-ok"/.test(f.src)).map((f) => f.rel)).toEqual([]);
  });
  it('shortens a digest only through kit.ts short(), one look for every short digest', () => {
    expect(files.filter((f) => /(digest|Digest|record|\.to)\b[^;\n]{0,30}\.slice\((0|7), (12|19)\)|replace\('sha256:', ''\)\.slice/.test(f.src)).map((f) => f.rel)).toEqual([]);
  });
  it('draws Why? only through kit/WhyLink.svelte and a decision\'s buttons only through kit/Acts.svelte', () => {
    expect(files.filter((f) => f.rel !== 'kit/WhyLink.svelte' && /<a [^>]*>Why\?<\/a>/.test(f.src)).map((f) => f.rel)).toEqual([]);
    expect(files.filter((f) => f.rel !== 'kit/Acts.svelte' && /\{#each [^}]*\bacts\b[^}]* as \[a, l\]/.test(f.src)).map((f) => f.rel)).toEqual([]);
  });
  it('asks for a change only through kit/OwnerLine.svelte, which says who reviews it', () => {
    expect(files.filter((f) => f.rel !== 'kit/OwnerLine.svelte' && /api\.blockDraftAsk\(/.test(f.src)).map((f) => f.rel)).toEqual([]);
  });
});
