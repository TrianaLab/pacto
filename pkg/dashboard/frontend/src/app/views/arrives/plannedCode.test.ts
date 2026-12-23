// R4-06 (RC08): one rendering of what a golden-path draft generates. Once planned, Code lists exactly the declarations
// Review shows (ChangeFlow joins every plan's declarations), so the two never show different contracts.
import { describe, it, expect } from 'vitest';
import { plannedCode } from './canvas.ts';

describe('Code and Review show one contract (R4-06)', () => {
  it('Code is the plan, file for file, as Review joins it', () => {
    const decl = 'pactoVersion: "2.6"\nservice:\n  name: refund-api\ninterfaces:\n  - name: api\n    port: 8080\n';
    const ps = [{ c: { kind: 'golden-path', name: 'refund-api', start: { goldenPath: 'oci://x/http-service:1.0.0' } }, plan: { declarations: decl } }, { c: { kind: 'service', name: 'refund-api' }, plan: { declarations: 'service:\n  name: refund-api\n' } }];
    const code = plannedCode('refund-api', ps as never)!;
    const review = ps.map((p) => p.plan.declarations).join('\n---\n');
    expect(code.files.map((f) => f.text).join('\n---\n')).toBe(review);
    expect(code.files[0].kind).toContain('service refund-api');
    expect(code.files.some((f) => /\\u00|\{"/.test(f.text))).toBe(false);
  });
  it('before a plan there is nothing planned to show', () => {
    expect(plannedCode('x', [{ c: { kind: 'service', name: 'x' }, plan: null }] as never)).toBeNull();
  });
});
