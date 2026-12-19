// The Agent fold says what it holds while it is closed (cold test 3 M6: an unexplained AGENT expander).
import { it, expect } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import Cli from './Cli.svelte';

it('says in one line, closed, that it is the same from a terminal or an AI agent', () => {
  const app = mount(Cli, { target: document.body, props: { s: 'pacto fleet get x', mcp: 'pacto_fleet_get' } });
  flushSync();
  expect(document.querySelector('details.cli > summary')!.textContent).toBe('Agent: do the same from a terminal or an AI agent');
  unmount(app); document.body.innerHTML = '';
});
