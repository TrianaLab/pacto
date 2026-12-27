<script lang="ts">
  import { toneColor, glyphOf, rankOf, is, toneOf } from '../../data/states.ts';
  // vRing(): the package at the centre; the revisions that carry it on a ring, grouped by where they run (a
  // band per group); the consumers that call them as the outer ring, the consumers it reaches. VEX not affected is muted; Unknown
  // is hatched, never safe. Same geometry; the labels are text nodes, never markup from the API.
  import { fitTxt, measure } from '../../kit/focus.ts';
  export type RingHit = { svc: string; rev: string; st: 'affected' | 'notAffected' | 'unknown'; where: 'production' | 'running' | 'none'; ver: string; on: string; owner: string; exc: boolean; why: string };
  export type RingCons = { name: string; owner: string; via: string };
  // cons: the rows of the served cve.consumers (pkg/facts), each with the revision it calls; the ring draws them and counts
  // nothing: the consumer figure is the fact's, drawn with FactFig in the strip under the figure (ViewVuln, R11-01 RC12)
  let { id, line, pkg, fix, sev, sevTone, hits, cons, href }: { id: string; line: string; pkg: string; fix: string; sev: string; sevTone: string; hits: RingHit[]; cons: RingCons[]; href: (focus: string) => string } = $props();
  const W = 1100, H = 690, cx = 550, cy = 345, NX = 340, NY = 212, nh = 62;
  // a revision's place on the ring, worst first: its status as the server ranks it (pkg/facts States affected.status, RC06)
  const wo = { production: 0, running: 1, none: 2 };
  const WHERE = { production: 'In production', running: 'Running', none: 'Published, not deployed' };
  const grp = (h: RingHit) => (h.st === 'notAffected' ? 'Not affected (VEX)' : h.st === 'unknown' ? `Unknown: ${h.why}` : WHERE[h.where]);
  // the server's (pkg/facts States affected.status, affected.where, RC06): unknown is unknown, VEX draws plain, else by where it runs
  const tone = (h: RingHit) => (is('affected.status', h.st, 'unknown') ? 'unknown' : is('affected.status', h.st, 'vex') ? 'none' : toneOf('affected.where', h.where));
  const nm = (h: RingHit) => (h.st === 'unknown' ? h.svc : `${h.svc} ${h.rev}`);
  const f1 = (x: number) => x.toFixed(1);
  const sans = () => (typeof document === 'undefined' ? '' : getComputedStyle(document.documentElement).getPropertyValue('--font-sans').trim()) || 'system-ui';
  const tw = (t: string, font: string) => measure.width(t, font);
  const R = $derived(hits.slice().sort((x, y) => rankOf('affected.status', x.st) - rankOf('affected.status', y.st) || wo[x.where] - wo[y.where]));
  const step = $derived((2 * Math.PI) / Math.max(1, R.length)); // the angle between two revisions on the ring
  const ang = $derived(R.map((_, i) => -Math.PI / 2 + i * step));
  const P = (t: number, rx: number, ry: number): [number, number] => [cx + Math.cos(t) * rx, cy + Math.sin(t) * ry];
  const nw = $derived(Math.min(260, Math.max(196, Math.ceil(Math.max(0, ...R.map((h) => tw((glyphOf(tone(h)) ? glyphOf(tone(h)) + ' ' : '') + nm(h), `600 13px ${sans()}`)))) + 30)));
  const l2 = (h: RingHit) => (h.st === 'unknown' ? `${h.why}: Unknown, never safe` : `${h.ver}${h.st === 'notAffected' ? ' · VEX not affected' : h.exc ? ' · covered by an exception' : ''}`);
  const l3 = (h: RingHit) => `${h.where === 'none' ? 'not deployed' : h.on} · ${h.owner}`;
  // the reach: who calls each revision, as dots on the outer ring around it (one row up to 16, then two)
  const blast = $derived(R.map((h, i) => {
    // ponytail: at most two rows (32 dots) per revision fit the ring; the focus diagram below lists every consumer
    const L = cons.filter((x) => x.via === h.svc).slice(0, 32); if (!L.length) return null;
    const rows = L.length > 16 ? 2 : 1; const per = Math.ceil(L.length / rows); const span = Math.min(step * 0.85, 0.09 * per); const [hx, hy] = P(ang[i], NX, NY);
    const dots = L.map((x, k) => { const row = Math.floor(k / per), col = k % per; const t = ang[i] + (per > 1 ? -span / 2 + (col * span) / (per - 1) : 0); const [dx, dy] = P(t, 455 + row * 22, 285 + row * 16); return { x, hx, hy, dx, dy }; });
    return { h, dots };
  }).filter((b) => b != null));
  // a band per place the revisions run (Common region), its name on the band where it crosses no line and no box
  const bands = $derived.by(() => {
    const G2: { g: string; from: number; to: number; tone: string }[] = []; R.forEach((h, i) => { const g = grp(h); const last = G2[G2.length - 1]; if (last && last.g === g) last.to = i; else G2.push({ g, from: i, to: i, tone: tone(h) }); });
    const segs = R.map((_, i) => [cx, cy, ...P(ang[i], NX, NY)]); const taken = R.map((_, i) => { const [x, y] = P(ang[i], NX, NY); return [x - nw / 2, y - nh / 2, x + nw / 2, y + nh / 2]; }).concat([[cx - 100, cy - 54, cx + 100, cy + 54]]);
    const hitSeg = (b: number[], [ax, ay, bx, by]: number[]) => { const inB = (x: number, y: number) => x >= b[0] && x <= b[2] && y >= b[1] && y <= b[3]; if (inB(ax, ay) || inB(bx, by)) return true; const X = (p: number[], q: number[], r2: number[], t: number[]) => { const d = (q[0] - p[0]) * (t[1] - r2[1]) - (q[1] - p[1]) * (t[0] - r2[0]); if (!d) return false; const u = ((r2[0] - p[0]) * (t[1] - r2[1]) - (r2[1] - p[1]) * (t[0] - r2[0])) / d, v = ((r2[0] - p[0]) * (q[1] - p[1]) - (r2[1] - p[1]) * (q[0] - p[0])) / d; return u >= 0 && u <= 1 && v >= 0 && v <= 1; };
      const c = [[b[0], b[1]], [b[2], b[1]], [b[2], b[3]], [b[0], b[3]]]; return c.some((p, k) => X([ax, ay], [bx, by], p, c[(k + 1) % 4])); };
    const clear = (b: number[]) => !segs.some((g) => hitSeg(b, g)) && !taken.some((t) => b[0] < t[2] && b[2] > t[0] && b[1] < t[3] && b[3] > t[1]);
    return G2.map((g) => { const t0 = ang[g.from] - step * 0.4, t1 = ang[g.to] + step * 0.4; const rx = 215, ry = 142; const [x0, y0] = P(t0, rx, ry), [x1, y1] = P(t1, rx, ry);
      const w = tw(g.g.toUpperCase(), `600 10px ${sans()}`) + g.g.length * 0.6 + 8; let at: { lx: number; ly: number; an: string; b: number[] | null } | null = null;
      for (const fr of [0.5, 0.38, 0.62, 0.26, 0.74, 0.14, 0.86]) { for (const k of [1, 1.12, 0.88, 1.24]) { const t = t0 + (t1 - t0) * fr; const [lx, ly] = P(t, rx * k, ry * k);
          for (const an of ['middle', 'start', 'end']) { const bx = an === 'middle' ? lx - w / 2 : an === 'start' ? lx : lx - w; const b = [bx - 3, ly - 6, bx + w + 3, ly + 8]; if (clear(b)) { at = { lx, ly, an, b }; break; } } if (at) break; } if (at) break; }
      if (!at) { const [lx, ly] = P((t0 + t1) / 2, rx, ry); at = { lx, ly, an: 'middle', b: null }; } if (at.b) taken.push(at.b);
      return { d: `M${f1(x0)},${f1(y0)} A${rx},${ry} 0 ${t1 - t0 > Math.PI ? 1 : 0} 1 ${f1(x1)},${f1(y1)}`, tone: g.tone, g: g.g, at };
    });
  });
  const node = (h: RingHit, i: number) => { const [x, y] = P(ang[i], NX, NY); return { x, y, x0: x - nw / 2, y0: y - nh / 2, t: tone(h) }; };
</script>

<div class="vring-w"><svg class="fsvg vring" viewBox="0 0 {W} {H}" role="group" aria-label="{id}: {line}"><defs><pattern id="vr-hatch" width="7" height="7" patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><line x1="0" y1="0" x2="0" y2="7" class="vr-hl"/></pattern></defs>
  {#each blast as b, j (j)}{#each b.dots as d, k (k)}<line x1={f1(d.hx)} y1={f1(d.hy)} x2={f1(d.dx)} y2={f1(d.dy)} class="vr-cl"/><a href={href(`dep:${d.x.name}>${b.h.svc}`)} class="vr-d"><circle cx={f1(d.dx)} cy={f1(d.dy)} r="6" class="vr-dot" fill={toneColor(toneOf('affected.where', b.h.where))}/><title>{d.x.name} ({d.x.owner || 'no owner'}) calls {b.h.svc}</title></a>{/each}{/each}
  {#each bands as g, j (j)}<path d={g.d} class="vr-band" stroke={toneColor(g.tone)}/>{/each}
  {#each R as h, i (i)}{@const p = node(h, i)}<a href={href('edge:' + h.svc)} class="vr-ln"><line x1={cx} y1={cy} x2={f1(p.x)} y2={f1(p.y)} class="vr-l{h.st === 'unknown' ? ' vr-dot2' : h.st === 'notAffected' ? ' vr-dash' : ''}" stroke={toneColor(p.t)}/><line x1={cx} y1={cy} x2={f1(p.x)} y2={f1(p.y)} class="vr-hit"/><title>{h.st === 'unknown' ? `${h.svc}: ${h.why}, Unknown` : `${h.svc} ${h.rev} carries ${h.ver}${h.st === 'notAffected' ? ', not affected (VEX)' : ''}`}</title></a>{/each}
  {#each bands as g, j (j)}<text x={f1(g.at.lx)} y={f1(g.at.ly + 4)} text-anchor={g.at.an as 'middle'} class="fn-t vr-gl halo">{g.g}</text>{/each}
  {#each R as h, i (i)}{@const p = node(h, i)}<a href={href('svc:' + h.svc)} class="fn{h.st === 'notAffected' ? ' fn-mute' : ''}"><rect x={f1(p.x0)} y={f1(p.y0)} width={nw} height={nh} rx="6" class="fn-box" stroke={toneColor(p.t)} stroke-dasharray={p.t === 'unknown' ? '4 3' : undefined}/>{#if p.t === 'unknown'}<rect x={f1(p.x0)} y={f1(p.y0)} width={nw} height={nh} rx="6" fill="url(#vr-hatch)" class="vr-hatch"/>{/if}<text x={f1(p.x0 + 10)} y={f1(p.y0 + 19)} class="fn-l">{glyphOf(p.t) ? glyphOf(p.t) + ' ' : ''}{nm(h)}</text><text x={f1(p.x0 + 10)} y={f1(p.y0 + 36)} class="fn-s">{fitTxt(l2(h), nw - 18, 6.2)}</text><text x={f1(p.x0 + 10)} y={f1(p.y0 + 52)} class="fn-s">{fitTxt(l3(h), nw - 18, 6.2)}</text><title>{grp(h)}: {h.svc} {h.rev} · {l2(h)} · {l3(h)}</title></a>{/each}
  <a href={href('pkg')} class="fc fc-a"><ellipse {cx} {cy} rx="100" ry="54" class="fc-box" stroke={toneColor(sevTone)}/><text x={cx} y={cy - 8} text-anchor="middle" class="fc-l">{fitTxt(pkg, 186, 8.6)}</text>{#if fix}<text x={cx} y={cy + 12} text-anchor="middle" class="fn-s">fixed in {fix}</text>{/if}<rect x={cx - 34} y={cy + 20} width="68" height="18" rx="9" class="vr-sev" stroke={toneColor(sevTone)}/><text x={cx} y={cy + 33} text-anchor="middle" class="vr-sevt" style="fill:{toneColor(sevTone)}">{sev}</text><title>{id}: {pkg}, {sev}{fix ? `, fixed in ${fix}` : ''}</title></a>
</svg><p class="visually-hidden">{pkg}. {R.map((h) => `${grp(h)}: ${h.svc} ${h.rev}, owner ${h.owner}`).join('; ')}.</p></div>
