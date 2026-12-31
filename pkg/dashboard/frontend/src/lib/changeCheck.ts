/**
 * Check a change (#600 P28): what the picker remembers and what the Just landed strip
 * shows. Recent services are canonical keys with their label, newest first, kept in
 * this browser only; a store that cannot be read or written is an empty list.
 */
import type { FeedAnswer } from './api.ts';

const KEY = 'pacto-change-recent';
const MAX_RECENT = 5;
export interface RecentService { key: string; label: string }

export function readRecent(store: Pick<Storage, 'getItem'> | null = globalThis.localStorage ?? null): RecentService[] {
  try {
    const v: unknown = JSON.parse(store?.getItem(KEY) ?? '[]');
    return Array.isArray(v) ? v.filter((r): r is RecentService => typeof r?.key === 'string' && !!r.key && typeof r.label === 'string').slice(0, MAX_RECENT) : [];
  } catch {
    return [];
  }
}

export function rememberRecent(key: string, label: string, store: Pick<Storage, 'getItem' | 'setItem'> | null = globalThis.localStorage ?? null): void {
  try {
    store?.setItem(KEY, JSON.stringify([{ key, label }, ...readRecent(store).filter((r) => r.key !== key)].slice(0, MAX_RECENT)));
  } catch { /* a private window: nothing is remembered */ }
}

/** The feed's newest publishes, each with the revision it names, the service it is of (the served parentService: a publish
 * always names a revision, never a version parsed off its label, R15-fields) and when. */
export function landedOf(f: FeedAnswer): { key: string; label: string; svc: string; href: string; at: string }[] {
  return (f.events ?? []).filter((e) => e.type === 'publish' && e.entity)
    .map((e) => { const label = e.entity.label || e.entity.key; return { key: `${e.entity.key}@${e.at}`, label, svc: e.entity.parentService ?? '', href: e.entity.href ?? '', at: e.at }; });
}
