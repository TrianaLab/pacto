// R4-06 (RC08): one rendering of what a golden-path draft generates. Once planned, Code lists exactly the declarations
// Review shows (ChangeFlow joins every plan's declarations), so the two never show different contracts.
import { describe, it, expect } from 'vitest';
import { plannedCode, objectOf } from './canvas.ts';

describe('Code and Review show one contract (R4-06)', () => {
  it('Code is the plan, file for file, as Review joins it', () => {
    const decl = 'pactoVersion: "2.6"\nservice:\n  name: refund-api\ninterfaces:\n  - name: api\n    port: 8080\n';
    const ps = [{ c: { kind: 'golden-path', name: 'refund-api', start: { golden_path: 'oci://x/http-service:1.0.0' } }, plan: { declarations: decl } }, { c: { kind: 'service', name: 'refund-api' }, plan: { declarations: 'service:\n  name: refund-api\n' } }];
    const code = plannedCode('refund-api', ps as never)!;
    const review = ps.map((p) => p.plan.declarations).join('\n---\n');
    expect(code.files.map((f) => f.text).join('\n---\n')).toBe(review);
    expect(code.files[0].kind).toContain('service refund-api');
    expect(code.files.some((f) => /\\u00|\{"/.test(f.text))).toBe(false);
  });
  // R5-02 (RC08): a golden-path start is named as the service it makes on every Code surface, and Code lists every file
  // the plan generates, the interface document its contract refers to included
  it('names a golden-path start as the service it makes and lists every generated file (R5-02)', () => {
    const decl = 'service:\n  name: payout-notify\ninterfaces:\n  - {name: api, ref: interfaces/api.yaml}\n';
    const c = { kind: 'golden-path', name: 'payout-notify', start: { golden_path: 'oci://reg.io/acme/http-service:1.0.0@sha256:' + 'a'.repeat(64) } };
    const code = plannedCode('payout-notify', [{ c, plan: { declarations: decl, files: { 'pacto.yaml': decl, 'interfaces/api.yaml': 'openapi: "3.0.0"\n' } } }] as never)!;
    expect(code.files.map((f) => f.name)).toEqual(['01-service-payout-notify.yaml', 'payout-notify/interfaces/api.yaml']);
    expect(code.files.every((f) => /service payout-notify from the golden path http-service/.test(f.kind))).toBe(true);
    for (const line of [code.cmd, code.mcp]) expect(line.split('\n')[0]).toBe('# plan 1: kind golden-path creates a new service payout-notify from the golden path http-service, not a golden path');
    expect(objectOf(c)).toMatchObject({ kind: 'service', origin: 'http-service' });
    expect(objectOf({ kind: 'golden-path', name: 'web' }), 'a golden path of its own stays one').toMatchObject({ kind: 'golden-path', origin: '' });
  });
  it('before a plan there is nothing planned to show', () => {
    expect(plannedCode('x', [{ c: { kind: 'service', name: 'x' }, plan: null }] as never)).toBeNull();
  });
});
