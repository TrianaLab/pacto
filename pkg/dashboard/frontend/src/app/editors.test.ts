// One editor per kind (#600 M15i): internal/cli/testdata/model_parity.yaml names, for each kind the dashboard updates, the
// one component that edits it; Build, Delivery and every other page open that component. Each kind's edit controls have a
// signature below, and a component other than the kind's editor (or the create flow its create cell names) that carries
// one fails here: a second editor for the same object cannot come back unnoticed.
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { load } from 'js-yaml';

const APP = __dirname;
type Cell = { dashboard?: { file: string } };
type Row = { editor?: string; create?: Cell; update?: Cell };
const crud = (load(readFileSync(join(APP, '../../../../../internal/cli/testdata/model_parity.yaml'), 'utf8')) as { crud: Record<string, Row> }).crud;

// what only an editor of the kind does: its edit helpers, its raw draft writes and its edit controls
const SIG: Record<string, RegExp> = {
  environment: /\bed(RenameEnv|RunsOn|RetireEnv|DeleteEnv|Limit|MaxLifetime)\(|\.envs(\.push|\.splice)\(|\.envs = \w+\.envs\.filter/,
  // a placement is added and removed only in the environment panel, into the shared draft (#600 M15l)
  placement: /Remove this placement|>Add placement<|\bed(Place|Unplace)\(|kind: 'placement', name: plcName/,
  'environment-offering': /data-led-off=/,
  ladder: /\bed(RenameLadder|LadderPath|LadderRule|RetireLadder|DeleteLadder|TryPath)\(|\.ladders(\.push|\.splice)\(|\.ladders = \w+\.ladders\.filter/,
  // the gates on a step are added and taken off only in the gate panel's step view, into the shared draft (#600 M15l)
  gate: /\bed(AddGate|DropGate)\(|\bgateEdit\(|>Edit gate</,
  'agent-access': /data-agedit|'Revoke agent access'/,
  // R5-04: the settings change publishes through the one Review and publish (ChangeFlow) over a flow of kind settings
  settings: /createBlockFlow\(\(\) => \[\{ kind: 'settings'/,
  adoption: /data-adedit|data-adrelease/,
  source: /data-srcedit/,
  producer: /data-predit|'Delete producer'/,
  'cluster-member': /data-clact=/,
  catalog: /data-catedit/,
  // a break-glass request is a day-2 operation: its one request form is the service's Ops (#600 M15l P1)
  operation: /data-askagain|D\.withdraw|data-bg-req|Request break-glass</,
  'declaration-draft': /data-draftedit/,
  owner: /data-owedit/,
  'notification-route': /data-owadd|data-owrm/,
  offering: /data-owf="summary"/,
  'vulnerability-exception': /data-excedit|data-excwd/,
  'vex-statement': /data-vexedit|data-vexwd/,
  stage: /data-wa=\{t\.stage\}/,
  'saved-view': /data-savedren|data-savedrm/,
};

const svelte = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? svelte(join(dir, e.name)) : e.name.endsWith('.svelte') ? [join(dir, e.name)] : []));
const files = svelte(APP).map((f) => ({ rel: relative(APP, f).split('\\').join('/'), src: readFileSync(f, 'utf8') }));

// the components carrying a kind's signature that are neither its editor nor its create flow
function strays(kind: string, srcs: { rel: string; src: string }[]): string[] {
  const r = crud[kind]; const ok = new Set([r?.editor, r?.create?.dashboard?.file].filter(Boolean));
  return srcs.filter((f) => SIG[kind].test(f.src) && !ok.has(f.rel)).map((f) => f.rel);
}

describe('one editor per kind', () => {
  it('names an editor in the matrix for every kind with a signature, and that editor carries it', () => {
    for (const kind of Object.keys(SIG)) {
      const ed = crud[kind]?.editor;
      expect(ed, `${kind} names no editor in model_parity.yaml`).toBeTruthy();
      expect(SIG[kind].test(files.find((f) => f.rel === ed)?.src ?? ''), `${kind}: its editor ${ed} carries no edit control`).toBe(true);
    }
  });

  it('lets no second component edit a kind another one owns', () => {
    for (const kind of Object.keys(SIG)) expect(strays(kind, files), `${kind} is edited outside ${crud[kind]?.editor}`).toEqual([]);
  });

  it('fails a second component that renders an editor for an owned kind', () => {
    const fake = { rel: 'views/delivery/OtherEnv.svelte', src: '<input onchange={() => edit((x) => edRenameEnv(x, id, v))}>' };
    expect(strays('environment', [...files, fake])).toEqual([fake.rel]);
  });
});

// The catalog's one surface per action (#600 M15l): what the DRY audit found edited, accepted or deleted in two places has
// one component each now, and a second component carrying the same control fails here.
const ONE: [what: string, sig: RegExp, only: string[]][] = [
  ['an adapter binding', /data-bind-ref=/, ['views/arrives/ImplEdit.svelte']],
  ["an offering's availability outside the Build map", /data-avail-on=/, ['views/arrives/AvailEdit.svelte']],
  ['what a golden path bundles', /dependencies\.\$\{/, ['views/arrives/Bundled.svelte']],
  // every Accept links to its one accept path (cfAcceptHref): an offering's Build page, a template's Found pick; both end in Declare
  ['accepting a found offering or template (the one Declare dialog)', /offeringAcceptance|accept: g\.key|pacto-accept-(gp|offering)/, ['kit/Declare.svelte']],
  ["a golden path's lifecycle (its Build page only, never the Create a service wizard)", /gpDel\(/, ['views/arrives/BuildGoldenPage.svelte']],
  // only accepted offerings are made available: a starter is imported through the create flow first (D13)
  ["a starter made available in an environment before it is imported", /role: 'starter catalog'/, []],
  // one Import of each catalog kind: Build > The catalog's Add to the catalog from a reference (D3); every other page links to it
  // W3 P3 (#706 4.2): The catalog's one Add from a reference (AddFromRef) opens each, the reference's kind read
  ['an Import an interface or adapter dialog outside The catalog', /<ImportCanonical\b/, ['views/arrives/AddFromRef.svelte']],
  ['an Import a catalog dialog outside The catalog', /<ImportCatalog\b/, ['views/arrives/AddFromRef.svelte']],
  // unified audit round 1, U42: a found offering (a Crossplane XRD the cluster runs) is accepted on one path, its Build page
  // behind The catalog door, and the producer that defines such kinds is installed from one place, The catalog's row
  ['accepting a found offering anywhere but its Build page', /<Declare\b[^>]*kind="offering"/, ['views/arrives/BuildOfferPage.svelte']],
  ['a producer install link outside The catalog', /src:crossplane&install=1/, ['views/arrives/BuildCatalog.svelte']],
  // a field's value turned to UTC through isoAt-style parsing only: a half-typed date never throws Invalid time value
  ['a field value turned to UTC with no check that it is a date', /new Date\(f\.[a-zA-Z]+\)\.toISOString\(\)/, []],
];
describe('one surface per catalog action', () => {
  it('lets only its one component carry each control', () => {
    for (const [what, sig, only] of ONE) expect(files.filter((f) => sig.test(f.src) && !only.includes(f.rel)).map((f) => f.rel), what).toEqual([]);
  });
  it('fails a second binding editor', () => {
    const fake = { rel: 'views/offerings/ViewSecondBinding.svelte', src: '<input data-bind-ref="prod">' };
    expect([...files, fake].filter((f) => ONE[0][1].test(f.src) && !ONE[0][2].includes(f.rel)).map((f) => f.rel)).toEqual([fake.rel]);
  });
});

// Build builds, Offerings consumes (#600 M16 phase 13b-2): every page the Offerings routes draw (#/offerings*,
// #/golden-paths*) only reads, through every component it imports. Its one flow is Request (or Start from it on a golden
// path); everything that changes an offering, its interface, its adapters or a golden path is reached from Build.
const EDITS: [what: string, sig: RegExp][] = [
  ...Object.entries(SIG).map(([k, re]): [string, RegExp] => [`the ${k} editor`, re]),
  ...ONE.map(([what, re]): [string, RegExp] => [what, re]),
  ['a removal (Retire or Delete)', /\bdels=\{(?!edit)|<DelMenu\b/],
  ['the owner editor', /<OwnerEdit\b/],
  ['the accept dialog', /<Declare\b/],
  ['pending drafts with Review and publish', /<PendingDrafts\b/],
  ['availability', /<AvailEdit\b/],
  ['an interface or adapter action', /<CanonEdit\b/],
  ['what a golden path bundles', /<Bundled\b/],
  ['a change flow', /<ChangeFlow\b|createBlockFlow\(/],
];
const bySrc = new Map(files.map((f) => [f.rel, f.src]));
// a component and every .svelte it imports, by path relative to the app
function closure(rel: string, seen = new Set<string>()): Set<string> {
  if (seen.has(rel) || !bySrc.has(rel)) return seen;
  seen.add(rel);
  const dir = rel.includes('/') ? rel.slice(0, rel.lastIndexOf('/')) : '';
  for (const m of bySrc.get(rel)!.matchAll(/from '(\.{1,2}\/[^']+\.svelte)'/g)) closure(join(dir, m[1]).split('\\').join('/'), seen);
  return seen;
}
// the Offerings area's pages (views/offerings/index.ts) and the one flow each may start
const offeringsPages = [...readFileSync(join(APP, 'views/offerings/index.ts'), 'utf8').matchAll(/import \w+ from '\.\/(\w+\.svelte)'/g)].map((m) => 'views/offerings/' + m[1]);
const FLOW: Record<string, RegExp> = { 'views/offerings/ViewRequest.svelte': /<ChangeFlow\b|createBlockFlow\(/ };
const editorsOn = (page: string) => [...closure(page)].flatMap((rel) => EDITS.filter(([, re]) => re.test(bySrc.get(rel)!) && !(rel === page && FLOW[page]?.source === re.source)).map(([what]) => `${rel}: ${what}`));
describe('Build builds, Offerings consumes', () => {
  it('draws no editor on any Offerings route, only Request and Start from it', () => {
    expect(offeringsPages.length).toBeGreaterThan(4);
    for (const p of offeringsPages) expect(editorsOn(p), p).toEqual([]);
  });
  it('fails an Offerings page that draws an editor', () => {
    bySrc.set('views/offerings/ViewOffering.svelte', bySrc.get('views/offerings/ViewOffering.svelte') + '<OwnerEdit kind="offering" name="x" />');
    try { expect(editorsOn('views/offerings/ViewOffering.svelte')).toContain('views/offerings/ViewOffering.svelte: the owner editor'); }
    finally { bySrc.set('views/offerings/ViewOffering.svelte', files.find((f) => f.rel === 'views/offerings/ViewOffering.svelte')!.src); }
  });
  it('reaches each kind\'s editor from Build: the offering\'s and the golden path\'s Build pages carry them', () => {
    // the offering's Build page and the screens of each level below it (W3 P3: interface, adapter, producer and scope)
    const offer = ['BuildOfferPage', 'LevelInterface', 'LevelAdapter', 'LevelProducer'].flatMap((v) => [...closure(`views/arrives/${v}.svelte`)]), gp = [...closure('views/arrives/BuildGoldenPage.svelte')];
    for (const c of ['views/arrives/ImplEdit.svelte', 'views/arrives/CanonEdit.svelte', 'views/arrives/AvailEdit.svelte', 'views/entity/OwnerEdit.svelte']) expect(offer, c).toContain(c);
    // R17-12 (RC101): a found offering is offered in the offer wizard (the one flow), never a Declare drawer of its own
    expect(offer, 'kit/Declare.svelte').not.toContain('kit/Declare.svelte');
    for (const c of ['views/arrives/Bundled.svelte', 'views/entity/OwnerEdit.svelte']) expect(gp, c).toContain(c);
  });
});
