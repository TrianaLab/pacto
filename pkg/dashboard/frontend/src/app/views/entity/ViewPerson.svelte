<script lang="ts">
  // The mockup's viewPerson: the teams a person belongs to and what they decided lately, from the owner policy, the IdP
  // group mapping and the contracts that name them.
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus from '../../kit/Focus.svelte';
  import Avatar from './Avatar.svelte';
  import CodeBtn from '../../kit/CodeBtn.svelte';
  import AsOf from '../../kit/AsOf.svelte';
  import { plural, detailHref, asOfText } from '../../kit/kit.ts';
  import type { PersonModel } from '../../data/api/entity.ts';
  let { m }: { m: PersonModel } = $props();
  const teams = $derived(m.ans.teams ?? []);
  // a decision's verb in words, never the raw enum (accept-unknown)
  const VERB: Record<string, string> = { approve: 'approved', reject: 'rejected', 'accept-unknown': 'accepted an unknown verdict', hold: 'held', cancel: 'withdrew', withdraw: 'withdrew', undo: 'undid', promote: 'promoted', publish: 'published', confirm: 'confirmed', decide: 'decided' };
  const verb = (k?: string) => VERB[k ?? ''] ?? (k ?? '').replace(/-/g, ' ');
  // the identity only where it says more than the id
  const ident = $derived(m.ans.identity && m.ans.identity !== m.id ? m.ans.identity : '');
  const acts = $derived((m.ans.decisions ?? []).map((d) => ({ what: verb(d.kind), subject: d.subject?.label ?? d.stage ?? '', at: d.at, stage: d.stage })));
  const spec = $derived({
    center: { label: m.id, sub: ident, tone: 'accent' },
    lt: 'Member of', rt: 'Recent decisions',
    left: teams.slice(0, 7).map((t) => ({ label: t.label, sub: `${t.role} · ${t.provenance}`, tone: m.probs?.[t.ownerKey]?.sev ?? 'none', pk: m.probs?.[t.ownerKey]?.pk, ent: 'team:' + t.label, href: detailHref('team', t.label), edge: { label: t.role } })),
    right: acts.map((a) => ({ label: a.subject || a.what, sub: `${a.what} · ${asOfText(a.at)}`, tone: 'none', edge: { label: a.what } })),
  });
</script>

<Crumb parts={[[m.id]]} />
<div class="ph"><Avatar id={m.id} big /><h1>{m.id}</h1><span class="asof">{ident}<AsOf asOf={m.ans.meta?.asOf} /></span><span class="ph-actions"><CodeBtn code={m.code} /></span></div>
<Fig question="Which teams does {m.id} belong to, and what did they decide lately?" answer="{plural(teams.length, 'team')}; roles come from the owner policy, the IdP group mapping and the contracts that name them."><Focus {spec} /></Fig>
{#if acts.length}<div class="cards">{#each acts as a, i (i)}<div class="dcard"><h3>{a.subject || a.what}</h3><p>{a.what}{a.stage ? ` · ${a.stage}` : ''}</p><p class="more">{asOfText(a.at)} · signed record</p></div>{/each}</div>{/if}
