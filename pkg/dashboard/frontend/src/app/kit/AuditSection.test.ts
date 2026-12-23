// One Audit log section (frontend-01): the CLI names what it is about, and two sections on one page keep their own heading.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import AuditSection from './AuditSection.svelte';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; });
const page = { events: [], total: 0, registries: [] } as never;
const show = (props: Record<string, unknown>) => { const d = document.createElement('div'); document.body.append(d); apps.push(mount(AuditSection, { target: d, props: props as never })); flushSync(); return d; };

describe('kit AuditSection', () => {
  it('gives the CLI and the agent the object it is about', () => {
    const d = show({ page, objs: ['postgresql'], ref: 'offering/postgresql' });
    const s = d.querySelector('.aud-mini')!;
    expect(s.getAttribute('data-aud-ref')).toBe('offering/postgresql');
    expect(s.getAttribute('data-aud-cmd')).toBe('pacto fleet audit --object offering/postgresql');
    expect(s.textContent).toContain('No event about postgresql in the connected registries yet.');
    expect(d.querySelector('a[href^="#/audit"]')!.getAttribute('href')).toBe('#/audit?obj=postgresql&show=all'); // the object's events whoever's team they are (R6-16)
  });
  it('keeps one heading per section when a page draws two', () => {
    show({ page, objs: ['a'], ref: 'service/a' });
    show({ page: null, objs: ['b'], ref: 'service/b@1.0.0' });
    const ids = [...document.querySelectorAll('.aud-mini h2')].map((h) => h.id);
    expect(new Set(ids).size).toBe(2);
    for (const s of document.querySelectorAll('.aud-mini')) expect(document.getElementById(s.getAttribute('aria-labelledby')!)?.closest('.aud-mini')).toBe(s);
    expect(document.querySelectorAll('.aud-mini')[1].textContent).toContain('events about b are unknown');
  });
});
