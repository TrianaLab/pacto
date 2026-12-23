import { describe, it, expect } from 'vitest';
import { yamlLine, parseYaml, YamlError } from './yaml.ts';
import { toYaml } from './data/api/delivery.ts';

describe('yamlLine', () => {
  it('marks a comment line whole', () => expect(yamlLine('  # note')).toEqual([{ t: '  # note', c: 'c' }]));
  it('marks the key, a quoted value and a trailing comment', () =>
    expect(yamlLine('  name: "x" # why')).toEqual([{ t: '  ' }, { t: 'name', c: 'yk' }, { t: ':' }, { t: ' ' }, { t: '"x"', c: 'a' }, { t: ' # why', c: 'c' }]));
  it('keeps markup in a value as text', () => expect(yamlLine('a: <img src=x>').map((s) => s.t).join('')).toBe('a: <img src=x>'));
});

describe('parseYaml', () => {
  const doc = { environments: [{ name: 'test', offerings: ['postgresql', 'redis'] }, { name: 'prod', runsOn: 'region=eu', temp: false, days: 7 }], ladders: [{ name: 'test-prod', path: ['test', 'prod'], gates: { 'test>prod': ['check', 'person'] } }], empty: [], none: {}, odd: ['true', '12', 'a: b', ' x', ''] };
  it('reads back what toYaml writes', () => expect(parseYaml(toYaml(doc))).toEqual(doc));
  it('reads comments, single quotes, flow lists and a list at its key\'s indent', () =>
    expect(parseYaml("# head\nname: 'it''s' # why\npath: [test, prod]\nsteps:\n- a\n- b: 1\n  c: x # c\n")).toEqual({ name: "it's", path: ['test', 'prod'], steps: ['a', { b: 1, c: 'x' }] }));
  it('reads a flow map nested with flow lists, as a golden path writes its values (#452)', () =>
    expect(parseYaml("values: {class: small, version: \"17\", ingest: {route: r, allow: [payments/cart, 'a, b']}, ref: oci://x@sha256:00, none: []}\n")).toEqual({ values: { class: 'small', version: '17', ingest: { route: 'r', allow: ['payments/cart', 'a, b'] }, ref: 'oci://x@sha256:00', none: [] } }));
  it('reads a list of flow maps', () => expect(parseYaml('outputs:\n  - {path: endpoints.otlp, required: true}\n  - [a, b]\n')).toEqual({ outputs: [{ path: 'endpoints.otlp', required: true }, ['a', 'b']] }));
  it('names a flow map it cannot read', () => { expect(() => parseYaml('a: {b: 1')).toThrow(/unterminated map/); expect(() => parseYaml('a: [1] x')).toThrow(/text after the list/); });
  it('keeps a value with a colon and no space as text', () => expect(parseYaml('start:\n  - oci://ghcr.io/a@sha256:00')).toEqual({ start: ['oci://ghcr.io/a@sha256:00'] }));
  it('names the line it cannot read', () => {
    expect(() => parseYaml('a: 1\nb\n')).toThrow(YamlError);
    try { parseYaml('a: 1\n  b: 2\nc: "x'); } catch (e) { expect((e as YamlError).line).toBe(2); }
    try { parseYaml('a: 1\na: 2'); } catch (e) { expect((e as YamlError).message).toBe('line 2: key a appears twice'); }
  });
});
