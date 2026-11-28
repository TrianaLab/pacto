<script>
  // ConfirmAction (#600 Decision 14, D9): one dialog for every safe action. It names the
  // outcome, lists the plan, says the impact and why the reader may act (all from the
  // server's answer), and puts Confirm under them (Fitts). Confirm holds the request in
  // the browser for ten seconds with Undo; nothing leaves before the window ends. A
  // request that writes a signed record ends on "Signed as <identity> · cannot undo"
  // with a link to the record. The modal dialog keeps focus inside and gives it back
  // to the opener when it closes (UX review A3).
  import { tick } from 'svelte';
  import { plainIds } from '../lib/format.ts';
  import { ACTION_SPECS, UNDO_MS, hold } from '../lib/actions.ts';
  import RefusalNotice from './RefusalNotice.svelte';
  import Button from '../lib/primitives/Button.svelte';

  /**
   * @typedef {{ identity?: string, record?: string, recordHref?: string, message?: string }} Receipt
   * @type {{ open?: boolean, kind: import('../lib/actions.ts').ActionKind, plan?: string[], impact?: string, why?: string, title?: string, send: () => Promise<Receipt>, holdMs?: number, onClose?: () => void, onDone?: (r: Receipt) => void }}
   */
  let { open = false, kind, plan = [], impact = '', why = '', title = '', send, holdMs = UNDO_MS, onClose = () => {}, onDone = () => {} } = $props();

  const spec = $derived(ACTION_SPECS[kind]);
  /** @type {'review' | 'holding' | 'sending' | 'done' | 'failed'} */
  let stage = $state('review');
  let left = $state(0);
  let undone = $state(false);
  /** @type {Receipt | null} */ let receipt = $state(null);
  /** @type {unknown} */ let failure = $state(null);
  /** @type {{ cancel(): void } | null} */ let timer = null;

  /** @type {HTMLDialogElement | null} */ let dialog = $state(null);
  /** @type {Element | null} */ let opener = null;

  $effect(() => {
    if (!dialog) return;
    if (open && !dialog.open) {
      opener = document.activeElement;
      stage = 'review'; undone = false; receipt = null; failure = null;
      if (typeof dialog.showModal === 'function') dialog.showModal();
      else dialog.setAttribute('open', '');
      dialog.querySelector('[data-autofocus]')?.focus?.();
    } else if (!open && dialog.open) {
      if (typeof dialog.close === 'function') dialog.close();
      else { dialog.removeAttribute('open'); closed(); }
    }
  });
  $effect(() => () => timer?.cancel());
  // The pressed button goes with its stage: focus moves to the new stage's own (Undo while
  // holding, Close on the receipt), never to the top of the page.
  $effect(() => {
    void stage;
    if (dialog?.open) tick().then(() => dialog?.querySelector('[data-autofocus]')?.focus?.());
  });

  function closed() {
    timer?.cancel();
    timer = null;
    if (open) onClose();
    /** @type {HTMLElement | null} */ (opener)?.focus?.();
    opener = null;
  }

  function confirm() {
    undone = false;
    stage = 'holding';
    timer = hold(go, (s) => { left = s; }, holdMs);
  }
  function undo() {
    timer?.cancel();
    timer = null;
    undone = true;
    stage = 'review';
  }
  async function go() {
    timer = null;
    stage = 'sending';
    try {
      receipt = await send();
      stage = 'done';
      onDone(receipt);
    } catch (e) {
      failure = e;
      stage = 'failed';
    }
  }
</script>

<dialog class="ca" bind:this={dialog} aria-labelledby="ca-title" onclose={closed} data-testid="confirm-action" data-stage={stage}>
  <h2 id="ca-title" class="t-section-title">{title || spec.title}</h2>
  {#if plan.length}
    <ul class="ca-plan" data-testid="confirm-plan">{#each plan as line, i (i)}<li>{line}</li>{/each}</ul>
  {/if}
  {#if impact}<p class="ca-impact" data-testid="confirm-impact">{plainIds(impact)}</p>{/if}
  {#if why}<p class="t-meta" data-testid="confirm-why">{why}</p>{/if}

  {#if stage === 'review'}
    {#if undone}<p class="t-meta" role="status" data-testid="confirm-undone">Nothing was sent.</p>{/if}
    <div class="ca-actions">
      <Button variant="primary" data-autofocus data-testid="confirm-go" onclick={confirm}>{spec.confirm}</Button>
      <Button onclick={onClose}>Cancel</Button>
    </div>
  {:else if stage === 'holding'}
    <div class="ca-actions" role="status">
      <span data-testid="confirm-hold">Sending in {left} s</span>
      <Button variant="primary" data-autofocus data-testid="confirm-undo" onclick={undo}>Undo</Button>
    </div>
  {:else if stage === 'sending'}
    <p role="status">Sending…</p>
  {:else if stage === 'done'}
    <p role="status" data-testid="confirm-receipt">
      {#if spec.signed}
        Signed as <bdi>{receipt?.identity || 'you'}</bdi> · cannot undo{#if receipt?.record}{' · '}{#if receipt.recordHref}<a href={receipt.recordHref}><bdi>{receipt.record}</bdi></a>{:else}<bdi>{receipt.record}</bdi>{/if}{/if}
      {:else}
        {receipt?.message || 'Done.'}
      {/if}
    </p>
    <div class="ca-actions"><Button data-autofocus onclick={onClose}>Close</Button></div>
  {:else}
    <RefusalNotice error={failure} />
    <div class="ca-actions"><Button onclick={onClose}>Close</Button></div>
  {/if}
</dialog>

<style>
  .ca {
    margin: auto; inline-size: min(32rem, calc(100vw - 2 * var(--sp-3))); padding: var(--sp-4);
    border: 1px solid var(--c-border); border-radius: var(--radius-md);
    background: var(--c-surface-raised); color: var(--c-text); box-shadow: var(--shadow-md);
  }
  .ca[open] { display: flex; flex-direction: column; gap: var(--sp-2); }
  .ca::backdrop { background: rgb(0 0 0 / 40%); }
  .ca h2, .ca p { margin: 0; overflow-wrap: anywhere; }
  .ca-plan { margin: 0; padding-inline-start: var(--sp-5); overflow-wrap: anywhere; }
  .ca-impact { font-weight: var(--weight-semibold); }
  .ca-actions { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); }
  .ca-actions :global(.btn) { min-block-size: var(--touch-min); }
  @media (pointer: coarse) { .ca-actions :global(.btn) { min-block-size: 44px; } }
</style>
