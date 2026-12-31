// Its own module so the first load stays without it: only the change flow's Show the change reads it.
// lineDiff: now against was, line by line (a longest common subsequence): '+ ' a line now adds, '- ' one it drops, '  ' a
// line kept within ctx lines of a change, '…' for each run of kept lines folded away; '' when nothing changes.
// ponytail: O(n·m) table, fine for one contract (a few hundred lines); a Myers diff if files grow to thousands.
export function lineDiff(was: string, now: string, ctx = 2): string {
  const a = was.split('\n'), b = now.split('\n');
  const L = Array.from({ length: a.length + 1 }, () => new Array<number>(b.length + 1).fill(0));
  for (let i = a.length - 1; i >= 0; i--) for (let j = b.length - 1; j >= 0; j--) L[i][j] = a[i] === b[j] ? L[i + 1][j + 1] + 1 : Math.max(L[i + 1][j], L[i][j + 1]);
  const ops: [string, string][] = [];
  let i = 0, j = 0;
  while (i < a.length || j < b.length) {
    if (i < a.length && j < b.length && a[i] === b[j]) { ops.push([' ', a[i++]]); j++; } else if (i < a.length && (j >= b.length || L[i + 1][j] >= L[i][j + 1])) ops.push(['-', a[i++]]); else ops.push(['+', b[j++]]);
  }
  if (!ops.some(([o]) => o !== ' ')) return '';
  const out: string[] = [];
  ops.forEach(([o, l], k) => {
    if (ops.slice(Math.max(0, k - ctx), k + ctx + 1).some(([x]) => x !== ' ')) out.push(`${o} ${l}`);
    else if (out.at(-1) !== '…') out.push('…');
  });
  return out.join('\n');
}
