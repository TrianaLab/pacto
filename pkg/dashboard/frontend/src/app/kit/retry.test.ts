// R6-08 (RC60): every Try again reads the frame again (who is signed in, their teams and scope, the badge), so a read that
// failed while the engine restarted never leaves the tab signed out; main.ts listens for it
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import LoadError from './LoadError.svelte';
import { RETRY_EVENT } from '../data/errors.ts';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });
describe('Try again reads the frame again (R6-08)', () => {
  it('LoadError dispatches the retry event, then retries its read', () => {
    const seen: string[] = [];
    addEventListener(RETRY_EVENT, () => seen.push('frame'), { once: true });
    app = mount(LoadError, { target: document.body, props: { f: { kind: 'failed', text: 'Pacto could not load this.', act: 'Try again' } as never, retry: () => seen.push('read') } });
    flushSync();
    document.querySelector<HTMLButtonElement>('[data-load-error-act]')!.click();
    expect(seen).toEqual(['frame', 'read']);
  });
  it('the boot reads the frame on it, and Waiting dispatches it too', () => {
    expect(readFileSync(join(__dirname, '../main.ts'), 'utf8')).toMatch(/addEventListener\(RETRY_EVENT, \(\) => void loadFrame\(\)\)/);
    expect(readFileSync(join(__dirname, 'Waiting.svelte'), 'utf8')).toMatch(/retried\(\); retry(?:All)?\(\)/);
  });
});
