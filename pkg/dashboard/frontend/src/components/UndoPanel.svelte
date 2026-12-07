<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.ts';
  import { typeLabel, versionLabel, sentence, shortDigest } from '../lib/delivery.ts';
  import { fleetEntityUrl } from '../lib/router.ts';
  import { df } from '../lib/serviceCore.ts';
  import ProposePanel from './ProposePanel.svelte';
  import RefusalNotice from './RefusalNotice.svelte';
  import Button from '../lib/primitives/Button.svelte';

  // How to undo one change, as a plan nobody has proposed: a rollback bound to
  // it while the environment still runs it, else a promote back to the version
  // it replaced, through every check. Pacto never proposes it on its own.
  let { namespace, stage, name, miraURL = '', onClose, correlation = '' } = $props();

  let undo = $state(null);
  let error = $state(null);
  let planning = $state(false);
  let moreOpen = $state(false);
  let headingEl = $state(null);
  const request = $derived(undo?.kind === 'rollback'
    ? { namespace, stage, type: 'delivery.pacto.trianalab.io/rollback', undoes: name }
    : { namespace, stage, type: 'delivery.pacto.trianalab.io/promote', to: undo?.plan?.to });

  // Every element names the undo fields it renders (field-homes.yaml, page stage).
  const U = 'UndoOutputBody';
  const P = (...f) => df(U, ...f.map((x) => `plan.${x}`));
  const pl = $derived(undo?.plan);

  onMount(async () => {
    headingEl?.focus();
    try { undo = await api.deliveryUndo(namespace, name, stage); } catch (e) { error = e; }
  });
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<section class="hp" aria-labelledby="up-{namespace}-{name}" data-testid="undo-panel"
  onkeydown={(e) => { if (e.key === 'Escape' && !e.defaultPrevented) { e.preventDefault(); onClose?.(); } }}>
  <h3 id="up-{namespace}-{name}" class="t-subsection-title" tabindex="-1" bind:this={headingEl}>Undo {name}</h3>
  {#if error}
    <RefusalNotice {error} />
  {:else if !undo}
    <p class="t-body-2" role="status">Working out how to undo it…</p>
  {:else}
    <p class="t-body" data-testid="undo-note" data-field="{df(U, 'kind', 'note', 'versions')} {P('to')}">
      {#if undo.kind === 'none'}Nothing to undo.{:else}<strong>{typeLabel(request.type)}{#if request.to}{' '}to {versionLabel(request.to, undo.versions)}{/if}.</strong>{/if}
      {sentence(undo.note)}
    </p>
    {#if undo.kind !== 'none'}
      <p class="t-body-2">Nothing has been proposed. Plan it here, or run:</p>
      <pre class="hp-cmd" data-field={df(U, 'command')}><code>{undo.command}</code></pre>
      {#if planning}
        <ProposePanel {request} {correlation} toVersion={undo.versions?.[request.to] ?? ''} {miraURL} onClose={() => { planning = false; }} />
      {:else}
        <div><Button variant="primary" size="sm" onclick={() => { planning = true; }}>Plan this {typeLabel(request.type).toLowerCase()}</Button></div>
        {#if pl}
          <!-- What the undo would do as Pacto planned it when it read it, for an auditor: the live plan above replaces it. -->
          <details class="disclosure" data-testid="undo-more" ontoggle={(e) => { moreOpen = e.currentTarget.open; }}>
            <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>More details</summary>
            <dl class="up-dl t-body-2">
              <dt>Change</dt><dd data-field="{df(U, 'operation', 'revisions')} {P('type', 'from', 'toVersion')}"><bdi>{typeLabel(pl.type)}</bdi> undoing <bdi>{undo.operation}</bdi>, {versionLabel(pl.from, undo.versions) || 'nothing'} to {pl.toVersion || versionLabel(pl.to, undo.versions) || 'nothing'}{#if pl.to && undo.revisions?.[pl.to]}{' '}(<a href={fleetEntityUrl('revision', undo.revisions[pl.to])}>revision</a>){/if}</dd>
              <dt>Digests</dt><dd data-field={P('intentDigest', 'impactDigest')}>intent <code class="up-mono" title={pl.intentDigest}>{shortDigest(pl.intentDigest)}</code>{#if pl.impactDigest}, impact <code class="up-mono" title={pl.impactDigest}>{shortDigest(pl.impactDigest)}</code>{/if}</dd>
              {#if pl.objects || pl.source}<dt>Writes</dt><dd data-field={P('objects', 'source')}>{[pl.source ? 'switches the source the cluster applies' : '', pl.objects ? 'changes the objects the plan lists' : ''].filter(Boolean).join('; ')}</dd>{/if}
              {#if pl.members}<dt>Members</dt><dd data-field={P('members')}>{pl.members.members?.length ?? 0} in <bdi>{pl.members.environment}</bdi>{#if pl.members.hidden}, {pl.members.hidden} hidden{/if}</dd>{/if}
            </dl>
            <!-- Mounted once opened: the live plan is the only propose panel a closed fold holds. -->
            {#if moreOpen}
              <div data-field="{df(U, 'people')} {P('predicted', 'question', 'floor', 'provision', 'conflicts', 'next', 'order', 'precedent', 'verdicts', 'waves', 'errorBudget')}">
                <ProposePanel preview={pl} {request} toVersion={pl.toVersion ?? ''} {miraURL} />
              </div>
            {/if}
          </details>
        {/if}
      {/if}
    {/if}
  {/if}
  <div><Button size="sm" onclick={() => onClose?.()}>Close</Button></div>
</section>

<style>
  .hp { border: 1px solid var(--c-border); border-radius: var(--radius-md); padding: var(--sp-4); display: flex; flex-direction: column; gap: var(--sp-2); background: var(--c-surface); overflow-wrap: anywhere; }
  .hp h3:focus { outline: none; }
  .hp p { margin: 0; }
  .up-mono { font-family: var(--font-mono); }
  .up-dl { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: var(--sp-1) var(--sp-3); margin: var(--sp-2) 0; }
  .up-dl dt { color: var(--c-text-3); }
  .up-dl dd { margin: 0; min-inline-size: 0; }
  .hp-cmd { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; font-size: var(--text-sm); }
</style>
