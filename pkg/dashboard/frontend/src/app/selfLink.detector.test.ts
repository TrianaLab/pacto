// duplicate-control's own-page rule (e2e-functional/vqa-detect.js <self-link>): an "Open <x>" link to the page it is drawn
// on is a self-link, and one that only adds to the query (?tab=built&lv=3, ?cl=ap-dev) is another view only when following
// it visibly changes the page. The rule let every query-only link through unproven (9edd6c8b3d); this holds it to the proof.
import { it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const det = readFileSync(join(__dirname, '..', '..', 'e2e-functional', 'vqa-detect.js'), 'utf8');
const block = det.slice(det.indexOf('// <self-link>'), det.indexOf('// </self-link>'));
type Link = { n: string; href: string };
const selfLinks = (hash: string, links: Link[], follow: (h: string) => Promise<[string, string]>) => {
  const w: Record<string, unknown> = {};
  new Function('window', 'location', block)(w, { hash });
  const els = links.map((l) => ({ getAttribute: () => l.href, closest: () => null, n: l.n }));
  return (w.__vqaSelfLinks as (l: unknown[], v: unknown, n: unknown, f: unknown) => Promise<string[]>)(els, () => true, (x: Link) => x.n, follow);
};

it('the block is there to test', () => {
  expect(block).toMatch(/window\.__vqaSelfLinks = async function/);
  expect(det).toMatch(/await window\.__vqaSelfLinks\(root\.querySelectorAll\('a\[href\^="#\/"\]'\), vis, name\)/);
});

it('a query-only link that changes nothing is a self-link; one whose page changes is another view', async () => {
  const followed: string[] = [];
  const page = (changes: Record<string, boolean>) => async (h: string): Promise<[string, string]> => { followed.push(h); return ['before', changes[h] ? 'after' : 'before']; };
  const links = [
    { n: 'Open the interface', href: '#/offerings/pg?tab=built&lv=3' },
    { n: 'Open ap-dev to approve it', href: '#/offerings/pg?cl=ap-dev' },
    { n: 'Open pg', href: '#/offerings/pg' },
    { n: 'Open orders', href: '#/services/orders' },
  ];
  // nothing changes when either is followed: both are self-links, as is the plain one; another page is never one
  expect(await selfLinks('#/offerings/pg', links, page({}))).toEqual([
    '"Open the interface" opens the page it is on (following it changes nothing on the page)',
    '"Open ap-dev to approve it" opens the page it is on (following it changes nothing on the page)',
    '"Open pg" opens the page it is on',
  ]);
  expect(followed).toEqual(['#/offerings/pg?tab=built&lv=3', '#/offerings/pg?cl=ap-dev']);
  // the level changes the page, the cluster does not
  expect(await selfLinks('#/offerings/pg', links, page({ '#/offerings/pg?tab=built&lv=3': true }))).toEqual([
    '"Open ap-dev to approve it" opens the page it is on (following it changes nothing on the page)',
    '"Open pg" opens the page it is on',
  ]);
  // a query the address already holds adds nothing, so it is never followed (drill and dp aside)
  followed.length = 0;
  expect(await selfLinks('#/offerings/pg?cl=ap-dev&drill=x', [{ n: 'Open ap-dev', href: '#/offerings/pg?cl=ap-dev' }], page({}))).toEqual(['"Open ap-dev" opens the page it is on']);
  expect(followed).toEqual([]);
});
