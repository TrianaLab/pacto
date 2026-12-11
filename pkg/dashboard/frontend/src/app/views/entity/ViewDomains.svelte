<script lang="ts">
  // viewDomains: a dependency map between domains. Each disc is a domain sized by its services, its ring the
  // declared and observed match (no ring when Pacto observes none); lines are calls from one domain into another.
  import PageHeader from '../../PageHeader.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table from '../../kit/Table.svelte';
  import Cli from '../../kit/Cli.svelte';
  import { plural, fmt, compact, detailHref, q } from '../../kit/kit.ts';
  import type { DomainsModel } from '../../data/api/entity.ts';
  let { m }: { m: DomainsModel } = $props();
  const W = 760, H = 640, cx = W / 2, cy = H / 2 + 6, R = 228;
  const st = $derived(m.domains), pairs = $derived(m.links);
  const maxN = $derived(Math.max(1, ...st.map((s) => s.n))), maxP = $derived(Math.max(1, ...pairs.map((p) => p.n)));
  const pos = $derived(new Map(st.map((s, i) => { const a = (i / st.length) * Math.PI * 2 - Math.PI / 2; return [s.name, { x: cx + R * Math.cos(a), y: cy + R * Math.sin(a), a, r: 10 + Math.sqrt(s.n / maxN) * 30 }]; })));
  // the map draws the 60 strongest links; Draw every link draws the rest in place, never a table
  let every = $state(false);
  const edges = $derived(pairs.slice(0, every ? undefined : 60).map((p) => { const A = pos.get(p.a)!, B = pos.get(p.b)!; return { p, A, B, mx: ((A.x + B.x) / 2) * 0.55 + cx * 0.45, my: ((A.y + B.y) / 2) * 0.55 + cy * 0.45 }; }));
  const nodes = $derived(st.map((s) => { const P = pos.get(s.name)!; const c = Math.cos(P.a); return { s, P, lx: cx + (R + P.r + 14) * c, ly: cy + (R + P.r + 14) * Math.sin(P.a), anchor: c > 0.2 ? 'start' : c < -0.2 ? 'end' : 'middle' }; }));
  const bad = $derived(pairs.filter((p) => p.bad).slice(0, 6));
  const hd = 'font:italic 600 var(--text-md) var(--font-display);--fg:var(--c-text)';
</script>

<PageHeader title="Domains" n={plural(st.length, 'domain')} asOf={m.meta.asOf} />
<Fig question="How do the domains depend on each other?" answer="Each disc is a domain sized by its services; the ring is its declared ↔ observed match. Lines are calls from one domain into another, thicker for more dependencies. Red lines carry a breaking change or an out-of-range version and show the count with ✕.{pairs.length > 60 && !every ? ` The ${pairs.length - 60} thinnest links are left out so the map stays legible.` : ''}">
  <svg class="svgfig domap" viewBox="0 0 {W} {H}" role="group" aria-label="Domain dependency map">
    {#each edges as { p, A, B, mx, my } (p.a + '>' + p.b)}<path data-ent={p.aDomain ? 'dom:' + p.a : undefined} d="M{A.x},{A.y} Q{mx},{my} {B.x},{B.y}" fill="none" stroke={p.bad ? 'var(--c-err)' : 'var(--c-edge)'} stroke-opacity="1" stroke-width={(1 + (p.n / maxP) * 7).toFixed(1)}><title>{p.a} calls {p.b}: {p.n} dependencies{p.bad ? `, ${p.bad} breaking or out of range` : ''}</title></path>{#if p.bad > 1}<text x={mx} y={my} text-anchor="middle" font-size="12" style="fill:var(--c-err);font-weight:700">✕{p.bad}</text>{/if}{/each}
    {#each nodes as { s, P, lx, ly, anchor } (s.key)}<a href={s.kind === 'domain' ? detailHref('dom', s.name) : '#/?group=domain'} data-ent={s.kind === 'domain' ? 'dom:' + s.name : undefined}><circle cx={P.x} cy={P.y} r={P.r} fill="var(--c-surface)" stroke="var(--c-text-2)" stroke-width="1.5" />{#if s.match != null}<circle cx={P.x} cy={P.y} r={P.r + 4} fill="none" stroke="var(--c-ok)" stroke-width="3" stroke-dasharray="{(2 * Math.PI * (P.r + 4) * (s.match / 100)).toFixed(1)} 999" transform="rotate(-90 {P.x} {P.y})" opacity=".8" />{/if}<text x={P.x} y={P.y + 4} text-anchor="middle" font-size="12" style="fill:var(--c-text)">{compact(s.n)}</text><text x={lx} y={ly + 4} text-anchor={anchor} font-size="14" style="fill:var(--c-text);font-family:var(--font-display);font-weight:600">{s.name}{s.err ? ` ✕${s.err}` : ''}</text><title>{s.name}: {s.n} services, {s.err ?? 0} errors, {s.warn ?? 0} warnings{s.match == null ? ', match unknown' : `, ${s.match}% declared and observed match`}</title></a>{/each}
  </svg>
  {#snippet aside()}{#if pairs.length > 60}<button type="button" class="linkb" aria-pressed={every} onclick={() => (every = !every)}>{every ? 'Draw the 60 strongest links' : `Draw all ${pairs.length} links`}</button>{/if}<b style={hd}>Links with problems</b>{#each bad as p (p.a + '>' + p.b)}<a class="chipl" href={p.aDomain ? detailHref('dom', p.a) : '#/?group=domain'} data-ent={p.aDomain ? 'dom:' + p.a : undefined}><span class="g g-err">✕</span>{p.a} → {p.b} · {p.bad}</a>{:else}<span class="more">none</span>{/each}<b style="{hd};margin-top:8px">Strongest links</b>{#each pairs.slice(0, 6) as p (p.a + '>' + p.b)}<span class="lk"><span title="{p.a} → {p.b}: {p.n} dependencies">{p.a} → {p.b}</span><span class="bar"><i style="inline-size:{(p.n / maxP) * 100}%"></i></span><span>{p.n}</span></span>{/each}{/snippet}
</Fig>
<Tv n={plural(pairs.length, 'link')}><Table cols={[{ l: 'From', w: '30%', v: (p) => p.a }, { l: 'To', w: '30%', v: (p) => p.b }, { l: 'Dependencies', w: '9rem', num: true, v: (p) => fmt(p.n) }, { l: 'With problems', w: '9rem', num: true, v: (p) => fmt(p.bad) }]} rows={pairs} page={+(q().get('page') ?? '') || 1} label="Domain links" /></Tv>
<Cli s="pacto fleet map --group-by domain" mcp="pacto_fleet_map" />
