// The flows' counts (unified audit round 6, R6-04, RC12): a count a flow page says is computed once here, over the scope
// the page shows, so a sentence never counts the whole catalog beside a filtered grid ("You can add 1 of the 25" under a
// category that holds 3).
import { offeringCounts, offeringCountSaid, type Catalog, type Off } from '../api/offerings.ts';

// offeringCountsIn: what the person can add and the declared total, over the offerings a filter keeps (no filter: the
// catalog's own figures, which count past the page read here); the sentence names the filter it counts in
export function offeringCountsIn(catalog: Catalog, can: readonly Off[], cannot: readonly Off[], keep: ((o: Off) => boolean) | null, label = ''): { all: number; mine: number; said: string } {
  if (!keep) { const f = offeringCounts(catalog); return { all: f.all, mine: f.mine, said: offeringCountSaid(f) }; }
  const mine = can.filter(keep).length, all = mine + cannot.filter((o) => keep(o) && o.prov === 'declared').length;
  const said = !all ? `The platform offers nothing in ${label} yet.` : `In ${label}, you can add ${mine === all ? (all === 1 ? 'it' : `all ${all}`) : `${mine} of the ${all}`} offering${all === 1 ? '' : 's'} the platform offers${mine < all ? '; the rest are under Not available to you' : ''}.`;
  return { all, mine, said };
}
