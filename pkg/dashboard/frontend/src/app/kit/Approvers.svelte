<script lang="ts">
  // Who can approve a request and an Ask them action (cold test 10 B5, cold test 11 B4): the people of the teams it is asked
  // of, but the person asking, read through the one approval rule (data/approvalRule.ts) from the people directory Switch
  // person uses. href: the decision to link; without one (before anything is asked) the list stands alone. Ask them copies
  // that link and says the request waits in their To decide.
  import { approversOf, askSaid, askLabel, askWaits, type Approver } from '../data/approvalRule.ts';
  import { localStamp } from './kit.ts';
  import { copyText } from '../ui.svelte.ts';
  import { isViewOnly } from './acting.ts';
  // until: when the request expires if nobody decides it (its approval deadline), '' when it sets none
  // onHome (R11-16, RC02): whether it is in To decide on their Home (kit/acting.ts onHomes, the server's inbox rule), never
  // read from the approver list: a change held on a paused Stage is on nobody's Home, so it is not claimed and no link is
  // offered to send them; a view-only reader asks nobody, so is offered no link either
  let { teams, me = '', href = '', until = '', onHome = true }: { teams: string[]; me?: string; href?: string; until?: string; onHome?: boolean } = $props();
  let people = $state<Approver[] | null>(null);
  $effect(() => { const t = teams, m = me; people = null; let live = true; void approversOf(t, m).then((p) => { if (live) people = p; }); return () => { live = false; }; });
  const link = $derived(href ? new URL(href, location.href).href : '');
</script>

<p class="more" data-approvers={people?.length ?? ''}>{#if people === null}Reading who can approve…{:else if people.length}Who can approve: {people.map((p) => p.name).join(', ')}.{#if link && !onHome}{' '}<span data-ask-waits="none">It is on nobody's Home while the Stage takes no decision; it joins their To decide once it does.</span>{:else if link}{' '}<span data-ask-waits>{askWaits(people)}</span>{#if !isViewOnly()}{' '}<button type="button" class="btn sm" data-ask-them onclick={() => people && copyText(link, askSaid(people, until ? localStamp(until) : ''))}>{askLabel(people)}</button>{/if}{/if}{:else}Pacto reads no one else{teams.length ? ` in team ${teams.join(' or ')}` : ''} who can approve it. Add a member to the team's owner policy.{/if}</p>
