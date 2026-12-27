<script lang="ts">
  import { teamOwnerKey } from '../../../lib/team.ts';
  // viewPerson: the teams a person belongs to and what they decided lately, from the owner policy, the IdP
  // group mapping and the contracts that name them.
  import { ROLE_SAID } from '../../data/shell/identity.ts';
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus from '../../kit/Focus.svelte';
  import Avatar from './Avatar.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import { plural, detailHref, asOfText } from '../../kit/kit.ts';
  import type { PersonModel } from '../../data/shell/entity.ts';
  import { appHref } from '../../router.ts';
  let { m }: { m: PersonModel } = $props();
  const teams = $derived(m.ans.teams ?? []);
  // a decision's verb in words, never the raw enum (accept-unknown)
  const VERB: Record<string, string> = { approve: 'approved', reject: 'rejected', 'accept-unknown': 'accepted an unknown verdict', hold: 'held', cancel: 'withdrew', withdraw: 'withdrew', undo: 'undid', promote: 'promoted', publish: 'published', confirm: 'confirmed', decide: 'decided' };
  // a role in words, never its key (flow audit M6: "dri")
  const ROLE: Record<string, string> = ROLE_SAID; // the one role word set (identity.ts, R4-23)
  const role = (r?: string) => ROLE[r ?? ''] ?? (r ?? '').replace(/[-_]/g, ' ');
  const verb = (k?: string) => VERB[k ?? ''] ?? (k ?? '').replace(/-/g, ' ');
  // the identity only where it says more than the id
  const ident = $derived(m.ans.identity && m.ans.identity !== m.id ? m.ans.identity : '');
  const acts = $derived((m.ans.decisions ?? []).map((d) => ({ what: verb(d.kind), subject: d.subject?.label ?? d.stage ?? '', at: d.at, stage: d.stage, href: appHref(d.subject?.href) })));
  const spec = $derived({
    center: { label: m.id, sub: ident, tone: 'accent' },
    lt: 'Member of',
    left: teams.slice(0, 7).map((t) => ({ label: t.label, sub: `${role(t.role)} · ${t.provenance}`, tone: m.probs?.[t.ownerKey]?.sev ?? 'none', pk: m.probs?.[t.ownerKey]?.pk, ent: teamOwnerKey(t.label), href: detailHref('team', t.label), edge: { label: role(t.role) } })),
    // with no decision lately the right side is not drawn: an empty side once read as a "?" (flow audit M6)
    ...(acts.length ? { rt: 'Recent decisions', right: acts.map((a) => ({ label: a.subject || a.what, sub: `${a.what} · ${asOfText(a.at)}`, tone: 'none', href: a.href ?? undefined, edge: { label: a.what } })) } : {}),
  });
</script>

<Crumb parts={[[m.id]]} />
<PageHeader title={m.id} asOf={m.ans.meta?.asOf} code={m.code} verdict={teams.length ? `Member of ${teams.map((t) => t.label).slice(0, 3).join(', ')}${teams.length > 3 ? ' and more teams' : ''}.` : 'Pacto reads no team that names this person.'}>{#snippet lead()}<Avatar id={m.id} big />{/snippet}{#snippet sub()}{ident}{/snippet}</PageHeader>
<Fig question="Which teams does {m.id} belong to, and what did they decide lately?" answer="{teams.length ? `Teams ${teams.map((t) => t.label).slice(0, 3).join(', ')}${teams.length > 3 ? ' and more' : ''}` : 'Pacto reads no team for them'}; roles come from the owner policy, the identity provider's groups and the contracts that name them.{acts.length ? '' : ' Pacto records no decision of theirs lately.'}"><Focus {spec} /></Fig>
{#if acts.length}<div class="cards">{#each acts as a, i (i)}{#snippet body()}<h3>{a.subject || a.what}</h3><p>{a.what}{a.stage ? ` · ${a.stage}` : ''}</p><p class="more">{asOfText(a.at)} · signed record</p>{/snippet}{#if a.href}<a class="dcard" href={a.href}>{@render body()}</a>{:else}<div class="dcard">{@render body()}</div>{/if}{/each}</div>{/if}
