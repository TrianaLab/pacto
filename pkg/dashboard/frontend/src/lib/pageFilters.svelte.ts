/**
 * The page's filters, its Expected/Observed lens and its time window, in one store
 * every figure on the page reads (#600 Decision 12), so a change moves them together.
 * The URL is the store: reading follows the hash query reactively, so a control
 * that writes it (in place, through replaceHashParams) redraws every figure at once
 * and the view stays shareable. Any other page filter is one hashParam(key) away.
 */
import { hashParam } from './hashQuery.svelte';
import { LENSES, type Lens } from './fleetMap/lens';

export const pageFilters = {
  /** The lens: what contracts declare (expected), what Pacto sees (observed) or both. */
  get lens(): Lens {
    const l = hashParam('lens');
    return (LENSES as readonly string[]).includes(l) ? (l as Lens) : 'both';
  },
  /** The time window key (7d, 30d, ...); '' is the page's default. */
  get window(): string {
    return hashParam('window');
  },
};
