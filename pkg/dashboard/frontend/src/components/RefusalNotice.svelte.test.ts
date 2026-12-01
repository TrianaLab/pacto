/**
 * A refusal says what to do next first: the headline, then the Next: command, and
 * path: message, the closest valid value and the MCP tool one click away.
 */
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount } from 'svelte';
// @ts-expect-error — Svelte component has no declaration file
import RefusalNotice from './RefusalNotice.svelte';

let cleanup: (() => void) | null = null;
afterEach(() => { cleanup?.(); cleanup = null; });

function render(props: Record<string, unknown>) {
  const target = document.createElement('div'); document.body.appendChild(target);
  const c = mount(RefusalNotice, { target, props });
  cleanup = () => { unmount(c); target.remove(); };
  return target;
}
const text = (el: Element | null) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();

describe('RefusalNotice', () => {
  it('shows the Next: command under the headline and path: message, closest and MCP under Details', () => {
    const t = render({ error: { code: 'PlanStale', path: 'prod/payments', message: 'the pointer moved', closest: 'sha256:abc',
      cli: 'pacto delivery plan prod/payments', mcp: 'pacto_delivery_operation_plan' } });
    expect(text(t.querySelector('.rn-head'))).toBe('Something changed since the plan. PlanStale');
    // The catalog code sits beside the headline (512-S7).
    expect(text(t.querySelector('[data-testid="refusal-code"]'))).toBe('PlanStale');
    const next = t.querySelector('[data-testid="refusal-next"]');
    expect(text(next)).toContain('Next:');
    expect(next?.querySelector('.copyable')?.getAttribute('title')).toBe('pacto delivery plan prod/payments');
    const details = t.querySelector('details.rn-more') as HTMLDetailsElement;
    expect(details.open).toBe(false);
    expect(text(details.querySelector('[data-testid="refusal-path"]'))).toBe('prod/payments: the pointer moved');
    expect(text(details.querySelector('[data-testid="refusal-closest"]'))).toBe('valid: sha256:abc');
    expect(text(details.querySelector('[data-testid="refusal-mcp"]'))).toBe('Over MCP: pacto_delivery_operation_plan');
    // Next comes before Details.
    expect(next!.compareDocumentPosition(details) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('falls back to the released command and detail keys', () => {
    const t = render({ error: { code: 'OwnerRequired', command: 'pacto block plan service --start workload:cart --owner team-a', detail: 'name the team that owns it' } });
    expect(t.querySelector('[data-testid="refusal-next"] .copyable')?.getAttribute('title')).toBe('pacto block plan service --start workload:cart --owner team-a');
    expect(text(t.querySelector('[data-testid="refusal-path"]'))).toBe('name the team that owns it');
    expect(t.querySelector('[data-testid="refusal-closest"]')).toBeNull();
    expect(t.querySelector('[data-testid="refusal-mcp"]')).toBeNull();
  });

  it('shows the words of a refusal it cannot name, with no Next: line when none is given', () => {
    const t = render({ error: new Error('boom') });
    expect(text(t.querySelector('.rn-head'))).toBe('That did not work.');
    expect(t.querySelector('[data-testid="refusal-next"]')).toBeNull();
    expect(t.querySelector('details')).toBeNull();
    expect(text(t.querySelector('[data-testid="refusal-path"]'))).toBe('boom');
  });

  it('keeps Details for the closest value and MCP of a refusal it cannot name', () => {
    const t = render({ error: { code: 'TierNotTunable', path: 'environments/production.yaml', message: 'postgresql.class is a contract field', closest: 'storageGB, backupRetentionDays', mcp: 'pacto_check' } });
    expect(text(t.querySelector('.rn > [data-testid="refusal-path"]'))).toBe('environments/production.yaml: postgresql.class is a contract field');
    expect(text(t.querySelector('details [data-testid="refusal-closest"]'))).toBe('valid: storageGB, backupRetentionDays');
  });

  it('shows a Next step in words as text, with nothing to copy', () => {
    const t = render({ error: { code: 'PlanStale', message: 'm', cli: 'plan again, review the fresh plan and pass its intent digest' } });
    const next = t.querySelector('[data-testid="refusal-next"]');
    expect(text(next)).toBe('Next: plan again, review the fresh plan and pass its intent digest Agent prompt');
    expect(next?.querySelector('.copyable')).toBeNull();
  });

  it('hides the Next: line when the same command is already on screen', () => {
    const t = render({ error: { code: 'OwnerRequired', cli: 'pacto block plan', message: 'x' }, onScreen: 'pacto block plan' });
    expect(t.querySelector('[data-testid="refusal-next"]')).toBeNull();
  });

  it('wraps a long command and path, each whole in a title', () => {
    const long = 'pacto block plan service --start workload:' + 'a'.repeat(200);
    const path = 'p/'.repeat(100);
    const t = render({ error: { code: 'NotAllowed', cli: long, path, message: 'm' } });
    expect(t.querySelector('[data-testid="refusal-next"] .copyable')?.getAttribute('title')).toBe(long);
    const bdi = t.querySelector('[data-testid="refusal-path"] bdi') as HTMLElement;
    expect(bdi.getAttribute('title')).toBe(path);
    expect(bdi.classList.contains('rn-wrap')).toBe(true);
  });
});
