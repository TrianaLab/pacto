<script lang="ts">
  import { hrefFor } from '../../router.ts';
  import { send } from '../../data/write.ts';
  // One member cluster's lifecycle (#600 M15l), the same on its cluster page and in the Data sources zoom: Approve a pending
  // member or Re-approve a joined one (after its key rotated or its group mapping changed) signs the approval as you
  // through POST /api/fleet/clusters/{uid}/approval, after you check its key. A joined member whose key rotated or whose
  // newer removal was not counted is pending again (delivery's ruled), so Re-approve on a joined one is disabled with
  // that reason: the hub approves pending members only. Remove from the fleet plans the cluster-member
  // delete in the dialog every delete opens. The exact CLI command is the second way for both, for a person at a shell. A
  // person signs each one; agents never approve. A reader the hub's review does not allow sees Approve disabled, with why.
  import Copyable from '../../kit/Copyable.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import { openDialog, closeDialog, toast } from '../../ui.svelte.ts';
  import { forget } from '../../data/core.ts';
  import { approveCommand, removeCommand } from '../../../lib/clusters.ts';
  import { memberDel } from './ops.ts';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import { canAct } from '../../data/facts.ts';
  import Refusal from '../../kit/Refusal.svelte';
  // tracker (R11-16, RC02): this is the approval's one home, the join tracker (Add a cluster). Elsewhere (the cluster page)
  // a pending member links there instead of offering a second Approve
  type Props = { name: string; uid: string; keyID: string; repo: string; pending: boolean; canApprove?: boolean; envs?: string[]; tracker?: boolean };
  let { name, uid, keyID, repo, pending, canApprove: hub = true, envs = [], tracker = false }: Props = $props();
  // who may approve (flow audit C1, R6-01 RC02): the hub's review and the one permission per person, object and operation
  // (canAct, fleetClusterApprove on team platform) every surface reads, Approve and Re-approve alike
  // R11-16: the cluster's state comes first (kit/acting.ts APPLIES): a joined member offers no Re-approve at all; it is
  // pending again when its key rotates, and then Approve is offered on its tracker
  const may = $derived(canAct(PLATFORM, 'fleetClusterApprove', name, { state: { phase: pending ? 'Pending' : 'Available' } }));
  const canApprove = $derived(hub && may.allowed);
  const verb = $derived(pending ? 'Approve' : 'Re-approve');
  // R5-05 (RC02): a disabled control states why on itself (its title) as well as beside it, from the one sentence
  const why = $derived(!canApprove ? (hub ? may.why || 'View only: a person on team platform approves members.' : "The hub's review does not let you approve members: a person it allows signs it.") : !pending ? `${name} is approved under the key its snapshot names. When its key rotates, it waits here for you to approve it again.` : '');
  let busy = $state(false);
  let err = $state<{ code: string; message: string } | null>(null);
  async function approve() {
    busy = true; err = null;
    try {
      await send('fleetClusterApprove', uid, 'sha256:' + keyID); forget(); closeDialog(); toast(`${name} approved: Pacto reads the record on its next snapshot.`);
      // a pending member goes on to its join, which ends at Joined; a joined one reads again in place
      if (pending) location.hash = '#/sources/add-cluster?cl=' + encodeURIComponent(name); else window.dispatchEvent(new Event('pacto:refresh'));
    }
    catch (e) { const x = e as Error & { code?: string }; err = { code: x.code || 'Unknown', message: x.message }; } finally { busy = false; }
  }
  const ask = () => { err = null; openDialog({ kind: 'custom', label: `${verb} ${name}`, body: confirm }); };
</script>

{#snippet confirm()}<h2 tabindex="-1">{verb} {name}</h2><p>{pending ? 'Approving signs a record as you.' : 'Approving again signs a record as you, for a member whose key rotated or whose group mapping changed.'} Before you approve, check that the key matches the member's own snapshotKeyID.</p><dl class="kv"><dt>Key</dt><dd class="mono">sha256:{keyID}</dd></dl>{#if err}<Refusal r={err} />{/if}
  <details class="bmore"><summary>Or run it yourself</summary><dl class="kv"><dt>Command</dt><dd><Copyable full={approveCommand(uid, name, keyID, repo)} /></dd>{#if !pending}<dt>Group mapping</dt><dd><Copyable full="pacto cluster map-groups {uid}" /></dd>{/if}</dl></details>
  <p class="more">A person signs it; agents never approve.</p><div class="actions"><button type="button" class="btn primary" data-clsign="1" data-confirm="1" disabled={busy} onclick={approve}>{verb} and sign</button><button type="button" class="btn" data-dclose="1">Cancel</button></div>{/snippet}
<span class="mem-acts">{#if may.hidden}<span class="more" data-clnoapprove>{name} is approved under the key its snapshot names; when its key rotates it waits for a person to approve it again.</span>{:else if !tracker}<a class="btn primary" data-clact="approve-home" href={hrefFor('/sources/add-cluster', { cl: name })}>Approve on its join page</a>{:else}<button type="button" class="btn{canApprove ? ' primary' : ''}" data-clact="approve" aria-haspopup="dialog" disabled={!canApprove} aria-describedby={canApprove ? undefined : `mem-no-${uid}`} onclick={ask}>{verb}</button>{#if why}<span class="more" id="mem-no-{uid}" data-clnoapprove>{why}</span>{/if}{/if}{#if !pending}<span data-clact="remove"><DelMenu items={[memberDel(name, envs, removeCommand(uid, repo))]} /></span>{/if}</span>
