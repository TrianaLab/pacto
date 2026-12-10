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
  operation: /data-askagain|D\.withdraw/,
  'declaration-draft': /data-draftedit/,
  owner: /data-owedit/,
  'notification-route': /data-owadd|data-owrm/,
  offering: /data-ceedit|data-ceplan/,
  'vulnerability-exception': /data-excedit|data-excwd/,
  'vex-statement': /data-vexedit|data-vexwd/,
  stage: /Lower to \{levelWords/,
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
