// The catalog area's chunk (#600, phase M7), as the router picks its pages: an interface's or adapter's old address (a
// chooser of the offerings that use it, M16 phase 9),
// Offerings with its two tabs, a request's result (Request itself is the service builder), an offering's page (with its ?accept=1 drawer) and a golden
// path's page (its create address is Build a service, router.ts); each page's load reads what it shows before it renders.
import { page, type Route } from '../../router.ts';
import { pageParam } from '../../kit/kit.ts';
import { requestState } from '../../data/flows/request.ts';
import { readInterfaces, readCanonical, readMap, platformOrder, requestablePage, catalogWithFacts, goldenPathPage, offeringPage, myServices, requestStatus, myRequests, blockOf } from '../../data/flows/reads.ts';
// the platform map's environment names, so a resource's environment reads as the platform names it (envName, U11)

import ViewOfferings from './ViewOfferings.svelte';
import ViewOffering from './ViewOffering.svelte';
import ViewRequestResult from './ViewRequestResult.svelte';
import ViewGoldenPath from './ViewGoldenPath.svelte';
import ViewChooser from './ViewChooser.svelte';
import ViewMyRequests from './ViewMyRequests.svelte';

const name = (r: Route) => r.seg[1] ?? '';
const sub = (r: Route) => r.seg[2] ?? '';
const canonical = (r: Route) => r.seg[0] === 'interfaces' || r.seg[0] === 'adapters';
const offerings = (r: Route) => r.seg[0] === 'offerings';

export const pages = [
  page({
    match: canonical, view: ViewChooser,
    load: async (r) => {
      const kind = r.seg[0] === 'interfaces' ? ('interface' as const) : ('adapter' as const);
      // an adapter's price and free-tier fit, from block get's summary (PriceSection): read beside it, unknown when it fails
      const [canon, block] = await Promise.all([readCanonical(kind, name(r)), kind === 'adapter' ? blockOf(`adapter/${name(r)}`) : Promise.resolve(null)]);
      return { canon, name: name(r), kind, cost: block ? block.cost ?? {} : null };
    },
  }),
  page({
    // the cards are the offerings you can request, paged (?pk=) and filtered by interface category or family (?cat=, ?fam=)
    match: (r) => offerings(r) && !name(r), view: ViewOfferings,
    load: async (r) => {
      const pk = pageParam('pk', Infinity, r.query);
      const [c, req, ifaces, mine] = await Promise.all([catalogWithFacts(), requestablePage(pk, r.query.get('cat') ?? '', r.query.get('fam') ?? '', r.query.get('src') ?? '').catch(() => null), readInterfaces(), myServices()]);
      // a card the catalog already read keeps its facts
      const byK = new Map(c.offerings.map((o) => [o.key, o]));
      return { catalog: { ...c, ifaces, req: req && { ...req, offerings: req.offerings.map((o) => byK.get(o.key) ?? o) } }, mine };
    },
  }),
  // the reader's requests, one page for the goal (data/goals.ts my-requests, round 3 W19)
  // R7-05 (RC06): each row's state is the request page's own (data/flows/request.ts requestState), never a second wording
  page({ match: (r) => offerings(r) && name(r) === 'requests' && !sub(r), view: ViewMyRequests, load: async () => { const list = await myRequests(); return { list: list && (await Promise.all(list.map(async (x) => { const s = await requestState(x.svc, x.offering); return { ...x, status: s.word, tone: s.tone }; }))) }; } }),
  page({
    // a request's result: #/offerings/requests/<service>.<offering>, read from the fleet
    match: (r) => offerings(r) && name(r) === 'requests' && !!sub(r), view: ViewRequestResult,
    load: async (r) => { const id = decodeURIComponent(sub(r)), i = id.lastIndexOf('.'); const [svc, off] = i < 0 ? ['', ''] : [id.slice(0, i), id.slice(i + 1)]; return { svc, offering: off, st: svc ? await requestStatus(off, svc) : null }; },
    missing: (p, r) => (p.svc && p.st ? null : { kind: 'Request', name: decodeURIComponent(sub(r)), back: ['Offerings', '#/offerings'] }),
  }),
  page({ match: offerings, view: ViewOffering, load: async (r) => { const [p, map, mine] = await Promise.all([offeringPage(name(r)), readMap(), myServices(), platformOrder()]); return { page: p, map, mine, name: name(r) }; } }),
  page({ match: () => true, view: ViewGoldenPath, load: async (r) => { const [gp, map] = await Promise.all([goldenPathPage(name(r)), readMap()]); return { gp, map, name: name(r) }; } }),
];
