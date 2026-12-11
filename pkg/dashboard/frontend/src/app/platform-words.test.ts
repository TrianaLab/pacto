// One term per concept on the platform surfaces (#600 M15l): the create goal, the chooser, the Connect dialog and the
// agent access form say the same words.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { CF_GOALS } from './data/api/arrives.ts';
import { AGENT_LEVELS, agentLevelOf } from './kit/vocab.ts';
import ConnectDialog from './ConnectDialog.svelte';
import CfChooser from './views/arrives/CfChooser.svelte';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

describe('platform words', () => {
  it('names connecting a source one way and promises no step count the flow does not have (P13)', () => {
    expect(CF_GOALS.find((g) => g[0] === 'source')![1]).toBe('Connect a data source');
    app = mount(CfChooser, { target: document.body, props: {} as never });
    flushSync();
    expect(document.body.textContent).not.toContain('four short steps');
  });
  it('names agent access and its two levels the same in the Connect dialog, and links to Settings (P9)', () => {
    app = mount(ConnectDialog, { target: document.body, props: { origin: 'https://p.example' } });
    flushSync();
    expect([...document.querySelectorAll('[data-cnscope]')].map((b) => b.textContent)).toEqual(['As granted', 'Read only', 'Propose changes']);
    expect(document.body.textContent).not.toMatch(/access grant|Authoring/);
    expect(document.querySelector('a[href="#/settings?open=set-agents"]')).not.toBeNull();
    expect(Object.values(AGENT_LEVELS).map((l) => l[0])).toEqual(['Read only', 'Propose changes']);
    expect(agentLevelOf(['pacto_block_plan'])).toBe('propose');
    expect(agentLevelOf(undefined)).toBe('read');
  });
});
