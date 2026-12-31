// dealByCost(items, cost, n, key): n lists that hold every item once, dealt by cost: the costliest item first (ties by key),
// each to the list with the least cost so far (ties to the lower list), so no list carries more than an even share
// plus one item. The same items deal the same way on every run, whatever order they came in. crawl.mjs deals its route
// widths into slices by it: dealt every n-th, slice 25 drew revision, build-catalog and x-build-env at 1440 (401 controls
// beside a mean of 199) and ran past its budget.
export function dealByCost(items, cost, n, key = String) {
  const out = Array.from({ length: n }, () => []), load = Array(n).fill(0);
  items.map((x, i) => [x, cost(x), i, key(x)]).sort((a, b) => b[1] - a[1] || (a[3] < b[3] ? -1 : a[3] > b[3] ? 1 : 0)).forEach(([x, c, i]) => { const k = load.indexOf(Math.min(...load)); load[k] += c; out[k].push([x, i]); });
  return out.map((l) => l.sort((a, b) => a[1] - b[1]).map(([x]) => x));
}
// a crawl route width's cost: its controls on the baseline (controls-baseline.json, opens), plus a route's own load and reads;
// one the baseline has not seen yet counts as about the heaviest
export const unitCost = (opens, id, w) => { const c = opens[`${id}@${w}`]; return 20 + (c ? Object.keys(c).length : 170); };
