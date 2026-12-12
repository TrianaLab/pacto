// The catalog area's chunk (#600, phase M7), as the router picks its pages: an interface's or adapter's old address (a
// chooser of the offerings that use it, M16 phase 9),
// Offerings with its two tabs, Request and a request's result, an offering's page (with its ?accept=1 drawer), Create service
// from a golden path and a golden path's page; each page's load reads what it shows before it renders.
import { page, type Route } from '../../router.ts';
import { pageParam } from '../../kit/kit.ts';
import { readInterfaces, readCanonical } from '../../data/api/canonical.ts';
import { readMap } from '../../data/api/arrives.ts';
import { filteredOfferings, catalogWithFacts, pickPage, withEntries, goldenPath, goldenPathPage, offering, offeringPage, myServices, requestStatus } from '../../data/api/offerings.ts';

import ViewOfferings from './ViewOfferings.svelte';
import ViewOffering from './ViewOffering.svelte';
import ViewRequest from './ViewRequest.svelte';
import ViewRequestResult from './ViewRequestResult.svelte';
import ViewGoldenPath from './ViewGoldenPath.svelte';
import ViewCreateService from './ViewCreateService.svelte';
import ViewChooser from './ViewChooser.svelte';

const name = (r: Route) => r.seg[1] ?? '';
const sub = (r: Route) => r.seg[2] ?? '';
const canonical = (r: Route) => r.seg[0] === 'interfaces' || r.seg[0] === 'adapters';
const offerings = (r: Route) => r.seg[0] === 'offerings';

export const pages = [
  page({
    match: canonical, view: ViewChooser,
    load: async (r) => {
      const kind = r.seg[0] === 'interfaces' ? ('interface' as const) : ('adapter' as const);
      return { canon: await readCanonical(kind, name(r)), name: name(r), kind };
    },
  }),
  page({
    // past one page of declared offerings the Offerings tab pages them by the server's offsets (?pk=), as the picker does
    match: (r) => offerings(r) && !name(r), view: ViewOfferings,
    load: async (r) => {
      const pk = pageParam('pk', Infinity, r.query);
      // an interface category or family (?cat=, ?fam=) is the server's filter over every page
      const cat = r.query.get('cat') ?? '', fam = r.query.get('fam') ?? '';
      const [c, pg, ifaces, f, mine] = await Promise.all([catalogWithFacts(), pk > 1 && !cat && !fam ? pickPage(pk) : null, readInterfaces(), cat || fam ? filteredOfferings(cat, fam) : null, myServices()]);
      const offs = f ? { offerings: f.offerings, offTotal: f.total } : pg ? { offerings: pg.offerings } : {};
      return { catalog: { ...c, ...offs, ifaces }, mine };
    },
  }),
  page({
    // a request's result: #/offerings/requests/<service>.<offering>, read from the fleet
    match: (r) => offerings(r) && name(r) === 'requests' && !!sub(r), view: ViewRequestResult,
    load: async (r) => { const id = decodeURIComponent(sub(r)), i = id.lastIndexOf('.'); const [svc, off] = i < 0 ? ['', ''] : [id.slice(0, i), id.slice(i + 1)]; return { svc, offering: off, st: svc ? await requestStatus(off, svc) : null }; },
  }),
  page({ match: (r) => offerings(r) && sub(r) === 'request', view: ViewRequest, load: async (r) => ({ off: await offering(name(r)).then(withEntries), name: name(r) }) }),
  page({ match: offerings, view: ViewOffering, load: async (r) => { const [p, map, mine] = await Promise.all([offeringPage(name(r)), readMap(), myServices()]); return { page: p, map, mine, name: name(r) }; } }),
  page({
    match: (r) => sub(r) === 'create', view: ViewCreateService,
    load: async (r) => { const [gp, map] = await Promise.all([goldenPath(name(r)), readMap()]); return { gp, map, name: name(r) }; },
  }),
  page({ match: () => true, view: ViewGoldenPath, load: async (r) => { const [gp, map] = await Promise.all([goldenPathPage(name(r)), readMap()]); return { gp, map, name: name(r) }; } }),
];
