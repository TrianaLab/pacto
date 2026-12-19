<script lang="ts">
  import { unread } from '../../kit/vocab.ts';
  // The environment panel's create mode (#600 M16 phase 9): a '+' on a ladder (between two steps or at either end) or
  // + New environment opens it. The name is checked as it is typed: a name already taken is refused at the field and
  // counted, and a look-alike offers Use it here, which puts that environment on the ladder instead. No cluster is
  // chosen for you and no field holds a value it does not have. Inserting between two steps asks where the checks go;
  // they stay on the step into the old target unless you move them. Add to draft writes the shared ladder draft.
  import { readClusterNames, edAddEnvFrom, edSave, type EdDraft, type PlatformMap } from '../../data/api/arrives.ts';
  import { envNameCheck, edInsertStep } from '../../data/api/build.ts';
  import { mFHref } from './delivery.ts';
  import { plural } from '../../kit/kit.ts';

  let { map, draft, onedit, lid = '', at = -1 }: { map: NonNullable<PlatformMap>; draft: EdDraft; onedit: (x: EdDraft) => void; lid?: string; at?: number } = $props();
  const l = $derived(draft.ladders.find((x) => x.id === lid));
  const nm = (id: string) => draft.envs.find((e) => e.id === id)?.name ?? id;
  const prev = $derived(l && at > 0 ? l.path[at - 1] : ''), next = $derived(l && at >= 0 ? l.path[at] ?? '' : '');
  const where = $derived(!l ? '' : prev && next ? `on ${l.name}, between ${nm(prev)} and ${nm(next)}` : prev ? `on ${l.name}, after ${nm(prev)}` : next ? `on ${l.name}, before ${nm(next)}` : `on ${l.name}`);
  let name = $state(''), cluster = $state(''), ns = $state(''), off = $state(''), move = $state(false);
  let clusters = $state<string[] | null>([]);
  void readClusterNames().then((c) => (clusters = c));
  const chk = $derived(envNameCheck(draft, name));
  const like = $derived(chk.like && !l?.path.includes(chk.like.id) ? chk.like : null);
  const stagesOf = (id: string) => map.rungs.find((r) => r.id === id)?.svcs ?? [];
  // a name taken by the environment Use it here offers reads as that offer, never as an error
  const err = $derived(chk.err && !(like && chk.err[0] === 'NameTaken') ? chk.err : null);
  const problems = $derived([...(chk.err ? [chk.err] : []), ...(!name.trim() ? [['ParameterRequired', 'Name it.'] as [string, string]] : [])]);
  let bad = $state<[string, string] | null>(null);
  function commit(x: EdDraft, focus: string) { edSave(x); onedit(x); location.hash = mFHref(focus); }
  // Use it here: the existing environment joins the ladder at this place, its cluster and namespace as they are
  function useIt(id: string) {
    if (!l) { location.hash = mFHref('env:' + id); return; }
    const x = $state.snapshot(draft) as EdDraft; const e = edInsertStep(map, x, lid, at, id, move);
    if (e) { bad = e; return; } commit(x, 'ladder:' + lid);
  }
  function add() {
    if (problems.length) return;
    const x = $state.snapshot(draft) as EdDraft;
    const e = edAddEnvFrom(x, { name: name.trim(), joins: {}, ...(off.trim() ? { off: off.trim() } : cluster ? { cluster, ns: ns.trim() || undefined } : {}) });
    if (e) { bad = e; return; }
    const id = x.envs[x.envs.length - 1].id;
    const e2 = l ? edInsertStep(map, x, lid, at, id, move) : null;
    if (e2) { bad = e2; return; } commit(x, 'env:' + id);
  }
</script>

<div class="envp envcr" data-envc={lid ? `${lid}|${at}` : 'new'}>
  <h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">New environment <span class="more">{where}</span></h3>
  <label class="fld"><span>Name</span><input data-envc-name="1" bind:value={name} autocomplete="off" spellcheck="false" aria-invalid={err ? 'true' : undefined} aria-describedby="envc-nh"></label>
  <p id="envc-nh" class="more" role="status">{#if err}<span class="g g-err" aria-hidden="true">✕</span> <b class="mono">{err[0]}</b> {err[1]}{:else if like}<span class="g g-wait" aria-hidden="true">!</span> {like.name} already exists{like.on.length ? ` on ladder ${like.on.join(', ')}` : ''}.{:else}Lowercase letters, digits and dashes.{/if}
    {#if like}<button type="button" class="btn sm" data-envc-use={like.id} onclick={() => useIt(like.id)}>Use it here</button>{/if}</p>
  {#if like && stagesOf(like.id).length}<p class="more" data-envc-stages={like.id}>Stages here: {stagesOf(like.id).slice(0, 6).join(', ')}{stagesOf(like.id).length > 6 ? ` and ${stagesOf(like.id).length - 6} more` : ''}</p>{/if}
  <label class="fld"><span>Cluster</span><select data-envc-cluster="1" bind:value={cluster}><option value="">Choose a cluster</option>{#each clusters ?? [] as c (c)}<option value={c}>{c}</option>{/each}</select><small>{clusters ? 'Joined members only. Leave it unchosen to place it later.' : unread('the joined clusters')}</small></label>
  <label class="fld"><span>Namespace</span><input data-envc-ns="1" bind:value={ns} autocomplete="off" spellcheck="false" disabled={!cluster}><small>Empty takes the environment's name.</small></label>
  <details class="md"><summary>Or a new cluster per request</summary><label class="fld"><span>Environment offering</span><input data-envc-off="1" bind:value={off} autocomplete="off" spellcheck="false" disabled={!!cluster}><small>An environment offering such as vcluster, by its reference pinned by digest. It replaces the cluster.</small></label></details>
  {#if prev && next}<div class="fld envc-mv"><p class="more">The checks now on {nm(prev)} → {nm(next)} stay on the step into {nm(next)}.</p><label class="chk"><input type="checkbox" bind:checked={move} data-envc-mv="move"> Move them to the step into {name.trim() || 'the new environment'}</label></div>{/if}
  {#if bad}<p class="ed-bad" role="alert"><span class="g g-err" aria-hidden="true">✕</span><span class="mono">{bad[0]}</span> {bad[1]}</p>{/if}
  <div class="actions"><button type="button" class="btn primary" data-envc-add="1" disabled={problems.length > 0} onclick={add}>Add to draft</button>{#if problems.length && name.trim()}<span class="more">{plural(problems.length, 'problem')} to fix</span>{/if}</div>
</div>
