/**
 * The primary navigation (SPEC 20, option B2): one model for the sidebar, its icon rail,
 * the phone drawer and the command palette, so the four never disagree on a name, an
 * order or which page a route belongs to. Pure, no runes.
 */
import {
  ownersUrl, readinessUrl, fleetOverviewUrl, compareDiffUrl, deliveryInboxUrl,
  fleetSourcesUrl, fleetOfferingsUrl, metricsUrl, buildUrl, parseHash,
} from './router';
import { formatCount } from './format';

export interface NavItem {
  key: string;
  label: string;
  href: string;
  /** route.view values whose page this item is (ROUTE_REGISTRY's nav, routes.ts). */
  views: string[];
  /** Entity kinds whose pages belong under this item (every entity page shares one view). */
  kinds?: string[];
  /** A path from NAV_GLYPH, drawn at 20px. */
  glyph: string;
}

export interface NavGroup {
  /** Always empty on a Fleet host: the sidebar has no section labels. */
  label: string;
  /** The group pinned at the bottom of the sidebar (Data sources, Settings). */
  bottom?: boolean;
  items: NavItem[];
}

// The kind glyphs of lib/figure.ts plus the pages that are not kinds. Home is a house so
// it never reads as four squares.
export const NAV_GLYPH: Record<string, string> = {
  overview: 'M3 11 L12 4 L21 11 M5.5 9.5 V20 H18.5 V9.5 M10 20 V14 H14 V20',
  build: 'M3.5 13.5 H10.5 V20.5 H3.5 Z M13.5 13.5 H20.5 V20.5 H13.5 Z M8.5 3.5 H15.5 V10.5 H8.5 Z',
  attention: 'M12 4 L21 20 H3 Z M12 10 V14 M12 17 V17.5',
  service: 'M4 7 L12 3 L20 7 L20 17 L12 21 L4 17 Z M4 7 L12 11 L20 7 M12 11 V21',
  owner: 'M12 11 A3.5 3.5 0 1 0 12 4 A3.5 3.5 0 1 0 12 11 Z M5 20 C5 15.5 19 15.5 19 20',
  offering: 'M3 9 L12 4 L21 9 L12 14 Z M6 11 V17 L12 20 L18 17 V11',
  change: 'M4 12 H20 M14 6 L20 12 L14 18',
  environment: 'M3 21 H21 V4 H17 V9 H12 V14 H7 V18 H3 Z',
  metrics: 'M4 20 H20 M6 20 V15 M10 20 V11 M14 20 V13 M18 20 V6 M5 12 L10 7 L14 9 L19 4',
  source: 'M4 5 A8 3 0 1 0 20 5 A8 3 0 1 0 4 5 Z M4 5 V19 A8 3 0 0 0 20 19 V5 M4 12 A8 3 0 0 0 20 12',
  // a list with a check: a record of what happened
  audit: 'M9 6 H20 M9 12 H20 M9 18 H20 M3 6 L4.5 7.5 L7 5 M3 12 H6 M3 18 H6',
  settings: 'M12 15 A3 3 0 1 0 12 9 A3 3 0 1 0 12 15 Z M12 2 V5 M12 19 V22 M2 12 H5 M19 12 H22 M4.9 4.9 L7 7 M17 17 L19.1 19.1 M4.9 19.1 L7 17 M17 7 L19.1 4.9',
};

// The views each item lights; views.test.ts keeps them equal to ROUTE_REGISTRY's nav.
const VIEWS: Record<string, string[]> = {
  overview: ['fleet-overview', 'me', 'fleet', 'fleet-entity-list', 'changes', 'fleet-feed', 'fleet-person', 'repository'],
  offerings: ['fleet-offerings', 'fleet-golden-paths'],
  build: ['build'],
  delivery: ['delivery-inbox', 'delivery-environments', 'delivery-autonomy', 'delivery-change', 'delivery-history', 'delivery-publish', 'delivery-stage'],
  metrics: ['metrics', 'metrics-runs'],
  sources: ['fleet-sources', 'fleet-cluster'],
  audit: ['audit'],
  settings: ['settings'],
  services: ['list', 'detail'],
  compare: ['diff'],
  owners: ['owners', 'owner-detail'],
  readiness: ['readiness'],
};

const item = (key: string, label: string, href: string, glyph: string, kinds?: string[]): NavItem =>
  ({ key, label, href, views: VIEWS[key] ?? [], glyph, ...(kinds ? { kinds } : {}) });

/** Metrics, one item for the sidebar and the palette (D12: always shown on a Fleet host). */
export function metricsNavItem(): NavItem {
  return item('metrics', 'Metrics', metricsUrl(), 'metrics');
}

/**
 * navGroups is the sidebar of a Fleet host, or of a host whose capabilities are not known
 * yet (the common case, so it never flashes the legacy bar first): the daily pages at the
 * top and Data sources, the Audit log and Settings pinned at the bottom, with no section labels
 * (amendments 2026-11-25l and m). Home merges My work and the Overview and hosts the
 * service, owner and domain pages. Delivery and the Audit log show only once the host
 * CONFIRMS them, so a cluster without them never flashes a dead item. Settings always
 * shows, as in the approved mockup: its page says what it holds until 511-S9 fills it.
 */
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function navGroups(capabilities: any): NavGroup[] {
  return [
    {
      label: '',
      items: [
        item('overview', 'Home', fleetOverviewUrl(), 'overview', ['service', 'revision', 'target', 'owner', 'domain', 'external', 'repository']),
        item('build', 'Build', buildUrl(), 'build'),
        // A golden path's entity page is a service page, lit here like its breadcrumb.
        item('offerings', 'Offerings', fleetOfferingsUrl(), 'offering', ['offering', 'golden-path']),
        ...(capabilities?.delivery === true ? [item('delivery', 'Delivery', deliveryInboxUrl(), 'environment')] : []),
        metricsNavItem(),
      ],
    },
    {
      label: '',
      bottom: true,
      items: [
        item('sources', 'Data sources', fleetSourcesUrl(), 'source', ['source']),
        // Amendment 26i: pinned beside Data sources once the host serves it.
        ...(capabilities?.auditLog === true ? [item('audit', 'Audit log', '#/audit', 'audit')] : []),
        // Settings (511-S9): the installation's chart values, the same page the palette opens.
        item('settings', 'Settings', '#/settings', 'settings'),
      ],
    },
  ];
}

/** The legacy host (the offline `pacto doc` export) keeps its own top bar items. */
export function legacyNav(): NavItem[] {
  return [
    item('services', 'Services', '#/services', 'service'),
    item('owners', 'Owners', ownersUrl(), 'owner'),
    item('readiness', 'Readiness', readinessUrl(), 'attention'),
    item('compare', 'Compare', compareDiffUrl(), 'change'),
  ];
}

/**
 * navCurrent is the aria-current an item takes: "page" on the page it opens, "true" on a
 * page beneath it (an entity page, a Delivery tab other than the inbox), so the item is
 * marked in both sidebar states without claiming to be the page itself.
 */
export function navCurrent(item: NavItem, view: string, kind: string): 'page' | 'true' | undefined {
  if (view === 'fleet-entity') return (item.kinds || []).includes(kind) ? 'true' : undefined;
  if (!item.views.includes(view)) return undefined;
  // The page the item opens is "page"; every other page beneath it (a Delivery tab other
  // than the inbox, the full-screen map under Home) is "true".
  return parseHash(item.href).view === view ? 'page' : 'true';
}

/**
 * attentionBadge is the count the Home item shows (Needs attention is the list beside its map): the items above info severity
 * (AttentionPreview.actionable), so documentation gaps never inflate it. An older engine
 * sends no `actionable`, and the full total stands in. null = not known.
 */
export function attentionBadge(a: { actionable?: number; total?: number } | null | undefined): number | null {
  return a?.actionable ?? a?.total ?? null;
}

const COMPACT = new Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 1 });

/** A count in the 232px sidebar: 1.2K over 999, so a row never grows past its column. */
export function navCount(n: number): string {
  return n > 999 ? COMPACT.format(n) : formatCount(n);
}

/** The rail badge has room for two digits. */
export function railCount(n: number): string {
  return n > 99 ? '99+' : formatCount(n);
}

export interface SourceCounts { total?: number; available?: number; partial?: number; stale?: number; unavailable?: number }

/**
 * sourceHealth is the Data sources dot: a disc when every source reports, a ring when
 * some do not or report stale or partial data (the shape carries the state, never only
 * the colour, and the stale and incomplete counts put it in words). null = not known.
 */
export function sourceHealth(c: SourceCounts | null | undefined): { total: number; reporting: number; stale: number; incomplete: number; partial: boolean } | null {
  const total = c?.total ?? 0;
  if (!total) return null;
  const reporting = total - (c?.unavailable ?? 0);
  const stale = c?.stale ?? 0, incomplete = c?.partial ?? 0;
  return { total, reporting, stale, incomplete, partial: reporting < total || stale > 0 || incomplete > 0 };
}
