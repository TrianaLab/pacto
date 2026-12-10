// The focus mode state (focusService, exitFocus): one declared service read as the isometric neighbourhood its page
// draws (loadIso, scenes.ts neighbourhood). The map draws it, the mode bar names it, the rail and the find box start it.
import { loadIso, type ServiceModel } from '../data/api/entity.ts';
import type { FleetMapStore } from '../data/api/map.ts';
import type { ProductAttentionList } from '../../lib/api.ts';

export type FocusItem = NonNullable<ProductAttentionList['items']>[number];

class Focus {
  S = $state.raw<ServiceModel | null>(null);
  item = $state.raw<FocusItem | null>(null);
  /** The mounted map: with none, a focus has nowhere to be drawn. */
  store: FleetMapStore | null = null;
}
export const focus = new Focus();
let seq = 0;

/**
 * focusService reads one service's neighbourhood; it answers false when there is no map, the read failed or the
 * service is not a declared one (an external or inferred service has no contract to draw), so the caller opens its page.
 */
export async function focusService(service: string, opts: { item?: FocusItem | null } = {}): Promise<boolean> {
  if (!focus.store) return false;
  const n = ++seq;
  const m = await loadIso(service.replace(/^service:/, '')).catch(() => null);
  if (n !== seq) return true; // a newer focus was asked meanwhile: it draws instead
  if (!m) return false;
  focus.item = opts.item ?? null;
  focus.S = m;
  return true;
}

export function exitFocus(): void {
  seq++;
  if (!focus.S) return;
  focus.item = null;
  focus.S = null;
}
