// One editor per kind (#600 M15i): internal/cli/testdata/model_parity.yaml names, for each kind the dashboard updates, the
// one component that edits it; Build, Delivery and every other page open that component. Each kind's edit controls have a
// signature below, and a component other than the kind's editor (or the create flow its create cell names) that carries
// one fails here: a second editor for the same object cannot come back unnoticed.
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
// @ts-expect-error js-yaml ships no type declarations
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
  settings: /api\.blockPublish\(\{ kind: 'settings'/,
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
  ['an adapter binding', /data-bind-ref=/, ['views/offerings/Impl.svelte']],
  ["an offering's availability outside the Build map", /data-avail-on=/, ['views/arrives/AvailEdit.svelte']],
  ['what a golden path bundles', /dependencies\.\$\{/, ['views/offerings/Bundled.svelte']],
  // every Accept links to the create flow's Found pick (cfAcceptHref) or opens the dialog in place; both end in Declare
  ['accepting a found offering or template (the one Declare dialog)', /offeringAcceptance|accept: g\.key|pacto-accept-(gp|offering)/, ['kit/Declare.svelte']],
  ["a golden path's lifecycle (its page only, never the Create a service wizard)", /gpDel\(/, ['views/offerings/ViewGoldenPath.svelte']],
  // only accepted offerings are made available: a starter is imported through the create flow first (D13)
  ["a starter made available in an environment before it is imported", /role: 'starter catalog'/, []],
  // one Import of each catalog kind: Build > Offer something (D3, #600 M16 phase 9); every other page links to it
  ['an Import an interface or adapter dialog outside Offer something', /<ImportCanonical\b/, ['views/arrives/BuildOffer.svelte']],
  ['an Import a catalog dialog outside Offer something', /<ImportCatalog\b/, ['views/arrives/BuildOffer.svelte']],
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
