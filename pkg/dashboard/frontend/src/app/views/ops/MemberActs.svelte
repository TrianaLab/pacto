<script lang="ts">
  import Act from '../../kit/Act.svelte';
  import { send } from '../../data/write.ts';
  // One member cluster's lifecycle (#600 M15l), the same on its cluster page and in the Data sources zoom: Approve a pending
  // member signs the approval as you
  // through POST /api/fleet/clusters/{uid}/approval, after you check its key. A joined member whose key rotated or whose
  // newer removal was not counted is pending again (delivery's ruled), so a joined one offers no Re-approve, only
  // when it asks again: the hub approves pending members only. Remove from the fleet plans the cluster-member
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
  import { objRef, when } from '../../data/flows/perm.ts';
  import Refusal from '../../kit/Refusal.svelte';
  import { refusalOf } from '../../data/errors.ts';
  type Props = { name: string; uid: string; keyID: string; repo: string; pending: boolean; canApprove?: boolean; envs?: string[]; remove?: boolean };
  // remove: false where the page header offers the removal under its More (R13-22, RC63: PageHeader dels)
  let { name, uid, keyID, repo, pending, canApprove: hub = true, envs = [], remove = true }: Props = $props();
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
  let busy = $state(false);
  let err = $state<{ code: string; message: string } | null>(null);
  async function approve() {
    busy = true; err = null;
    try {
      await send('fleetClusterApprove', uid, 'sha256:' + keyID); forget(); closeDialog(); toast(`${name} approved: Pacto reads the record on its next snapshot.`);
      // a pending member goes on to its join, which ends at Joined; a joined one reads again in place
      if (pending) location.hash = '#/sources/add-cluster?cl=' + encodeURIComponent(name); else window.dispatchEvent(new Event('pacto:refresh'));
    }
    catch (e) { err = refusalOf(e); } finally { busy = false; } // the served refusal, read the one way (R15-fields)
  }
  const ask = () => { err = null; openDialog({ kind: 'custom', label: `${verb} ${name}`, body: confirm }); };
</script>

{#snippet confirm()}<h2 tabindex="-1">{verb} {name}</h2><p>{pending ? 'Approving signs a record as you.' : 'Approving again signs a record as you, for a member whose key rotated or whose group mapping changed.'} Before you approve, check that the key matches the member's own snapshotKeyID.</p><dl class="kv"><dt>Key</dt><dd class="mono">sha256:{keyID}</dd></dl>{#if err}<Refusal r={err} />{/if}
  <details class="bmore"><summary>Or run it yourself</summary><dl class="kv"><dt>Command</dt><dd><Copyable full={approveCommand(uid, name, keyID, repo)} /></dd>{#if !pending}<dt>Group mapping</dt><dd><Copyable full="pacto cluster map-groups {uid}" /></dd>{/if}</dl></details>
  <p class="more">A person signs it; agents never approve.</p><div class="actions"><Act action={appr} class="btn primary" data-clsign="1" data-confirm="1" {busy} onclick={approve}>{verb} and sign</Act><button type="button" class="btn" data-dclose="1">Cancel</button></div>{/snippet}
<span class="mem-acts"><Act action={appr} class="btn{pending && canApprove ? ' primary' : ''}" data-clact="approve" aria-haspopup="dialog" onclick={ask}>{verb}</Act>{#if !pending}<span class="more" data-clnoapprove>{name} is approved under the key its snapshot names. When its key rotates, it waits here for you to approve it again.</span>{/if}{#if !pending && remove}<span data-clact="remove"><DelMenu items={[memberDel(name, envs, removeCommand(uid, repo))]} owner={PLATFORM} /></span>{/if}</span>
