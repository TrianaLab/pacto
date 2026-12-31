<script lang="ts">
  // Who can approve a request and an Ask them action (cold test 10 B5, cold test 11 B4): the people of the teams it is asked
  // of, but the person asking, read through the one approval rule (data/approvalRule.ts) from the people directory Switch
  // person uses. href: the decision to link; without one (before anything is asked) the list stands alone. Ask them copies
  // that link and says the request waits in their To decide.
  import { approversOf, askSaid, askLabel, askWaits, type Approver } from '../data/approvalRule.ts';
  import { waitsInToDecide } from '../data/attention.svelte.ts';
  import { session } from '../../lib/session.svelte.ts';
  import { samePerson } from '../../lib/format.ts';
  import { teamsSaid } from '../../lib/team.ts';
  import { localStamp } from './kit.ts';
  import { copyText } from '../ui.svelte.ts';
  // R11-16 (RC02): the Ask them link is a request of the asked team, read through the one permission rule (Act): a
  // view-only reader may ask nobody, so it is never a working link for them, with the reason and who can beside it
  import Act from './Act.svelte';
  // until: when the request expires if nobody decides it (its approval deadline), '' when it sets none
  // waitKey (R11-16, RC02): the decision's key in the attention query; the request is said to wait on their Home, and the
  // link offered, only while the asked teams' own To decide lists it (waitsInToDecide)
  let { teams, me = '', href = '', until = '', waitKey = '' }: { teams: string[]; me?: string; href?: string; until?: string; waitKey?: string } = $props();
  let people = $state<Approver[] | null>(null);
  let waits = $state(false);
  $effect(() => { const k = waitKey, t = teams; waits = false; if (!k) return; let live = true; void waitsInToDecide(k, t).then((w) => { if (live) waits = w; }, () => {}); return () => { live = false; }; });
  // the link is for the others: the reader is never offered a link to send to themselves
  const reader = $derived(session.data?.user ?? '');
  const others = $derived((people ?? []).filter((p) => !reader || (!samePerson(p.id, reader) && !samePerson(p.email, reader) && !samePerson(p.name, reader))));
  $effect(() => { const t = teams, m = me; people = null; let live = true; void approversOf(t, m).then((p) => { if (live) people = p; }); return () => { live = false; }; });
  const link = $derived(href ? new URL(href, location.href).href : '');
</script>

<p class="more" data-approvers={people?.length ?? ''}>{#if people === null}Reading who can approve…{:else if people.length}Who can approve: {people.map((p) => p.name).join(', ')}.{#if link && waits && others.length}{' '}<span data-ask-waits>{askWaits(others)}</span>{' '}<Act action={{ owner: teams[0], verb: 'request', what: 'the approvers to decide it' }} class="btn sm" data-ask-them onclick={() => copyText(link, askSaid(others, until ? localStamp(until) : ''))}>{askLabel(others)}</Act>{:else if link && waitKey && !waits}{' '}<span data-ask-waits="no">It is in nobody's To decide while it does not wait for a person.</span>{/if}{:else}Pacto reads no one else{teams.length ? ` in ${teamsSaid(teams, ' or ')}` : ''} who can approve it. Add a member to the team's owner policy.{/if}</p>
