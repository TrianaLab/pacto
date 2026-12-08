// The change feed's area chunk (#600, phase M4): #/feed, its window (w), type (ty) and page (fp) in the address.
import { page, type Route } from '../../router.ts';
import { pageParam } from '../../kit/kit.ts';
import { feedPage, FEED_TYPES, FEED_WINDOWS, type FeedWindow } from '../../data/api/home.ts';
import ViewFeed from './ViewFeed.svelte';

async function load(r: Route) {
  const q = r.query;
  const window = (FEED_WINDOWS as readonly string[]).includes(q.get('w') ?? '') ? (q.get('w') as FeedWindow) : '24h';
  const type = (FEED_TYPES as readonly string[]).includes(q.get('ty') ?? '') ? q.get('ty')! : '';
  const page = pageParam('fp', Infinity, q);
  return { feed: await feedPage(window, type, page, 30), window, type, page };
}

export const pages = [page({ match: () => true, load, view: ViewFeed })];
