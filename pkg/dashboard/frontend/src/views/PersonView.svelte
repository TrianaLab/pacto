<script>
  import { keepEqual } from '../lib/keepEqual.ts';
  import { untrack } from 'svelte';
  import { api } from '../lib/api.ts';
  import { fleetTeamsUrl, fleetEntityUrl, deliveryStageUrl, hashForHref } from '../lib/router.ts';
  import { hashParam, hashHref } from '../lib/hashQuery.svelte.ts';
  import { formatDate } from '../lib/dateFormat.ts';
  import { formatCount, countOf } from '../lib/format.ts';
  import { joinAnd } from '../lib/answers.ts';
  import { df } from '../lib/serviceCore.ts';
  import ListPage from '../components/ListPage.svelte';
  import FocusFigure from '../components/figure/FocusFigure.svelte';
  import CardList from '../components/CardList.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import CodeDrawer from '../components/CodeDrawer.svelte';

  // The person page (#600 P23, #/fleet/people/<id>): which teams a person belongs to,
  // from the same real sources as the Team card (contracts, owner policy, signed
  // records), and the changes they made or decided on, newest first, each opening its
  // signed record. The decisions page on the server by cursor; the cursor is in the URL.
  let { id = '', refreshTick = 0 } = $props();
  const P = 'PersonAnswer';
  const SOURCE_WORD = { 'contract-dri': 'contract DRI', 'contract-contact': 'contract contact', 'owner-policy': 'owner policy', record: 'signed record' };

  const cursor = $derived(hashParam('cursor'));
  let data = $state(null);
  let error = $state(null);
  $effect(() => {
    void refreshTick;
    const ask = `${id}@@${cursor}`;
    untrack(() => { error = null; });
    api.fleetPerson(id, cursor).then((r) => { if (ask === `${id}@@${cursor}`) data = keepEqual(data, r); }, (e) => { if (ask === `${id}@@${cursor}`) error = e; });
  });

  const teams = $derived(data?.teams ?? []);
  const decisions = $derived(data?.decisions ?? []);
  const initials = $derived((id.replace(/@.*$/, '').match(/[\p{L}\p{N}]/gu) ?? ['?']).slice(0, 2).join('').toUpperCase());
  const isEmail = $derived(/^[^@\s]+@[^@\s]+$/.test(id));
  const role = (t) => `${t.role === 'dri' ? 'DRI' : t.provenance === 'observed' ? 'member (from a record)' : 'member'} · ${joinAnd((t.sources ?? []).map((s) => SOURCE_WORD[s] ?? s))}`;
  const recordHref = (dc) => {
    const [ns, ...rest] = (dc.stage || '').split('/');
    return rest.length ? `${deliveryStageUrl(ns, rest.join('/'))}?record=${encodeURIComponent(dc.record)}` : '';
  };
  const what = (dc) => `${dc.kind} · ${dc.subject?.label || dc.subject?.key || 'a service'}`;
  const summary = $derived(data
    ? `${teams.length ? `${id} belongs to ${countOf(teams.length, 'team')}` : `No contract, owner-policy rule or signed record you may read puts ${id} on a team`}; ${data.total ? `${countOf(data.total, 'signed change')} you may read name them, newest first` : 'no signed record you may read names them'}.`
    : '');
  const FIG_KEY = [{ label: 'Member of a team, or a change the person made or decided on', line: 'obs' }];
</script>

<ListPage view="fleet-person" title={id} asOf={data?.meta?.asOf} eyebrow="Person" trail={[{ label: 'Teams', href: fleetTeamsUrl() }, { label: id }]}>
  {#snippet headline()}
    <p class="pv-id" data-testid="person-identity" data-field={df(P, 'identity')} data-field-ref="{P}:meta">
      <span class="pv-av" aria-hidden="true">{initials}</span>
      <span class="t-body-2">{isEmail ? `Email ${id}` : `Login or OIDC subject ${id}`}{data?.meta?.completeness && data.meta.completeness !== 'complete' ? ` · what Pacto read is ${data.meta.completeness}, so a missing team or decision is unknown` : ''}</span>
    </p>
  {/snippet}

  <!-- No declaration behind a person: the drawer says so (#600 P37c, one header action row). -->
  {#snippet tools()}<CodeDrawer title={id} />{/snippet}

  {#snippet figure()}
    {#if data}
      <div data-landmark="teams-belong-they" data-testid="person-figure" data-field={df(P, 'teams[].label', 'teams[].ownerKey', 'teams[].provenance', 'teams[].role', 'teams[].sources')}>
        <FocusFigure id="person" question={`Which teams does ${id} belong to, and what did they decide lately?`} {summary} key={FIG_KEY}
          center={{ label: id, sub: isEmail ? 'email' : 'identity', tone: 'accent' }}
          left={{ title: 'Member of', total: teams.length, nodes: teams.slice(0, 4).map((t) => ({ label: t.label || t.ownerKey, sub: role(t), tone: t.provenance === 'observed' ? 'unknown' : 'neutral', href: fleetEntityUrl('owner', t.ownerKey), edge: { label: t.role === 'dri' ? 'DRI' : 'member' } })) }}
          right={{ title: 'Recent decisions', total: data.total, nodes: decisions.slice(0, 3).map((dc) => ({ label: dc.subject?.label || dc.subject?.key || dc.stage, sub: `${dc.kind} · ${formatDate(dc.at)}`, tone: 'ok', href: recordHref(dc), edge: { label: dc.kind } })) }} />
      </div>
    {/if}
  {/snippet}

  {#snippet folds()}
    {#if error && !data}
      <EmptyState error title="Couldn’t read this person" message={error.message || 'The dashboard API did not answer.'} />
    {:else if !data}
      <EmptyState loading />
    {:else}
      <section class="pv-sec" aria-labelledby="pv-dec-h" data-testid="person-decisions" data-field={df(P, 'decisions[].at', 'decisions[].kind', 'decisions[].record', 'decisions[].stage', 'decisions[].subject', 'total', 'nextCursor')}>
        <h2 id="pv-dec-h" class="t-section-title">Decisions and changes <span class="t-meta" data-nofilter>{formatCount(data.total ?? decisions.length)}</span></h2>
        <CardList items={decisions} key={(dc) => `${dc.stage}/${dc.record}/${dc.kind}`} label={`Signed changes ${id} made or decided on`} noun="decisions" testid="person-decision-list"
          empty="No signed delivery record you may read names this person.">
          {#snippet card(dc)}
            {@const href = recordHref(dc)}
            {#if href}<a class="pv-dec" {href}><bdi>{what(dc)}</bdi></a>{:else}<bdi class="pv-dec">{what(dc)}</bdi>{/if}
            <span class="t-meta">{formatDate(dc.at)} · <bdi>{dc.stage}</bdi> · signed record <bdi>{dc.record}</bdi></span>
            {#if dc.subject?.href}<a class="t-meta" href={hashForHref(dc.subject.href)}>Open <bdi>{dc.subject.label || dc.subject.key}</bdi></a>{/if}
          {/snippet}
        </CardList>
        <p class="pv-pages">
          {#if cursor}<a href={hashHref({ cursor: null })}>Newest decisions</a>{/if}
          {#if data.nextCursor}<a href={hashHref({ cursor: data.nextCursor })} data-testid="person-older">Older decisions</a>{/if}
        </p>
      </section>
    {/if}
  {/snippet}
</ListPage>

<style>
  .pv-id { margin: 0; display: flex; align-items: center; gap: var(--sp-3); flex-wrap: wrap; overflow-wrap: anywhere; }
  .pv-av { display: inline-flex; align-items: center; justify-content: center; inline-size: var(--touch-min); block-size: var(--touch-min); border-radius: var(--radius-pill); background: var(--c-accent-bg); color: var(--c-accent); font: var(--role-label-font); }
  .pv-sec { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .pv-sec h2 { margin: 0; }
  .pv-dec { overflow-wrap: anywhere; }
  .pv-pages { margin: 0; display: flex; gap: var(--sp-3); flex-wrap: wrap; }
  .pv-pages a { display: inline-flex; align-items: center; min-block-size: var(--touch-min); }
</style>
