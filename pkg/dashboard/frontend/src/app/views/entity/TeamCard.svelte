<script lang="ts">
  import { rowText } from '../../data/factRows.ts';
  import FactList from '../../kit/FactList.svelte';
  import FactFig from '../../kit/FactFig.svelte';
  import { fact } from '../../data/facts.registry.ts';
  // teamCard (#600 M16 phase 11): who is on the team, who leads it and the team's one contact line ('Chat: #payments',
  // label and value apart). A member's role reads in words; where the membership comes from is the tooltip, never a badge.
  import { personHref, ROLE_SAID } from '../../data/shell/identity.ts';
  import Avatar from './Avatar.svelte';
  import { session } from '../../../lib/session.svelte.ts';
  import { contactLine, asOfText } from '../../kit/kit.ts';
  import type { TeamAnswer } from '../../data/shell/types.ts';
  // owner: the team's owner key, the object of its served member count (team.members, pkg/facts)
  let { team, owner, ans }: { team: string; owner: string; ans: TeamAnswer | null } = $props();
  // RC12: the members listed are the served team.members rows (identities), the answer the heading counts; the team read
  // only dresses a row it holds (role, sources, contact)
  const MF = $derived(fact('team.members', { object: owner }));
  const byId = $derived(new Map((ans?.members ?? []).map((x) => [x.identity, x])));
  // RC12: the members listed are a page of the served team.members rows (kit/FactList), dressed by the team read
  const memberOf = (id: string) => byId.get(id);
  const ms = $derived(ans?.members ?? []);
  const VIA: Record<string, string> = { 'contract-dri': 'declared in contracts', 'contract-contact': 'declared in contracts', 'owner-policy': 'owner policy', idp: 'identity provider group', backstage: 'Backstage' };
  const via = (s?: string[] | null) => (s ?? []).map((x) => VIA[x] ?? x).join(', ') || 'unknown';
  // the role in words: the person accountable for the team leads it; a member reads nothing extra
  // the one role word set (identity.ts ROLE_SAID, R4-23); a plain member says no role
  const ROLE: Record<string, string> = Object.fromEntries(Object.entries(ROLE_SAID).filter(([k]) => k !== 'member'));
  const line = $derived(contactLine(ans?.contacts ?? []));
  const asOf = $derived(ms[0]?.asOf ?? '');
  // who reads the page is marked "you" on its own row (unified audit round 1, U43): their user, name or email
  const me = $derived([session.data?.user, session.data?.name].filter((x): x is string => !!x).map((x) => x.replace(/^oidc:/, '').toLowerCase()));
  const isMe = (m: { identity: string; email?: string }) => me.includes(m.identity.toLowerCase()) || (!!m.email && me.includes(m.email.toLowerCase()));
</script>

<section class="card teamcard" aria-labelledby="team-h"><h2 id="team-h">Members <span class="more"><FactFig f={MF} bare /></span></h2>
  {#if ans}<FactList k="team.members" at={{ object: owner }} page="tmp" label="Members of {team}" cls="members2">{#snippet row(r)}{@const id = rowText(r)}{@const m = memberOf(id)}<li class="mrow2"><Avatar {id} />{#if m}<div class="mtext"><div class="mline1"><a class="mname" href={personHref(id)} title="{id}: {via(m.sources)}">{id}</a>{#if isMe(m)}<span class="tag acc" data-you>you</span>{/if}{#if ROLE[m.role]}<span class="more" data-role={m.role}>{ROLE[m.role]}</span>{/if}</div></div><div class="mside">{#if m.email}<a class="icon-btn mailb" href="mailto:{m.email}" aria-label="Email {id}"><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="3" y="5" width="18" height="14" rx="2"/><path d="m3 7 9 6 9-6"/></svg></a>{/if}</div>{:else}<div class="mtext"><div class="mline1"><a class="mname" href={personHref(id)}>{id}</a> <span class="more">open the person for their role and how Pacto knows them</span></div></div>{/if}</li>{/snippet}</FactList>
  <p class="tc-contact" data-contact="1">{#if line}<span class="more">{line.label}:</span> {#if line.href}<a href={line.href} rel={line.href.startsWith('mailto:') ? undefined : 'noopener'}>{line.value}</a>{:else}<span>{line.value}</span>{/if}{:else}<span class="more">Contact:</span> none declared{/if}</p>
  <p class="more">From {[...new Set(ms.flatMap((m) => (m.sources ?? []).map((x) => VIA[x] ?? x)))].join(', ') || 'no source'}{asOf ? ` · as of ${asOfText(asOf)}` : ''}{ans.hidden?.members ? ` · ${ans.hidden.members} more hidden by your permissions` : ''}</p>
  {:else}<p class="calm">Pacto cannot read this team's members yet: membership is unknown.</p>{/if}
</section>
