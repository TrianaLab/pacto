/**
 * stableKeys keys a live list by what each item is, never by where it sits: each key is
 * the item's base key, suffixed only when an earlier item shares it. An item that lands
 * in front of the list (a new change, a new event) shifts no other row's key, so a keyed
 * `{#each}` keeps every row it already drew, and an expanded row stays open (#600 P36d).
 * Use it as `{#each items as x, i (keys[i])}` with `keys = stableKeys(items, base)`.
 */
export function stableKeys<T>(items: readonly T[], base: (item: T) => string): string[] {
  const seen = new Map<string, number>();
  return items.map((x) => {
    const b = base(x);
    const n = seen.get(b) ?? 0;
    seen.set(b, n + 1);
    return n ? `${b}#${n}` : b;
  });
}
