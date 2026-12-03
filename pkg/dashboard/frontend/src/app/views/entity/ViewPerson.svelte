<script lang="ts">
  // The mockup's viewPerson: the teams a person belongs to and what they decided lately, from the owner policy, the IdP
  // group mapping and the contracts that name them.
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus from '../../kit/Focus.svelte';
  import Avatar from './Avatar.svelte';
  import CodeBtn from './CodeBtn.svelte';
  import AsOf from './AsOf.svelte';
  import { plural, detailHref, asOfText } from '../../kit/kit.ts';
  import type { PersonModel } from '../../data/api/entity.ts';
  let { m }: { m: PersonModel } = $props();
  const teams = $derived(m.ans.teams ?? []);
  const acts = $derived((m.ans.decisions ?? []).map((d) => ({ what: d.kind, subject: d.subject?.label ?? d.stage ?? '', at: d.at, stage: d.stage })));
  const spec = $derived({
    center: { label: m.id, sub: m.ans.identity, tone: 'accent' },
    lt: 'Member of', rt: 'Recent decisions',
    left: teams.slice(0, 7).map((t) => ({ label: t.label, sub: `${t.role} · ${t.provenance}`, tone: 'none', ent: 'team:' + t.label, href: detailHref('team', t.label), edge: { label: t.role } })),
    right: acts.map((a) => ({ label: a.subject || a.what, sub: `${a.what} · ${asOfText(a.at)}`, tone: 'ok', edge: { label: a.what } })),
  });
</script>

<Crumb parts={[[m.id]]} />
<div class="ph"><Avatar id={m.id} big /><h1>{m.id}</h1><span class="asof">{m.ans.identity}<AsOf asOf={m.ans.meta?.asOf} /></span><span class="ph-actions"><CodeBtn code={m.code} /></span></div>
<Fig question="Which teams does {m.id} belong to, and what did they decide lately?" answer="{plural(teams.length, 'team')}; roles come from the owner policy, the IdP group mapping and the contracts that name them."><Focus {spec} /></Fig>
{#if acts.length}<div class="cards">{#each acts as a, i (i)}<div class="dcard"><h3>{a.subject || a.what}</h3><p>{a.what}{a.stage ? ` · ${a.stage}` : ''}</p><p class="more">{asOfText(a.at)} · signed record</p></div>{/each}</div>{/if}
