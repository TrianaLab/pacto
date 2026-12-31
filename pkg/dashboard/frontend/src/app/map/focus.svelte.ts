// The focus state of the one fleet view (focusService, exitFocus): one service read as the isometric neighbourhood its
// page draws (loadFocus, scenes.ts neighbourhood). The fleet view draws it, the mode bar names it, the problems beside
// the drawing, a model and the find box start it. focus.set puts an already read model in focus (a service page).
import { loadFocus, type ServiceModel } from '../data/shell/entity.ts';
import type { FleetMapStore } from '../data/shell/home.ts';
import type { ProductAttentionList } from '../../lib/api.ts';

export type FocusItem = NonNullable<ProductAttentionList['items']>[number];

class Focus {
  S = $state.raw<ServiceModel | null>(null);
  item = $state.raw<FocusItem | null>(null);
  /** The mounted fleet view: with none, a focus has nowhere to be drawn. */
  store: FleetMapStore | null = null;
  /** The fleet view that owns the focus: the view a route change leaves never clears the next view's focus. */
  holder: object | null = null;
}
export const focus = new Focus();
let seq = 0;

/**
 * focusService reads one service's neighbourhood (an inferred service or an external system draws the one Pacto
 * observes); it answers false when there is no fleet view or the read failed, so the caller opens its page.
 */
export async function focusService(service: string, opts: { item?: FocusItem | null } = {}): Promise<boolean> {
  if (!focus.store) return false;
  const n = ++seq;
  const m = await loadFocus(service.replace(/^service:/, '')).catch(() => null);
  if (n !== seq) return true; // a newer focus was asked meanwhile: it draws instead
  if (!m) return false;
  focus.item = opts.item ?? null;
  focus.S = m;
  return true;
}

export function setFocus(m: ServiceModel): void { seq++; focus.item = null; focus.S = m; }

export function exitFocus(): void {
  seq++;
  if (!focus.S) return;
  focus.item = null;
  focus.S = null;
}
