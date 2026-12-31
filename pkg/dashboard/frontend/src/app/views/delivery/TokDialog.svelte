<script lang="ts">
  import Act from '../../kit/Act.svelte';
  // tokDialog(): one change, the ladder it follows, why it is where it is, its facts and, when it waits for
  // you, your actions.
  import LadLine from './LadLine.svelte';
  import Acts from '../../kit/Acts.svelte';
  import { objRef, teamRef } from '../../kit/acting.ts';
  import WhyLink from '../../kit/WhyLink.svelte';
  import { tokMark, type MapX } from './delivery.ts';
  import type { NeedsYou, Tok } from '../../data/api/delivery.ts';
  import { fact } from '../../data/facts.registry.ts';
  import { asksPersonOfRow, stepFoundOfRow, rowText } from '../../data/factRows.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import FactList from '../../kit/FactList.svelte';
  let { X, t, needs }: { X: MapX; t: Tok; needs: NeedsYou[] } = $props();
  const lad = $derived(X.ladders.find((l) => l.id === t.lad));
  const n = $derived(needs.find((x) => x.key === t.key));
  const g = $derived(tokMark(t.st));
  // how far it goes on its own along its ladder: R17-03, each step's served evaluation (no person gate on that Stage), the
  // one record the Stage page, the decision and the chip read, counted from the start until a step asks a person or is
  // not read; and the next step up to ask for
  const names = $derived(lad?.path ?? []);
  const LF = $derived(fact('ladders', { service: t.svc }));
  // a step whose evaluation is not read (still loading, failed or not found) is undefined: the count stops there and the
  // dialog says Pacto cannot tell past it, never that a person approves it
  const onItsOwn = (env: string): boolean | undefined => {
    const f = fact('step.evaluation', { object: `${t.svc}/${env}` });
    if (f.state !== 'known') return undefined;
    const r = f.rows[0];
    return r && stepFoundOfRow(r) ? !asksPersonOfRow(r) : undefined;
  };
  const reach = $derived(((i) => { while (i + 1 < names.length && onItsOwn(names[i + 1]) === true) i++; return i; })(-1));
  const unread = $derived(reach + 1 < names.length && onItsOwn(names[reach + 1]) === undefined ? names[reach + 1] : undefined);
  // the environment it moves into: its Stage page there
  const env = $derived(X.rungs[t.k]?.id ?? '');
</script>

<h2 tabindex="-1">{t.svc} <span class="more">{t.ver}</span></h2>{#if lad}<LadLine {lad} />{/if}<p class="lm-st"><span class="g g-{g[0]}" aria-hidden="true">{g[1]}</span> {t.why}</p>{#if t.pv.length}<dl class="kvg">{#each t.pv as [a, b] (a)}<dt>{a}</dt><dd>{b}</dd>{/each}</dl>{/if}<!-- R17-03 (rule 7): the ladders this service follows, the one served set its page and Stage page draw too -->
<div class="more" data-tok-lads>Follows <FactFig f={LF} />{#if LF.state === 'known' && LF.total}: <FactList k="ladders" at={{ service: t.svc }} page="tlp" label="the ladders {t.svc} follows" tag="div">{#snippet list(rs)}<span data-state-of="ladders:{t.svc}" data-state-word={rs.map(rowText).sort().join(', ')}>{rs.map(rowText).join(', ')}</span>{/snippet}</FactList>{/if}</div>
{#if lad}<h3 class="h4">Promotes automatically</h3><p class="more" data-auto-reach>{reach >= 0 ? `A change that passes every gate moves without a person up to ${names[reach]}.` : unread ? '' : 'A person approves every step of this ladder.'}{unread ? `${reach >= 0 ? ' ' : ''}Pacto cannot tell yet whether ${unread} asks a person.` : ''}</p><span class="au-t" role="img" aria-label={reach >= 0 ? `promotes automatically up to ${names[reach]}${unread ? `, unknown past it` : ''}` : unread ? 'how far it promotes automatically is unknown' : 'promotes automatically nowhere'}>{#each names as nm, i (nm)}<i class={i <= reach ? 'on' : 'p'}>{i <= reach ? '✓' : nm === unread ? '?' : '◌'} {nm}</i>{/each}</span>{/if}{#if lad && t.stops?.length}<h3 class="h4">What keeps it from promoting further on its own</h3><ul class="more" data-step-stops>{#each t.stops as x (x.key)}<li>{x.text}</li>{/each}</ul>{/if}{#if n || lad}<div class="actions">{#if n?.href}<Act action={{ act: 'approve:' + n.key, ref: teamRef(n.owner) ?? objRef('service', t.svc) }} class="btn primary" href={n.href} data-tok-decide>Decide on its page</Act>{/if}{#if n?.acts.length}<Acts acts={n.acts} ref={teamRef(n.owner) ?? objRef('service', t.svc)} />{/if}{#if lad}{#if t.step}<Act action={{ act: t.step.id, ref: objRef('service', t.svc) }} class="btn">{t.step.label}</Act><span class="more" data-step-why>Asks the Stage's owners; nothing changes until they approve.</span>{:else if t.st !== 'waiting' && !t.stops?.length && reach >= names.length - 1}<span class="more">As far as it goes.</span>{/if}{/if}</div>{/if}<div class="actions">{#if t.drill}<WhyLink pk={t.drill} sm={false} />{/if}<a class="btn" href={t.href}>Open {t.svc} {t.ver}</a>{#if env}<a class="btn" href="#/stages/{encodeURIComponent(t.svc)}/{encodeURIComponent(env)}">Open the Stage {t.svc} → {env}</a>{/if}<button type="button" class="btn" data-dclose="1">Close</button></div>
