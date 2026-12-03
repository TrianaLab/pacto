<script>
  // The Team card (#600 Decision 13, P23): who is on a team and how to reach them, from
  // real sources only. Each member is one fixed row: initials, the name (opening their
  // person page), the role, the email with a copy control and a mail link, the OIDC
  // subject when the owner policy pins one and the source in one word with the details
  // in its mark. Nothing is invented: no member, contact or chip appears without a
  // contract, the owner policy or a signed record naming it. Past twelve members the
  // rest page as small cards. Contacts are the ones the contracts declare, as real links.
  import { fleetPersonUrl } from '../lib/router.ts';
  import { listState } from '../lib/hashQuery.svelte.ts';
  import { formatDate } from '../lib/dateFormat.ts';
  import { formatCount, countOf } from '../lib/format.ts';
  import { joinAnd } from '../lib/answers.ts';
  import { df } from '../lib/serviceCore.ts';
  import Copyable from './Copyable.svelte';
  import ProvenanceMark from './ProvenanceMark.svelte';
  import Pager from './Pager.svelte';

  /** @type {{ team: import('../lib/api.ts').TeamAnswer }} */
  let { team } = $props();

  const T = 'TeamAnswer';
  const ROWS = 12;
  const SOURCE_WORD = { 'contract-dri': 'contract', 'contract-contact': 'contract', 'owner-policy': 'owner policy', record: 'record' };
  const SOURCE_TIP = {
    'contract-dri': 'a contract of the team names them its DRI',
    'contract-contact': 'a contract of the team lists their email as a contact',
    'owner-policy': 'an owner-policy signer rule of the team pins their subject',
    record: 'a signed delivery record of a team service names them',
  };
  const members = $derived(team.members ?? []);
  const rows = $derived(members.slice(0, ROWS));
  const rest = $derived(members.slice(ROWS));
  const restPage = $derived(listState(24, 'tm'));
  const restShown = $derived(rest.slice(restPage.offset, restPage.offset + restPage.limit));
  const label = $derived(team.owner?.label || team.owner?.key || 'this team');

  const role = (m) => (m.role === 'dri' ? 'DRI' : m.provenance === 'observed' ? 'member (from a record)' : 'member');
  const word = (m) => SOURCE_WORD[(m.sources ?? [])[0]] ?? 'record';
  const tip = (m) => `${joinAnd((m.sources ?? []).map((s) => SOURCE_TIP[s] ?? s))}${m.asOf ? `, as of ${formatDate(m.asOf)}` : ''}.`;
  const initials = (id) => (id.replace(/@.*$/, '').match(/[\p{L}\p{N}]/gu) ?? ['?']).slice(0, 2).join('').toUpperCase();
  const host = (iss) => { try { return new URL(iss).host; } catch { return iss; } };

  // Where the membership comes from, in words, and the freshest read.
  const fromWords = $derived.by(() => {
    const kinds = new Set(members.flatMap((m) => (m.sources ?? []).map((s) => SOURCE_WORD[s] ?? s)));
    return joinAnd([...kinds].map((k) => (k === 'contract' ? 'the contracts' : k === 'owner policy' ? 'the owner policy' : 'signed records')));
  });
  const asOf = $derived(members.reduce((a, m) => (m.asOf && m.asOf > a ? m.asOf : a), '') || team.meta?.asOf || '');
  const policyUnread = $derived((team.meta?.limitations ?? []).some((l) => l.code === 'OWNER_POLICY_UNREAD'));

  // A contact is a link only when its value is one: an email, or an https address.
  const contactHref = (c) => (c.type === 'email' || /^[^@\s]+@[^@\s]+$/.test(c.value) ? `mailto:${c.value}` : /^https:\/\//.test(c.value) ? c.value : '');
</script>

<section class="tc" aria-labelledby="tc-h" data-testid="team-card" data-field-ref="{T}:owner">
  <h2 id="tc-h" class="t-section-title">Team</h2>
  {#if rows.length}
    <ul class="tc-rows" aria-label="Members of {label}" data-field={df(T, 'members[].identity', 'members[].role', 'members[].provenance', 'members[].sources', 'members[].asOf', 'members[].email', 'members[].subject', 'members[].issuer')}>
      {#each rows as m (m.identity)}
        <li class="tc-row" data-testid="team-member" data-provenance={m.provenance}>
          <span class="tc-av" aria-hidden="true">{initials(m.identity)}</span>
          <div class="tc-text">
            <div class="tc-line"><a class="tc-name" href={fleetPersonUrl(m.identity)}><bdi>{m.identity}</bdi></a><span class="tc-role t-meta" data-testid="team-role">{role(m)}</span></div>
            {#if m.email}<div class="tc-line"><Copyable value={m.email} label="email" /></div>{/if}
            {#if m.subject}<div class="tc-line t-meta" title={`OIDC subject ${m.subject} at ${m.issuer || 'an unnamed issuer'}`}><bdi>oidc {m.subject}{m.issuer ? ` @ ${host(m.issuer)}` : ''}</bdi></div>{/if}
          </div>
          <div class="tc-side">
            <span class="tc-prov t-meta"><span data-testid="team-provenance">{word(m)}</span><ProvenanceMark label={`Where ${m.identity} comes from`} text={`Named because ${tip(m)}`} /></span>
            {#if m.email}<a class="tc-mail" href="mailto:{m.email}" aria-label="Email {m.identity}">Email</a>{/if}
          </div>
        </li>
      {/each}
    </ul>
    {#if rest.length}
      <ul class="tc-more" aria-label="More members of {label}" data-testid="team-more">
        {#each restShown as m (m.identity)}<li class="tc-mini"><a href={fleetPersonUrl(m.identity)}><bdi>{m.identity}</bdi></a><span class="t-meta">{role(m)} · {word(m)}</span></li>{/each}
      </ul>
      <Pager page={{ total: rest.length, offset: restPage.offset, limit: restPage.limit }} href={restPage.href} noun="members" count={restShown.length} testid="team-more-pager" />
    {/if}
    <p class="t-meta tc-from" data-testid="team-from" data-field-ref="{T}:meta">Membership from {fromWords}{asOf ? ` · as of ${formatDate(asOf)}` : ''}</p>
  {:else}
    <p class="t-body-2" data-field-ref="{T}:meta">No contract, owner-policy rule or signed record you may read names a person on {label}.</p>
  {/if}
  {#if team.hidden?.members || team.hidden?.services}
    <p class="t-meta" data-field={df(T, 'hidden.members', 'hidden.services')}>{countOf(team.hidden.services, 'service')} of this team you may not see{team.hidden.members ? ` name ${countOf(team.hidden.members, 'more person', 'more people')}` : ''}.</p>
  {:else}<span hidden data-field={df(T, 'hidden.members', 'hidden.services')}></span>{/if}

  <h3 class="t-label">Contact</h3>
  {#if team.contacts?.length}
    <ul class="tc-contacts" data-testid="team-contacts" data-field={df(T, 'contacts[].type', 'contacts[].value', 'contacts[].purpose')}>
      {#each team.contacts as c (`${c.type}:${c.value}`)}
        {@const href = contactHref(c)}
        <li><span class="t-meta">{c.type}{c.purpose ? ` · ${c.purpose}` : ''}</span> {#if href}<a {href}><bdi>{c.value}</bdi></a>{:else}<Copyable value={c.value} label={c.type} />{/if}</li>
      {/each}
    </ul>
  {:else}
    <p class="t-body-2" data-field={df(T, 'contacts[].type', 'contacts[].value', 'contacts[].purpose')}>No contract of this team declares a contact.</p>
  {/if}

  <h3 class="t-label">Who may approve what</h3>
  {#if team.approvals?.length}
    <ul class="tc-rules" data-testid="team-approvals" data-field={df(T, 'approvals')}>{#each team.approvals as a, i (i)}<li>{a}</li>{/each}</ul>
  {:else}
    <p class="t-body-2" data-field={df(T, 'approvals')}>{policyUnread ? 'Pacto could not read the owner policy, so who may approve for this team is unknown.' : 'No owner-policy rule names this team.'}</p>
  {/if}
  <p class="visually-hidden">{formatCount(members.length)} members.</p>
</section>

<style>
  .tc { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; padding: var(--sp-4); border: 1px solid var(--c-border); border-radius: var(--radius-md); background: var(--c-surface); }
  .tc h2, .tc h3 { margin: 0; }
  .tc h3 { margin-block-start: var(--sp-2); }
  .tc-rows, .tc-more, .tc-contacts, .tc-rules { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .tc-row { display: grid; grid-template-columns: max-content minmax(0, 1fr) max-content; align-items: start; gap: var(--sp-2) var(--sp-3); }
  .tc-av { display: inline-flex; align-items: center; justify-content: center; inline-size: var(--touch-min); block-size: var(--touch-min); border-radius: var(--radius-pill); background: var(--c-accent-bg); color: var(--c-accent); font: var(--role-label-font); }
  .tc-text { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; }
  .tc-line { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-1) var(--sp-2); min-inline-size: 0; overflow-wrap: anywhere; }
  .tc-name { overflow-wrap: anywhere; }
  .tc-side { display: flex; flex-direction: column; align-items: end; gap: var(--sp-1); }
  .tc-prov { display: inline-flex; align-items: center; gap: var(--sp-1); }
  .tc-mail { display: inline-flex; align-items: center; min-block-size: var(--touch-min); }
  .tc-more { flex-direction: row; flex-wrap: wrap; }
  .tc-mini { display: flex; flex-direction: column; flex: 1 1 12rem; min-inline-size: 0; padding: var(--sp-2) var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-sm); overflow-wrap: anywhere; }
  .tc-from { margin: 0; }
  .tc-contacts li { display: flex; flex-wrap: wrap; gap: var(--sp-2); align-items: baseline; overflow-wrap: anywhere; }
  .tc-rules li { overflow-wrap: anywhere; }
</style>
