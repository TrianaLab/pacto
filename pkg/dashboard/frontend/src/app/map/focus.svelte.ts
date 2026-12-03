// The mockup's focus mode state (focusService, exitFocus): one service and its neighbourhood from fleet-map-focus,
// laid out by lib/fleetMap/focus. The map draws it, the mode bar names it, the rail and the find box start it.
import { layoutFocus, type FocusLayout } from '../../lib/fleetMap/focus';
import type { FleetMapStore } from '../data/api/map.ts';
import type { ProductAttentionList } from '../../lib/api.ts';

export type FocusItem = NonNullable<ProductAttentionList['items']>[number];

class Focus {
  L = $state.raw<FocusLayout | null>(null);
  item = $state.raw<FocusItem | null>(null);
  /** Exit back to the view before the focus (the mockup's S.restore) or stay where the map is. */
  restore = true;
  store: FleetMapStore | null = null;
}
export const focus = new Focus();

/** focusService reads one service's focus; it answers false when the read failed so the caller can fall back. */
export async function focusService(service: string, opts: { hops?: number; item?: FocusItem | null } = {}): Promise<boolean> {
  const a = await focus.store?.loadFocus(service, opts.hops ?? 1);
  if (!a) return false;
  focus.item = opts.item ?? null;
  focus.L = layoutFocus(a);
  return true;
}

export function exitFocus(restore = true): void {
  if (!focus.L) return;
  focus.restore = restore;
  focus.item = null;
  focus.L = null;
}
