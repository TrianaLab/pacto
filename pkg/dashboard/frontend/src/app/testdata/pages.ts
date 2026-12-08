// The view an area's pages draw at an address, as RenderView picks it: the first page whose match holds.
import type { Component } from 'svelte';
import type { Page, Route } from '../router.ts';

export function viewAt(pages: Page[], r: Route): Component<any> {
  const p = pages.find((x) => x.match(r));
  if (!p) throw new Error('no page answers ' + r.path);
  return p.view;
}

// What the page at an address reads before it renders, as RenderView asks it.
export async function loadAt(pages: Page[], r: Route): Promise<Record<string, any>> {
  const p = pages.find((x) => x.match(r));
  if (!p) throw new Error('no page answers ' + r.path);
  return p.load ? p.load(r) : {};
}
