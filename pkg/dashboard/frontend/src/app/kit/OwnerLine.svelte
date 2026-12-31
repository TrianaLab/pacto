<script lang="ts">
  // The owner line (#600 M16 phase 4): who owns what the page shows and whether who acts may change it, read from the
  // one permission selector once (kit/acting.ts may, the rule canAct reads). An agent reads that agents propose and a person publishes. A person
  // without the right reads that their changes go to the owner (cold test 12 C19: never 'view only' beside a control that
  // proposes) and asks for the change: each ask is planned and kept as a pending draft
  // (POST /api/block/drafts/ask, through kit/propose.ts), which waits in the Review group of a person who may publish it.
  import type { BlockChangeBody } from '../data/shell/types.ts';
  import { propose, proposedSaid } from './propose.ts';
  import { actor } from '../../lib/session.svelte.ts';
  import { may, when } from './acting.ts';
  import WhoCan from './WhoCan.svelte';
  import Act from './Act.svelte';
  import { refusalOf } from '../data/errors.ts';
  import { AGENTS_PROPOSE } from './words.ts';
  import { claimHead, deciderSaid, isTeamClaim, orList } from './kit.ts';
  import MenuButton from './MenuButton.svelte';
  import { teamKey, teamHref } from '../data/shell/identity.ts';
  import { register, wins, drawnWith } from './agentEntry.svelte.ts';

  // change: one change, or a function that plans several at once (Build's unsaved changes bar asks its whole draft)
  export type Ask = { label: string; change: BlockChangeBody | (() => BlockChangeBody[]) };
  // line: false draws only the ask, for a page whose header already shows the owner line (PageHeader owner)
  // claims: the teams that claim it when they disagree (an offering's providers): the line names them and asks them to
  // agree in place of the owner sentence; what: how the sentence names it ('this offering'); of: the object its ask acts
  // on when a page draws several ('the adapter cnpg'), so each ask has its own accessible name
  // sm: the Ask button is the small one of a row of small buttons, else the size of the row it stands in; primary: it is
  // the row's one action; onasked: the host shows what the ask said itself (and may drop its draft), so the line does not
  // decides: why owner decides while claims disagree ('' keeps the contract's reason)
  // drafts: the page offers a control that sends a draft (its asks, or a header DelMenu's ask); without one no draft is promised
  let { owner, asks = [], line = true, claims = [], what = 'it', sm = true, primary = false, onasked, of = '', decides = '', drafts }: { owner: string; drafts?: boolean; asks?: Ask[]; line?: boolean; claims?: string[]; what?: string; sm?: boolean; primary?: boolean; of?: string; decides?: string; onasked?: (said: string, ok: boolean) => void } = $props();
  // the one identity record (data/api/identity.ts, round 3 M6): a team reads one way whatever spelling names it
  const team = $derived(teamKey(owner));
  // the one answer for who acts on what owner owns (R6-01, RC02), in four (RC85): reading (the answer has not landed: it
  // says what Pacto reads, never view-only and never an ask), change, view (view-only: the access request) or ask
  const m = $derived(may({ owner: owner || '\u0000', verb: 'edit', what }));
  const access = $derived(when(m, { loading: 'reading', allowed: 'change', refused: (r) => (r.ask === 'access-request' ? 'view' : 'ask') }));
  // an object nobody owns: whether the person may claim it for their team (a loading answer offers nothing yet)
  const claimable = $derived(when(may({ owner: '', verb: 'own', what }), { loading: false, allowed: true, refused: false }));
  // the ask is a request of the owning team (kit/acting.ts: anyone who may propose asks; view-only people and agents do not)
  const askWant = $derived({ owner: owner || '\u0000', verb: 'request' as const, what });
  let said = $state('');
  let busy = $state(false);
  async function ask(a: Ask, e?: Event) {
    (e?.currentTarget as Element | undefined)?.closest('.ovm')?.removeAttribute('open');
    busy = true;
    let ok = false;
    try {
      const joined = await propose(typeof a.change === 'function' ? a.change() : [a.change]);
      said = joined ? proposedSaid({ team }, joined) : `Asked. It waits in the ${team} team's Review.`; ok = true;
    } catch (err) {
      const r = refusalOf(err);
      said = `Not asked: ${r.message}`;
    } finally { busy = false; }
    if (onasked) { onasked(said, ok); said = ''; }
  }
  // cold test 10 C24: the ask button says what it asks, from the asks themselves ('Ask to retire or delete'), never a
  // general 'Ask for this change' that offers only some changes
  const lc = (t: string) => t[0].toLowerCase() + t.slice(1);
  // R9-30 (RC63): one ask per screen: the same ask on the same owner (the header's and the owning part's) is drawn once,
  // the page header's first (kit/agentEntry's one-per-screen rule, keyed by the ask)
  let askEl = $state<HTMLElement>();
  const askKey = $derived(`ask:${team}:${asks.map((a) => a.label).sort().join('|')}`);
  $effect(() => (askEl && asks.length ? register(askEl, askKey) : undefined));
  const askOn = $derived(!asks.length || wins(askEl));
  // R9-30 (RC63): the owner sentence is said once per screen for a team (the header's), never again by a menu below it
  let lineEl = $state<HTMLElement>();
  $effect(() => (lineEl && line ? register(lineEl, `line:${team}`) : undefined));
  const showLine = $derived(line && claims.length < 2 && wins(lineEl));
  const askSaid = $derived(asks.length === 1 ? `Ask to ${lc(asks[0].label)}` : `Ask to ${orList([...new Set(asks.map((a) => lc(a.label).split(' ')[0]))])}`);
</script>

<!-- R7-15 (RC38): the owner the line names is the team's one page, by its one name (teamKey, teamHref) -->
<span class="ol-mark" bind:this={lineEl} hidden></span>{#snippet tl()}<a href={teamHref(owner)} data-owner-link>{team}</a>{/snippet}
<!-- each sentence is one flex item, so its team links wrap with the words instead of shrinking letter by letter -->
{#if claims.length > 1 && line}<span class="owner-line more" data-owner-conflict={claims.join(' ')}><span>{claimHead(claims, what)} {#each claims as c, i (c)}{i ? (i === claims.length - 1 ? ' and ' : ', ') : ''}{#if isTeamClaim(c)}<a href={teamHref(c)}>{c}</a>{:else}{c}{/if}{/each}. Ask them to agree.{deciderSaid(team, decides || undefined)}</span></span>{/if}
{#if actor().agent}{#if showLine}<span class="owner-line more" data-owner={team}>{AGENTS_PROPOSE}</span>{/if}
{:else if !team && !claims.length}<!-- R12-01: an object no team owns is said so, never "Owned by team ." with an "Ask them" to nobody: a person on a team claims it (person.may own) -->{#if showLine}<span class="owner-line more" data-owner="" data-unowned>No team owns {what} yet{claimable ? ': you can take ownership of it for your team.' : '.'}</span>{/if}
{:else if access === 'reading'}{#if showLine}<span class="owner-line more" data-owner={team} data-reading><span>Owned by team {@render tl()}. {m.why}</span></span>{/if}
{:else if access === 'view'}{#if showLine}<span class="owner-line more" data-owner={team} data-view-only><span>Owned by team {@render tl()}. You have view-only access.</span></span>{/if}{#if asks.length}<WhoCan {owner} />{/if}
{:else if access === 'change'}{#if showLine}<span class="owner-line more" data-owner={team}><span>Owned by team {@render tl()}. You can change it.</span></span>{/if}
{:else}{#if showLine}<span class="owner-line more" data-owner={team}><!-- R17-04 (RC02): the line states the served rule, the same on every page; the way to ask follows it (a draft of the page's changes, else the team's contact), never the page's own controls --><span data-owner-rule>Owned by team {@render tl()}. Only they change it.</span></span>{/if}<span class="ol-ask" bind:this={askEl} hidden={!askOn || undefined}>{#if !askOn}{:else if asks.length === 1}<Act action={askWant} class="btn{primary ? ' primary' : ''}{sm ? ' sm' : ''}" data-ask="1" aria-label={of ? `${asks[0].label} ${of}` : undefined} {busy} title="{asks[0].label}: the {team} team reviews it" onclick={() => ask(asks[0])}>{askSaid}</Act>{:else if asks.length}<MenuButton label={askSaid} aria={of ? `${askSaid} ${of}` : undefined} btn="sm" data={{ 'data-ask': '1' }}>{#each asks as a (a.label)}<Act action={askWant} class="ovm-i ovm-ask" {busy} onclick={(e) => ask(a, e)}>Ask to {lc(a.label)}</Act>{/each}</MenuButton>{:else}<span data-owner-ask="contact"><WhoCan {owner} what={what === 'it' ? '' : what} bare /></span>{/if}</span>{#if said}<span class="more" role="status">{said}</span>{/if}{/if}
