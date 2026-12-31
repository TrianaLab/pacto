// The one person store (flow audit B7): a host that signs people in itself acts as the person last picked, across
// reloads; an address that names a person (?as=) or a running story keeps its own.
import { it, expect } from 'vitest';
import { restorePerson, PERSON_KEY } from './frame.svelte.ts';

type Host = { __pactoPeople?: [string, string, string][]; __pactoAs?: string; __pactoSetPersona?: (n: string, fresh: boolean) => Promise<string> };
it('saves every switch and acts as the saved person after a reload', async () => {
  const w = window as unknown as Host, asked: [string, boolean][] = [];
  w.__pactoPeople = [['alice', 'Alice', 'team payments'], ['pat', 'Pat', 'team platform']];
  w.__pactoAs = 'pat';
  window.dispatchEvent(new Event('pacto:identity'));
  expect(localStorage.getItem(PERSON_KEY)).toBe('pat');
  // a reload: the host starts as alice again, the store picks pat back
  w.__pactoAs = 'alice';
  w.__pactoSetPersona = async (n, fresh) => { asked.push([n, fresh]); return ''; };
  await restorePerson();
  expect(asked).toEqual([['pat', false]]);
  delete w.__pactoPeople; delete w.__pactoAs; delete w.__pactoSetPersona; localStorage.clear();
});
