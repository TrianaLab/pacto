<script lang="ts">
  import Act from '../../kit/Act.svelte';
  // One member cluster's lifecycle (#600 M15l), on the platform's Clusters part (W5 P2) and, for a pending one, where it joins: Approve a pending
  // member signs the approval as you
  // through POST /api/fleet/clusters/{uid}/approval, after you check its key. A joined member whose key rotated or whose
  // newer removal was not counted is pending again (delivery's ruled), so a joined one offers no Re-approve, only
  // when it asks again: the hub approves pending members only. Remove from the fleet plans the cluster-member
  // delete in the dialog every delete opens. The exact CLI command is the second way for both, for a person at a shell. A
  // person signs each one; agents never approve. A reader the hub's review does not allow sees Approve disabled, with why.
  import Identifier from '../../kit/Identifier.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { forget } from '../../data/core.ts';
  import ChangeFlow from '../../kit/ChangeFlow.svelte';
  import { createSignFlow } from '../../data/flows/signFlow.svelte.ts';
  import { approveCommand, removeCommand } from '../../../lib/clusters.ts';
  import { memberDel } from './ops.ts';
  import { clusterJoinHref } from '../../kit/doors.ts';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import { teamSaid } from '../../data/shell/identity.ts';
  import { canAct } from '../../data/facts.ts';
  import { objRef, when } from '../../data/flows/perm.ts';
  type Props = { name: string; uid: string; keyID: string; repo: string; pending: boolean; canApprove?: boolean; envs?: string[]; remove?: boolean; brief?: boolean };
  // remove: false where the page header offers the removal under its More (R13-22, RC63: PageHeader dels)
  // brief: a row of the platform's Clusters list (one line plus one chip): when it asks again is said to assistive tech only
  let { name, uid, keyID, repo, pending, canApprove: hub = true, envs = [], remove = true, brief = false }: Props = $props();
  // who may approve (flow audit C1, R6-01 RC02): the hub's review and the one permission per person, object and operation
  // (canAct, fleetClusterApprove on team platform) every surface reads, Approve and Re-approve alike
  // R11-16 (RC02): Approve is the one action component's, asked of canAct with the member's state: a member already joined
  // takes no approval, so its Re-approve is not drawn (applicability, the served person.may na), never a disabled button
  const HUB_NO = "The hub's review does not let you approve members: a person it allows signs it.";
  // the hub's review is the server's answer for this person, carried by the one permission result (canAct refused)
  const appr = $derived({ op: 'fleetClusterApprove', ref: objRef('cluster', name), what: name, phase: pending ? 'pending' : 'joined', refused: hub ? '' : HUB_NO });
  // filled only once the answer allows it (RC85: Act draws it busy while it loads)
  const canApprove = $derived(when(canAct(objRef('cluster', name), 'fleetClusterApprove', name, { refused: appr.refused }), { loading: false, allowed: true, refused: false }));
  const verb = $derived(pending ? 'Approve' : 'Re-approve');
  // R17-12 (RC101): the approval signs a record as you, so it is the one Review and publish (kit/ChangeFlow): the record in
  // words, Who publishes, the fresh sign-in and one Result that links to its Audit log event, never a modal of its own
  const flow = createSignFlow({ kind: 'cluster', name: () => name, intent: () => `cluster:${uid}:sha256:${keyID}`, record: () => `# ${verb.toLowerCase()} the member cluster ${name}\n${approveCommand(uid, name, keyID, repo)}`,
    op: 'fleetClusterApprove', args: () => [uid, 'sha256:' + keyID, name], done: () => { forget(); if (!pending) window.dispatchEvent(new Event('pacto:refresh')); } });
  // a pending member goes on to its join, which ends at Joined; a joined one reads again in place
  const after = $derived(pending ? { text: `${name} joins next: Pacto reads the record on its next snapshot.`, href: clusterJoinHref(name), act: 'Continue the join' } : null);
  const ask = () => { flow.reset(); openDialog({ kind: 'custom', label: `${verb} ${name}`, body: confirm }); };
</script>

{#snippet confirm()}<h2 tabindex="-1">{verb} {name}</h2>
  <ChangeFlow {flow} owner={PLATFORM} kind="cluster" {name} home={'#/clusters/' + encodeURIComponent(name)} approve="{verb} and sign" what={name} sentences={[{ text: `${verb} ${name} as a member of the fleet, under the key sha256:${keyID}` }]} edit={check} notes={[pending ? 'Approving signs a record as you.' : 'Approving again signs a record as you, for a member whose key rotated or whose group mapping changed.', 'A person signs it; agents never approve.']} done="{name} approved: Pacto reads the record on its next snapshot." {after} />
  <div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>{/snippet}
{#snippet check()}<p>Before you approve, check that the key matches the member's own <code class="mono">snapshotKeyID</code>.</p><dl class="kv"><dt>Key</dt><dd class="mono">sha256:{keyID}</dd></dl>
  <details class="bmore"><summary>Or run it yourself</summary><dl class="kv"><dt>Command</dt><dd><Identifier full={approveCommand(uid, name, keyID, repo)} /></dd>{#if !pending}<dt>Group mapping</dt><dd><Identifier full="pacto cluster map-groups {uid}" /></dd>{/if}</dl></details>{/snippet}
<span class="mem-acts"><Act action={appr} class="btn{pending && canApprove ? ' primary' : ''}" data-clact="approve" aria-haspopup="dialog" onclick={ask}>{verb}</Act>{#if !pending}<span class={brief ? 'visually-hidden' : 'more'} data-clnoapprove>It is approved under the key its snapshot names. When its key rotates, it waits here for a person on {teamSaid(PLATFORM)} to approve it again.</span>{/if}{#if !pending && remove}<span data-clact="remove"><DelMenu items={[{ ...memberDel(name, envs, removeCommand(uid, repo)), ...(brief ? { short: 'Remove' } : {}) }]} owner={PLATFORM} sm={brief} /></span>{/if}</span>
