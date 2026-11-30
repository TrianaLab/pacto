// The port's data layer (#600, phase M3): every answer comes from the generated SDK (lib/api.ts) and is cached per fleet
// snapshot. When the poll sees a new snapshot the cache empties and the page re-reads; nothing is seeded or invented.
// ponytail: one Map for the whole app, no eviction; it empties on every snapshot change, which bounds it to one snapshot.
const cache = new Map<string, Promise<unknown>>();
let snapshot = '';

// cached answers key from the current snapshot, asking once; a failed ask is forgotten so the next read retries it.
export function cached<T>(key: string, ask: () => Promise<T>): Promise<T> {
  let p = cache.get(key) as Promise<T> | undefined;
  if (!p) {
    p = ask();
    cache.set(key, p);
    p.catch(() => cache.get(key) === p && cache.delete(key));
  }
  return p;
}

// setSnapshot records the poll's snapshot id; a different one empties the cache and returns true.
export function setSnapshot(id: string): boolean {
  if (!id || id === snapshot) return false;
  const changed = snapshot !== '';
  snapshot = id;
  if (changed) cache.clear();
  return changed;
}

// forget empties the cache without a new snapshot: the reader asked for fresh data, or a test starts over.
export function forget(): void {
  cache.clear();
}

export const resetCore = () => {
  cache.clear();
  snapshot = '';
};
