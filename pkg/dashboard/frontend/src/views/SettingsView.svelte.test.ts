/**
 * The Settings page (511-S9): a form drawn from the settings kind's input schema,
 * a plan before any publish, a confirm step, the sensitive-person tier and the
 * GitOps-owned release that gets code and no apply button.
 */
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
// @ts-expect-error — Svelte component has no declaration file
import SettingsView from './SettingsView.svelte';
import { sensitiveKeysFromSchema, fieldsOf, mergeEdits, changes, needsPerson } from '../lib/settings.ts';

const blockGet = vi.fn();
const blockList = vi.fn();
const blockPlan = vi.fn();
const blockPublish = vi.fn();
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { ...actual.api, blockGet: (...a: unknown[]) => blockGet(...a), blockList: (...a: unknown[]) => blockList(...a),
    blockPlan: (...a: unknown[]) => blockPlan(...a), blockPublish: (...a: unknown[]) => blockPublish(...a) } };
});

const schema = {
  type: 'object', additionalProperties: false, properties: {
    replicaCount: { type: 'integer', minimum: 1, default: 1, description: 'How many operator pods run' },
    logLevel: { type: 'string', enum: ['info', 'debug'], default: 'info' },
    delivery: { type: 'object', 'x-pacto-tier': 'sensitive-person', description: 'Who approves', properties: {
      approvers: { type: 'array', items: { type: 'string' } }, enabled: { type: 'boolean', default: false } } },
    dashboard: { type: 'object', properties: { auth: { type: 'object', properties: { mode: { type: 'string', 'x-pacto-tier': 'sensitive-person' } } }, extra: { type: 'object' } } },
    profile: { type: 'string', enum: ['observe', 'govern', 'platform'], default: 'govern' },
    environments: { type: 'object', properties: { ladder: { type: 'array', readOnly: true, items: { type: 'string' }, default: ['dev', 'prod'] } } },
  },
};
const REF = 'oci://reg.io/acme/pacto-settings:settings-3@sha256:abc';

let cleanup: (() => void) | null = null;
afterEach(() => { cleanup?.(); cleanup = null; vi.resetAllMocks(); });

const settle = async () => { for (let i = 0; i < 6; i++) { await tick(); await Promise.resolve(); } flushSync(); };
async function render(props: Record<string, unknown>) {
  blockGet.mockResolvedValue({ kind: 'settings', name: 'settings', ref: 'settings', inputSchema: schema });
  blockList.mockResolvedValue({ blocks: [{ kind: 'settings', name: 'pacto-settings', ref: REF, values: { replicaCount: 2 } }], hidden: 0, pinned: false });
  const target = document.createElement('div'); document.body.appendChild(target);
  const c = mount(SettingsView as never, { target, props });
  cleanup = () => { unmount(c); target.remove(); };
  await settle();
  return target;
}
const by = (t: HTMLElement, id: string) => t.querySelector(`[data-testid="${id}"]`) as HTMLElement;
function edit(t: HTMLElement, key: string, value: string | boolean) {
  const g = [...t.querySelectorAll('[data-testid="settings-group"]')] as HTMLDetailsElement[];
  for (const d of g) { d.open = true; d.dispatchEvent(new Event('toggle')); }
  flushSync();
  const el = t.querySelector(`#set-${key.replace(/\W+/g, '-')}`) as HTMLInputElement;
  if (el.getAttribute('role') === 'combobox') { // an enum is the themed Listbox: open it and pick the option
    el.click(); flushSync();
    (el.closest('[data-listbox]')!.querySelector(`[role="option"][data-value="${value}"]`) as HTMLElement).click(); flushSync();
    return;
  }
  if (typeof value === 'boolean') el.checked = value; else el.value = value;
  el.dispatchEvent(new Event('change', { bubbles: true }));
  flushSync();
}

describe('settings words', () => {
  it('sensitiveKeysFromSchema reads every sensitive-person node, as the server does', () => {
    expect(sensitiveKeysFromSchema(schema)).toEqual(['dashboard.auth.mode', 'delivery']);
    expect(needsPerson(['delivery'], 'delivery.approvers')).toBe(true);
    expect(needsPerson(['dashboard.auth.mode'], 'dashboard.auth')).toBe(true);
    expect(needsPerson(['delivery'], 'logLevel')).toBe(false);
  });
  it('draws a field per leaf from the schema alone, top-level leaves under General', () => {
    const g = fieldsOf(schema);
    expect(g.map((x) => x.title)).toEqual(['General', 'delivery', 'dashboard', 'environments']);
    expect(g[0].fields.map((f) => [f.key, f.control])).toEqual([['replicaCount', 'number'], ['logLevel', 'enum'], ['profile', 'enum']]);
    expect(g[1].fields.map((f) => [f.key, f.control, f.sensitive])).toEqual([['delivery.approvers', 'list', true], ['delivery.enabled', 'bool', true]]);
    expect(g[2].fields.find((f) => f.key === 'dashboard.extra')?.control).toBe('code');
  });
  it('publishes the declared values with the edits set over them', () => {
    expect(mergeEdits({ replicaCount: 2, delivery: { enabled: true } }, { 'delivery.approvers': ['alice'] })).toEqual({ replicaCount: 2, delivery: { enabled: true, approvers: ['alice'] } });
    expect(changes({ replicaCount: 2 }, fieldsOf(schema).flatMap((g) => g.fields), { replicaCount: 2, logLevel: 'debug' })).toEqual([['logLevel', 'info', 'debug']]);
  });
  it('holds no hand-written key list: the real settings schema draws every key', () => {
    const real = JSON.parse(readFileSync(resolve(process.cwd(), '../../block/schema/settings.schema.json'), 'utf8'));
    const keys = fieldsOf(real).flatMap((g) => g.fields.map((f) => f.key));
    expect(keys.length).toBeGreaterThan(300);
    expect(sensitiveKeysFromSchema(real).length).toBeGreaterThan(5);
  });
});

describe('SettingsView', () => {
  it('reads the declared version and plans before it applies, then confirms and publishes', async () => {
    const t = await render({ capabilities: { settingsWrite: true } });
    expect(by(t, 'settings-version').textContent).toContain('settings-3');
    expect(by(t, 'settings-readonly')).toBeNull();
    edit(t, 'logLevel', 'debug');
    expect(by(t, 'settings-pending').textContent).toContain('logLevel: info → debug');
    blockPlan.mockResolvedValue({ kind: 'settings', declarations: 'logLevel: debug\nreplicaCount: 2\n', changed: ['logLevel'], intentDigest: 'sha256:i' });
    by(t, 'settings-preview').click();
    await settle();
    expect(blockPlan).toHaveBeenCalledWith({ kind: 'settings', values: { replicaCount: 2, logLevel: 'debug' } });
    expect(by(t, 'settings-declarations').textContent).toContain('logLevel: debug');
    expect(by(t, 'settings-confirm')).toBeNull();
    by(t, 'settings-apply').click(); flushSync();
    expect(by(t, 'settings-confirm').textContent).toContain('cannot undo');
    blockPublish.mockResolvedValue({ ref: 'oci://reg.io/acme/pacto-settings:settings-4', draft: false });
    by(t, 'settings-confirm-publish').click();
    await settle();
    expect(blockPublish).toHaveBeenCalledWith({ kind: 'settings', values: { replicaCount: 2, logLevel: 'debug' }, intentDigest: 'sha256:i' });
    expect(by(t, 'settings-published').textContent).toContain('Published and signed');
  });

  it('gitopsOwnedShowsCode: a release Argo CD applies gets its code open and no apply button', async () => {
    const t = await render({ capabilities: { settingsWrite: true } });
    edit(t, 'replicaCount', '3');
    blockPlan.mockResolvedValue({ kind: 'settings', declarations: 'ownedBy: Argo CD Application argocd/pacto\nargocd:\n  spec: {}\n', changed: ['replicaCount'],
      ownedBy: 'Argo CD Application argocd/pacto', intentDigest: 'sha256:g' });
    by(t, 'settings-preview').click();
    await settle();
    expect(by(t, 'settings-gitops').textContent).toContain('Argo CD Application argocd/pacto applies');
    expect((by(t, 'settings-code') as HTMLDetailsElement).open).toBe(true);
    expect(by(t, 'settings-declarations').textContent).toContain('argocd:');
    expect(by(t, 'settings-apply')).toBeNull();
  });

  it('a change of profile says what the next level adds before anything is applied', async () => {
    const t = await render({ capabilities: { settingsWrite: true } });
    edit(t, 'profile', 'platform');
    blockPlan.mockResolvedValue({ kind: 'settings', declarations: 'profile: platform\n', changed: ['profile'], intentDigest: 'sha256:l',
      level: { from: 'govern', to: 'platform', adds: ['platform: applies and provisions (RBAC: the delivery ClusterRoles)'] } });
    by(t, 'settings-preview').click();
    await settle();
    expect(by(t, 'settings-level').textContent).toContain('moves from govern to platform');
    expect(by(t, 'settings-level').textContent).toContain('Adds platform: applies and provisions');
  });

  it('a readOnly key another document holds is shown, never edited', async () => {
    const t = await render({ capabilities: { settingsWrite: true } });
    edit(t, 'replicaCount', '2');
    const ro = by(t, 'settings-readonly-field');
    expect(ro.textContent).toContain('dev');
    expect(ro.tagName).toBe('OUTPUT');
    expect(fieldsOf(schema).flatMap((g) => g.fields).find((f) => f.key === 'environments.ladder')?.readOnly).toBe(true);
  });

  it('a sensitive key needs a second person: the page prepares the decision and publishes nothing', async () => {
    const t = await render({ capabilities: { settingsWrite: true } });
    edit(t, 'delivery.enabled', true);
    expect(by(t, 'settings-pending').textContent).toContain('needs a second person');
    blockPlan.mockResolvedValue({ kind: 'settings', declarations: 'delivery:\n  enabled: true\n', changed: ['delivery.enabled'], personKeys: ['delivery.enabled'],
      needsPerson: ['SettingNeedsPerson'], intentDigest: 'sha256:p' });
    by(t, 'settings-preview').click();
    await settle();
    expect(by(t, 'settings-needs-person').textContent).toContain('delivery.enabled needs a second person');
    expect(by(t, 'settings-needs-person').textContent).toContain('pacto block publish settings');
    expect(by(t, 'settings-apply')).toBeNull();
  });

  it('is read-only without the right to write settings here', async () => {
    const t = await render({ capabilities: { settingsWrite: false } });
    expect(by(t, 'settings-readonly').textContent).toContain('pacto block plan settings');
    const g = t.querySelector('[data-testid="settings-group"]') as HTMLDetailsElement;
    g.open = true; g.dispatchEvent(new Event('toggle')); flushSync();
    expect((t.querySelector('#set-logLevel') as HTMLSelectElement).disabled).toBe(true);
    expect((t.querySelector('#set-replicaCount') as HTMLInputElement).readOnly).toBe(true);
  });

  it('a search opens the groups that match and counts them', async () => {
    const t = await render({ capabilities: {}, q: 'approv' });
    expect(t.querySelectorAll('[data-testid="settings-row"]')).toHaveLength(1);
    expect(t.querySelector('#sv-count')?.textContent).toBe('1 setting match');
  });
});
