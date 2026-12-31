import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { installHooks } from './hooks.ts';

// Every global installHooks writes is one the detector suite calls (vqa-routes.mjs OVERLAYS or a job's evaluate).
describe('suite hooks', () => {
  it('writes only globals the suite calls', () => {
    const before = new Set(Object.keys(window));
    installHooks();
    const added = Object.keys(window).filter((k) => !before.has(k));
    const suite = ['vqa-routes.mjs', 'vqa.mjs', 'no-remount-on-live-tick.mjs', 'dialog-keys.mjs', 'bench.mjs', 'dlv-ladder.mjs', 'gate-dup.mjs', 'domain-model-test.mjs', 'map-gates.mjs'].map((f) => readFileSync(join(__dirname, '../../e2e-functional', f), 'utf8')).join('\n');
    expect(added.length).toBeGreaterThan(5);
    for (const k of added) expect(suite, k).toMatch(new RegExp(`\\b${k.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\b`));
  });

  it('delDialog opens the removal the key names, else the first of its kind', () => {
    installHooks();
    document.body.innerHTML = '<div class="view on"><button data-del="deprecate:a">d</button><button data-del="claim:a:postgresql">c</button></div>';
    const hit: string[] = []; document.querySelectorAll<HTMLElement>('[data-del]').forEach((b) => b.addEventListener('click', () => hit.push(b.dataset.del!)));
    const w = window as unknown as { delDialog: (k: string) => void };
    w.delDialog('deprecate:a'); w.delDialog('claim:invoices:postgresql');
    expect(hit).toEqual(['deprecate:a', 'claim:a:postgresql']);
    document.body.innerHTML = '';
  });
});
