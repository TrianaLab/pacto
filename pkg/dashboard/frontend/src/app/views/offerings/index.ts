// The catalog area's chunk (#600, phase M7), as the router picks its pages: an interface or adapter page,
// Offerings and its golden paths tab, Use an offering, an offering's page (with its ?accept=1 drawer), Create service
// from a golden path and a golden path's page; each page's load reads what it shows before it renders.
import { page, type Route } from '../../router.ts';
import { pageParam } from '../../kit/kit.ts';
import { readInterfaces, readCanonical, readCanonCode } from '../../data/api/canonical.ts';
import { readMap } from '../../data/api/arrives.ts';
import { filteredOfferings, auditOf, catalogWithFacts, pickPage, withEntries, catalogObjects, goldenPath, goldenPathPage, offering, offeringPage } from '../../data/api/offerings.ts';

import ViewOfferings from './ViewOfferings.svelte';
import ViewOffering from './ViewOffering.svelte';
import ViewCreateInfra from './ViewCreateInfra.svelte';
import ViewGoldenPath from './ViewGoldenPath.svelte';
import ViewCreateService from './ViewCreateService.svelte';
import ViewCanonical from './ViewCanonical.svelte';

const name = (r: Route) => r.seg[1] ?? '';
const sub = (r: Route) => r.seg[2] ?? '';
const canonical = (r: Route) => r.seg[0] === 'interfaces' || r.seg[0] === 'adapters';
const offerings = (r: Route) => r.seg[0] === 'offerings';

export const pages = [
  page({
    match: canonical, view: ViewCanonical,
    load: async (r) => {
      const kind = r.seg[0] === 'interfaces' ? ('interface' as const) : ('adapter' as const);
      const [canon, code, audit] = await Promise.all([readCanonical(kind, name(r)), readCanonCode(kind, name(r)), auditOf([name(r)]).catch(() => null)]);
      return { canon, code, audit, name: name(r), kind };
    },
  }),
  page({
    // past one page of declared offerings the Offerings tab pages them by the server's offsets (?pk=), as the picker does
    match: (r) => offerings(r) && !name(r), view: ViewOfferings,
    load: async (r) => {
      const pk = pageParam('pk', Infinity, r.query);
      // an interface category or family (?cat=, ?fam=) is the server's filter over every page
      const cat = r.query.get('cat') ?? '', fam = r.query.get('fam') ?? '';
      const [c, pg, ifaces, f] = await Promise.all([catalogWithFacts(), pk > 1 && !cat && !fam ? pickPage(pk) : null, readInterfaces(), cat || fam ? filteredOfferings(cat, fam) : null]);
      const offs = f ? { offerings: f.offerings, offTotal: f.total } : pg ? { offerings: pg.offerings } : {};
      return { catalog: { ...c, ...offs, ifaces }, audit: await auditOf(catalogObjects(c)) };
    },
  }),
  page({
    match: (r) => offerings(r) && sub(r) === 'create', view: ViewCreateInfra,
    load: async (r) => {
      // only step 0 lists the catalog to pick from; a later step reads its one offering
      const pick = !(+(r.query.get('step') ?? '') > 0);
      const [picker, off] = await Promise.all([pick ? pickPage(pageParam('pk', Infinity, r.query)) : null, name(r) === '-' ? null : offering(name(r)).then(withEntries)]);
      return { picker, off, name: name(r) };
    },
  }),
  page({ match: offerings, view: ViewOffering, load: async (r) => { const [p, map] = await Promise.all([offeringPage(name(r)), readMap()]); return { page: p, map, name: name(r) }; } }),
  page({
    match: (r) => sub(r) === 'create', view: ViewCreateService,
    load: async (r) => { const [gp, map] = await Promise.all([goldenPath(name(r)), readMap()]); return { gp, map, name: name(r) }; },
  }),
  page({ match: () => true, view: ViewGoldenPath, load: async (r) => { const [gp, map] = await Promise.all([goldenPathPage(name(r)), readMap()]); return { gp, map, name: name(r) }; } }),
];
