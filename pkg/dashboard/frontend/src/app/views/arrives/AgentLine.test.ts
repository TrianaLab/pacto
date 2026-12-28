// R14-14 (RC96) detector: the agent line names each tool by the one string it shows and copies, and its note is visible
// text, never a hover title or a hidden second wording that can drift from what is shown
import { it, expect } from 'vitest';
import { mount, unmount } from 'svelte';
import AgentLine from './AgentLine.svelte';

it('shows, copies and names every tool by the same string, and says its note once, visibly', () => {
  const tools = ['pacto_block_get', 'pacto_block_plan', 'pacto_block_publish'];
  const app = mount(AgentLine, { target: document.body, props: { tools, note: 'plan and apply; a person approves sensitive changes' } });
  const p = document.querySelector('.agentline')!;
  expect(p.hasAttribute('title')).toBe(false);
  expect(p.querySelector('.visually-hidden')).toBeNull();
  const shown = [...p.querySelectorAll('.cp .mono')].map((x) => x.textContent);
  const copied = [...p.querySelectorAll('[data-copy]')].map((x) => x.getAttribute('data-copy'));
  expect(shown).toEqual(tools);
  expect(copied).toEqual(tools);
  expect(p.textContent!.match(/plan and apply/g)).toHaveLength(1);
  unmount(app); document.body.innerHTML = '';
});
