<script lang="ts">
  import { teamOwnerKey } from '../../lib/team.ts';
  import { possessive } from './words.ts';
  // WhoCan (unified audit round 1, U02, RC02): what a person who may not take an action sees in its place. It names who
  // can and offers a working ask (round 3, W03): a named member of the owning team, by email with the action and the object
  // in the subject, and the team's page with its contact routes. A view-only person gets an access request (round 3 M2):
  // the request in words, naming the object and the action, sent to a named member or copied, never a bare team page.
  // The reason comes from the one permission check (kit/acting.ts may, over lib/session.svelte.ts access), so every page
  // says it the same way. bare: the control beside it already says why (kit/Act): only the ask is drawn.
  import { teamHref, accessNow } from '../data/facts.ts';
  import { session } from '../../lib/session.svelte.ts';
  import { when } from './acting.ts';
  import { readOnce } from '../data/delivery.ts';

  import { copyText } from '../ui.svelte.ts';
  import { register, wins } from './agentEntry.svelte.ts';
  // owner: the team that owns what the action changes; what: the action, for the accessible name ('restart payments')
  let { owner, what = '', bare = false }: { owner: string; what?: string; bare?: boolean } = $props();
  const a = $derived(accessNow(owner));
  // RC85: every state by name (when): reading says what Pacto reads and asks nothing; change draws nothing
  const mode = $derived(when(a, { loading: 'reading', change: 'change', view: 'view', propose: 'propose' }));
  const reading = $derived(mode === 'reading');
  // the team's first member who has an email, read once per team (cached) only when the ask is drawn
  let ask = $state<{ name: string; email: string } | null>(null);
  // the team being read for its ask ('' once the read answered or none is needed): the ask says it is busy meanwhile, so
  // the email link that lands with the read is never missed by a person waiting on the page or by a crawler
  let askRead = $state('');
  // keyed by the team alone: a live tick that answers the same access keeps the ask on screen, never drops it for a frame
  // (no-remount-on-live-tick: the Settings group shrank a line and grew back on an unchanged tick)
  // R18-04 (RC02): the person who may not act is never asked themselves: a contract that names them as a contact makes them
  // no member who may change it ("Owned by team messaging. Only they change it. Ask Alice", said to Alice)
  const isMe = (x: { identity: string; email?: string }) => { const me = (session.data?.user ?? '').toLowerCase(); return !!me && [x.identity, x.email ?? ''].some((v) => v.toLowerCase() === me || v.toLowerCase().split('@')[0] === me); };
  const askFor = $derived(mode !== 'change' && !reading ? a.who : '');
  $effect(() => {
    const team = askFor;
    ask = null;
    askRead = team;
    if (!team) return;
    let live = true;
    // a host that cannot read teams (a test's api, a static export) keeps the team page alone
    void Promise.resolve().then(() => readOnce('fleetTeam', teamOwnerKey(team))).then((t) => { const m = (t?.members ?? []).find((x) => x.email && !isMe(x)); if (live && m) ask = { name: m.identity, email: m.email! }; }, () => {}).finally(() => { if (live) askRead = ''; });
    return () => { live = false; };
  });
  const subject = $derived(what ? `Please ${what}` : `A change to something team ${a.who} owns`);
  // the access request in words: what, on what, from whom (the person signs it by sending it)
  const request = $derived(`Hello team ${a.who},\n\nI have view-only access in Pacto and need to ${what || 'change something your team owns'}. Could you ${what ? 'do it for me, or ' : ''}give me access?\n\nPage: ${typeof location === 'undefined' ? '' : location.href}`);
  // R11-16 (Val): one access request per screen and team: a second control the same person may not use names who can,
  // and the ask stays the first one drawn (kit/agentEntry's one-per-screen rule), never "Ask for access" twice
  let reqEl = $state<HTMLElement>();
  $effect(() => (reqEl && mode === 'view' && !reading ? register(reqEl, `access:${a.who}`) : undefined));
  const reqOn = $derived(wins(reqEl));
  const mail = (m: { email: string }, body = '') => `mailto:${m.email}?subject=${encodeURIComponent(mode === 'view' ? `Access request: ${what || `team ${a.who}`}` : subject)}${body ? `&body=${encodeURIComponent(body)}` : ''}`;
</script>

{#if mode !== 'change'}<span class="more who-can" data-who-can={a.who} data-access={a.may} aria-busy={askRead ? 'true' : undefined}><span bind:this={reqEl} hidden></span>{#if reading}{a.why}{:else}{#if !bare}Who can do this: team {a.who}. {/if}{#if mode === 'view'}{#if reqOn}<details class="who-can-req" data-access-request><summary>Ask for access</summary><span class="more">Send this to {ask ? ask.name : `team ${a.who}`}: <q data-access-request-text>{request.split('\n').filter(Boolean)[1]}</q> {#if ask}<a href={mail(ask, request)} data-who-can-ask={ask.email} aria-label={`Email ${ask.name} of team ${a.who} for access${what ? ` to ${what}` : ''}`}>Email {ask.name}</a> or {/if}<button type="button" class="linkb" data-access-request-copy onclick={() => void copyText(request, `Copied the access request to team ${a.who}`)}>copy the request</button>{#if !ask}; <a href={teamHref(a.who)}>team {possessive(a.who)} contacts</a>{/if}</span></details>{/if}{:else}{#if ask}<a href={mail(ask)} data-who-can-ask={ask.email} aria-label={what ? `Ask ${ask.name} of team ${a.who} to ${what}` : `Ask ${ask.name} of team ${a.who}`}>Ask {ask.name}</a> or {/if}<a href={teamHref(a.who)} aria-label={`${ask ? 'open the team' : 'Ask them'}, team ${a.who}${what ? `, to ${what}` : ''}`}>{ask ? 'open the team' : 'Ask them'}</a>{/if}{/if}</span>{/if}
