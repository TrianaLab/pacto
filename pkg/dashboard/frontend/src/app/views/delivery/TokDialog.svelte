<script lang="ts">
  // tokDialog(): one change, the ladder it follows, why it is where it is, its facts and, when it waits for
  // you, your actions.
  import LadLine from './LadLine.svelte';
  import { TKG, type MapX } from './delivery.ts';
  import { withQ, pathOf } from '../../kit/kit.ts';
  import type { NeedsYou, Tok } from '../../data/api/delivery.ts';
  let { X, t, needs }: { X: MapX; t: Tok; needs: NeedsYou[] } = $props();
  const lad = $derived(X.ladders.find((l) => l.id === t.lad));
  const n = $derived(needs.find((x) => x.key === t.key));
  const g = $derived(TKG[t.st] || ['warn', '▲']);
  // how far it goes on its own along its ladder, and the next step up to ask for
  const names = $derived(lad?.path ?? []);
  // the environment it moves into: its Stage page there
  const env = $derived(X.rungs[t.k]?.id ?? '');
</script>

<h2 tabindex="-1">{t.svc} <span class="more">{t.ver}</span></h2>{#if lad}<LadLine {lad} />{/if}<p class="lm-st"><span class="g g-{g[0]}" aria-hidden="true">{g[1]}</span> {t.why}</p>{#if t.pv.length}<dl class="kvg">{#each t.pv as [a, b] (a)}<dt>{a}</dt><dd>{b}</dd>{/each}</dl>{/if}{#if lad}<h3 class="h4">On its own</h3><span class="au-t" role="img" aria-label={t.reach >= 0 ? `goes on its own up to ${names[t.reach]}` : 'goes nowhere on its own'}>{#each names as nm, i (nm)}<i class={i <= t.reach ? 'on' : 'p'}>{i <= t.reach ? '✓' : '◌'} {nm}</i>{/each}</span>{/if}{#if n || lad}<div class="actions">{#each n?.acts ?? [] as [a, l], k (a)}<button type="button" class="btn{k === 0 ? ' primary' : ''}" data-act={a}>{l}</button>{/each}{#if lad}{#if t.step}<button type="button" class="btn" data-act={t.step.id}>{t.step.label}</button>{:else if t.st !== 'waiting' && t.reach >= names.length - 1}<span class="more">As far as it goes.</span>{/if}{/if}</div>{/if}<div class="actions">{#if t.drill}<a class="btn" href={withQ(pathOf(), { drill: t.drill, dp: '' })}>Explain cause</a>{/if}<a class="btn" href={t.href}>Open {t.svc} {t.ver}</a>{#if env}<a class="btn" href="#/stages/{encodeURIComponent(t.svc)}/{encodeURIComponent(env)}">Open the Stage {t.svc} → {env}</a>{/if}<button type="button" class="btn" data-dclose="1">Close</button></div>
