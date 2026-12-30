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
  // a team page lists its services without one Change owner per card (flow audit C8): each service's own header has it
  it('is reachable from every page that shows an owner: the entity, its contract and a claimed external', () => {
    expect(src('views/entity/ViewOwner.svelte')).not.toMatch(/<OwnerEdit\b/);
    // R17-12 (RC101): the contract page links to the service page's Change owner, its one home
    expect(src('views/entity/ViewContract.svelte')).toMatch(/data-owner-home/);
    for (const f of ['views/entity/ViewService.svelte', 'views/entity/ViewExternal.svelte', 'views/arrives/BuildOfferPage.svelte', 'views/arrives/BuildGoldenPage.svelte', 'views/arrives/CanonEdit.svelte'])
      expect(src(f), f).toMatch(/<OwnerEdit\b/);
  });
  it("shows a service's contact routes on its page, read only", () => {
    expect(src('views/entity/ViewService.svelte')).toMatch(/<ContactLinks links=\{m\.contacts\.map\(contactLink\)\}/);
  });
});

describe('a held decision (P7)', () => {
  it('opens its decision page from the team page, never the Stage list that ignores it', () => {
    const o = src('views/entity/ViewOwner.svelte');
    expect(o).toMatch(/decisionHref\(d\.ns, d\.name\)/);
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
      // at boot, directly or once its module lands (Home's data layer loads beside the first load: main's homeData)
      expect(main, `${n} is installed at boot`).toMatch(new RegExp(`\\b${n}\\(\\)(;|\\))`));
      expect(files.filter((f) => f.rel !== 'main.ts' && new RegExp(`\\b${n}\\(\\);`).test(f.src)).map((f) => f.rel), `${n} is installed outside main.ts`).toEqual([]);
    }
  });
});

describe('declaring what Pacto inferred (P3)', () => {
  it('opens the one Declare dialog from every page that declares an inferred kind', () => {
    // R5-04 (RC50): the create flow picks a template Pacto found into its own four steps and the one Review and publish
    for (const f of ['views/entity/ViewExternal.svelte', 'views/entity/ViewInferred.svelte']) expect(src(f), f).toMatch(/<Declare\b/);
    // R17-12 (RC101): a found offering is offered through the offer wizard, the one flow: its page links there
    expect(src('views/arrives/BuildOfferPage.svelte')).not.toMatch(/<Declare\b/);
    expect(src('views/arrives/BuildOfferPage.svelte')).toMatch(/data-offer-accept/);
    // nothing else plans a declaration in a view or writes one: no second plan-and-sign beside the dialog (an inferred
    // service's page reads its plan in data/api/entity.ts)
    const strays = files.filter((f) => f.rel !== 'kit/Declare.svelte' && !f.rel.endsWith('.test.ts') && (/api\.fleetDeclareAccept\(/.test(f.src) || (f.rel.endsWith('.svelte') && /api\.fleetDeclare\(/.test(f.src)))).map((f) => f.rel);
    expect(strays).toEqual([]);
    expect(files.some((f) => /data-act="claim:/.test(f.src)), 'a second take-ownership flow').toBe(false);
  });
});

describe('going back and deciding (P4, P5, P17)', () => {
  it('proposes an operation through the acting kit\'s undo window, and keeps one promote flow', () => {
    const ops = src('views/entity/OpsGroup.svelte');
    // every write goes through the one write path (data/write.ts): send('deliveryPropose', ...)
    expect(ops).toMatch(/windowed\(\(\) => send\('deliveryPropose', /);
    expect(ops.match(/send\('deliveryPropose'/g)?.length, 'every proposal goes through the window').toBe(1);
    expect(files.some((f) => /`promote:\$\{/.test(f.src)), 'a second promote flow nobody renders').toBe(false);
  });
  it('withdraws a request through one confirm, with the verb its button says', () => {
    const d = src('views/delivery/DlvDecision.svelte');
    expect(d).not.toMatch(/withdrawDlg/);
    expect(d).toMatch(/<Act action=\{\{ act: D\.withdraw, ref: objRef\('service', D\.svc\), phase: D\.phase, by: D\.by \}\}[^>]*>Withdraw request</);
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
    // #706 4.1: the service page draws no To do card (its one next action is the header's primary, header.arch.test.ts)
    for (const f of ['map/FleetMap.svelte', 'views/entity/ViewOwner.svelte', 'views/delivery/ViewStage.svelte', 'views/arrives/BuildOfferPage.svelte']) expect(src(f), f).toMatch(/<TodoRail\b/);
    expect(src('views/entity/ViewService.svelte'), 'no local todoRow snippet').not.toMatch(/todoRow/);
  });
  it('draws a calm empty state only through kit/Calm.svelte', () => {
    expect(files.filter((f) => f.rel !== 'kit/Calm.svelte' && /class="calm"><span class="g g-ok"/.test(f.src)).map((f) => f.rel)).toEqual([]);
  });
  it('shortens a digest only through kit/Identifier.svelte (its middle, by the layout), never by slicing it as text', () => {
    expect(files.filter((f) => f.rel !== 'kit/Identifier.svelte' && /(digest|Digest|record|\.to|full)\b[^;\n]{0,30}\.slice\((0|7), (12|19)\)|replace\('sha256:', ''\)\.slice/.test(f.src)).map((f) => f.rel)).toEqual([]);
  });
  it('draws Why? only through kit/WhyLink.svelte and a decision\'s buttons only through kit/Acts.svelte', () => {
    expect(files.filter((f) => f.rel !== 'kit/WhyLink.svelte' && /<a [^>]*>Why\?<\/a>/.test(f.src)).map((f) => f.rel)).toEqual([]);
    expect(files.filter((f) => f.rel !== 'kit/Acts.svelte' && /\{#each [^}]*\bacts\b[^}]* as \[a, l\]/.test(f.src)).map((f) => f.rel)).toEqual([]);
  });
  it('asks for a change only through kit/propose.ts, the one Propose this change rule (cold test 11 B5)', () => {
    expect(files.filter((f) => f.rel !== 'kit/propose.ts' && /api\.blockDraftAsk\(/.test(f.src)).map((f) => f.rel)).toEqual([]);
  });
  it('writes a time only on the reader\'s clock (kit.ts localStamp), never a UTC timestamp cut as if local (cold test 12 M4)', () => {
    expect(files.filter((f) => /(At|at|asOf|At\)|\.at)\.slice\((11, 16|0, 16)\)/.test(f.src)).map((f) => f.rel)).toEqual([]);
  });
});

// A page that draws a model (an isometric scene, a focus drawing or the fleet map) keeps its own actions in the rail beside
// the model (kit/ModelRail.svelte, the layout kit/TodoRail.svelte lays its list out in, and its acts), as Home and the
// service page do; an advisory once drew its What to do under the model in a layout of its own. Markup inside the rail, a drawer, a fold, the page header, a disclosure, the figure or a
// snippet is not the page's action row; anything else that is a button or an action group fails.
describe('a page with a model keeps its actions in the rail beside it', () => {
  const MODEL = /<Fig\b[^>]*\biso=|<Focus\b|<FleetMap\b|<IsoStage\b/;
  const ACTION = /<OpsGroup\b|<AgentPrompt\b|<ApAll\b|<Acts\b|class="[^"]*\b(?:btn|actions)\b[^"]*"|data-act=/g;
  // the overlays that are no page: the drill draws its cause with the actions in a card of its own beside the drawing, and
  // Home's last line links to Delivery (Home's own actions sit in the map's rail)
  // the service builder is the edit mode of the service page: its controls are an editor's palette, toolbar and panels,
  // never a page's action row
  const NOT_A_PAGE = new Set(['views/home/DrillCause.svelte', 'views/home/RenderDrill.svelte', 'views/home/ViewHome.svelte', 'views/arrives/ServiceBuilder.svelte']);
  // cut(s, tag): s without each balanced <tag ...>...</tag> block (nested ones included) and each <tag .../>
  const cut = (s: string, tag: string) => {
    let out = '', i = 0; const open = new RegExp(`<${tag}\\b`, 'g');
    for (;;) {
      open.lastIndex = i; const m = open.exec(s); if (!m) return out + s.slice(i);
      out += s.slice(i, m.index); let depth = 0; const re = new RegExp(`<${tag}\\b[^>]*?(/?)>|</${tag}>`, 'g'); re.lastIndex = m.index;
      for (let t; (t = re.exec(s)); ) { if (t[0].startsWith('</')) depth--; else if (!t[1]) depth++; if (!depth) { i = re.lastIndex; break; } }
      if (depth) return out;
    }
  };
  const cutSnippets = (s: string) => {
    let out = '', i = 0;
    for (;;) {
      const a = s.indexOf('{#snippet', i); if (a < 0) return out + s.slice(i);
      out += s.slice(i, a); let d = 0; const re = /\{#snippet\b|\{\/snippet\}/g; re.lastIndex = a;
      for (let t; (t = re.exec(s)); ) { d += t[0] === '{/snippet}' ? -1 : 1; if (!d) { i = re.lastIndex; break; } }
      if (d) return out;
    }
  };
  const loose = (src: string) => {
    // the markup without its comments, cut at each comment's start and resumed after its end (a comment may name a button)
    let s = src.slice(src.lastIndexOf('</script>') + 9).split('<!--').map((p, i) => (i ? p.slice(p.indexOf('-->') + 3) : p)).join('');
    if (!MODEL.test(s)) return [];
    for (const t of ['TodoRail', 'ModelRail', 'Drawer', 'Fold', 'PageHeader', 'details', 'Fig']) s = cut(s, t);
    return [...cutSnippets(s).matchAll(ACTION)].map((m) => m[0]);
  };
  it('renders no action outside the rail on any page that draws a model', () => {
    const bad = files.filter((f) => f.rel.startsWith('views/') && f.rel.endsWith('.svelte') && !NOT_A_PAGE.has(f.rel)).flatMap((f) => loose(f.src).map((a) => `${f.rel}: ${a}`));
    expect(bad).toEqual([]);
  });
  it('catches an action row drawn under the model', () => {
    expect(loose('<script></script><Fig question="q"><Focus {spec} /></Fig><section><h2>What to do</h2><div class="actions"><a class="btn" href="#">Plan</a></div></section>')).toEqual(['class="actions"', 'class="btn"']);
    expect(loose('<script></script><TodoRail>{#snippet acts()}<div class="actions"><a class="btn" href="#">Plan</a></div>{/snippet}{#snippet drawing()}<Fig question="q"><Focus {spec} /></Fig>{/snippet}</TodoRail>')).toEqual([]);
  });
  it('lays the actions out in the rail: the advisory, the Stage, the found-running service and the golden path', () => {
    for (const f of ['views/arrives/ViewVuln.svelte', 'views/delivery/ViewStage.svelte', 'views/entity/ViewInferred.svelte', 'views/offerings/ViewGoldenPath.svelte']) expect(src(f), f).toMatch(/<TodoRail\b[^]*\{#snippet acts\(\)\}|<ModelRail\b[^>]*\bacts=/);
  });
});
