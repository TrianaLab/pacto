<script lang="ts">
  // The mockup's teamCard: who is on the team and where each membership comes from, how to reach it and who may approve
  // what. Members, contacts and approval rights come from fleet-team; a provenance word carries its source in the tooltip.
  import Avatar from './Avatar.svelte';
  import Copyable from '../../kit/Copyable.svelte';
  import ContactLinks from '../../kit/ContactLinks.svelte';
  import { contactLink, asOfText } from '../../kit/kit.ts';
  import type { TeamAnswer } from '../../../lib/api.ts';
  let { team, ans }: { team: string; ans: TeamAnswer | null } = $props();
  const ms = $derived(ans?.members ?? []);
  const VIA: Record<string, string> = { 'contract-dri': 'declared in contracts', 'contract-contact': 'declared in contracts', 'owner-policy': 'owner policy', idp: 'IdP group mapping', backstage: 'Backstage' };
  const via = (s?: string[] | null) => (s ?? []).map((x) => VIA[x] ?? x).join(', ') || 'unknown';
  const approvers = $derived(ms.filter((m) => m.role !== 'member'));
  const asOf = $derived(ms[0]?.asOf ?? '');
</script>

<section class="card teamcard" aria-labelledby="team-h"><h2 id="team-h">Team</h2>
  {#if ans}<ul class="members2" aria-label="Members of {team}">{#each ms as m (m.identity)}<li class="mrow2"><Avatar id={m.identity} /><div class="mtext"><div class="mline1"><a class="mname" href="#/people/{encodeURIComponent(m.identity)}" title={m.identity}>{m.identity}</a><span class="role r-{m.role}">{m.role}</span></div>{#if m.email}<div class="mline2"><Copyable full={m.email} /></div>{/if}{#if m.subject}<div class="mline3" title="oidc sub {m.subject} @ {m.issuer}">oidc {m.subject}{m.issuer ? ` @ ${m.issuer.replace(/^https?:\/\//, '')}` : ''}</div>{/if}</div><div class="mside"><span class="provw" title="{m.provenance}: {via(m.sources)}">{via(m.sources)}</span>{#if m.email}<a class="icon-btn mailb" href="mailto:{m.email}" aria-label="Email {m.identity}"><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="3" y="5" width="18" height="14" rx="2"/><path d="m3 7 9 6 9-6"/></svg></a>{/if}</div></li>{/each}</ul>
  <p class="more">Membership from {[...new Set(ms.flatMap((m) => (m.sources ?? []).map((x) => VIA[x] ?? x)))].join(', ') || 'no source'}{asOf ? ` · as of ${asOfText(asOf)}` : ''}{ans.hidden?.members ? ` · ${ans.hidden.members} more hidden by your permissions` : ''}</p>
  <h3>Contact</h3><div class="chips"><ContactLinks links={(ans.contacts ?? []).map(contactLink)} /></div>
  <h3>Who may approve what</h3><ul class="rows"><li><span class="t1">Default approvers</span><span class="s">{#if approvers.length}{#each approvers as m, i (m.identity)}{i ? ', ' : ''}<a href="#/people/{encodeURIComponent(m.identity)}">{m.identity}</a>{/each}{:else}none declared{/if}</span></li>{#each ans.approvals ?? [] as a, i (i)}<li><span class="t1">Owner policy</span><span class="s">{a}</span></li>{/each}</ul>
  {:else}<p class="calm">Pacto cannot read this team's members yet: membership is unknown.</p>{/if}
</section>
