<script>
  // DrillOverlay (#600 D4): one problem on one zoomable canvas. It opens over any page
  // when the URL carries ?drill=<id>; the page behind is inert (a modal dialog). The
  // breadcrumb names the path from the fleet; plus zooms in towards the origin, minus
  // and Escape step back out, "Show impact" goes out to what the problem reaches. Each
  // level is the shared FocusFigure with its question and its answer in words, and the
  // foot of every level carries the action that fixes the problem or who to contact.
  import { tick } from 'svelte';
  import { api } from '../../lib/api.ts';
  import { hashParam, hashHref, setHashParams } from '../../lib/hashQuery.svelte.ts';
  import { snapshotKnowledge } from '../../lib/knowledgeState.ts';
  import { hashForHref } from '../../lib/router.ts';
  import { plainIds } from '../../lib/format.ts';
  import { buildDrill, heldInput, drillPath, levelAt, parseDrillId, showImpact, stepBack, zoomIn } from '../../lib/drill.ts';
  import FocusFigure from '../figure/FocusFigure.svelte';
  import NextActionLink from '../NextActionLink.svelte';
  import AcceptProposedRanges from '../AcceptProposedRanges.svelte';

  /**
   * load reads what a drill id needs; tests pass their own.
   * @type {{ load?: (id: string) => Promise<import('../../lib/drill.ts').DrillInput> }}
   */
  let { load = loadDrill } = $props();

  /** @param {string} id */
  async function loadDrill(id) {
    const p = parseDrillId(id);
    if (!p) throw new Error('This link names no problem.');
    const svcOf = async () => {
      const svc = p.service ? await api.fleetEntityDetail('service', p.service).catch(() => null) : null;
      return svc?.service ? { ...svc.service, entity: svc.entity } : null;
    };
    if (p.code === 'held' && p.kind === 'operation') {
      // A held promotion is read from its delivery operation, with the caller's identity.
      const i = p.key.indexOf('/');
      const op = await api.deliveryOperation(p.key.slice(0, i), p.key.slice(i + 1));
      const inp = heldInput(id, /** @type {never} */ (op), await svcOf());
      if (!inp) throw new Error('This change no longer waits for a decision. Refresh the page to see where it stands.');
      return inp;
    }
    const list = await api.fleetAttention(/** @type {never} */ ({ kind: p.kind, key: p.key, limit: 200 }));
    const item = (list.items ?? []).find((i) => i.code === p.code && i.entity.key === p.key && i.entity.kind === p.kind);
    if (!item) throw new Error('Pacto no longer reports this problem: it may be fixed. Refresh the page to see the current state.');
    const service = await svcOf();
    const sub = p.kind !== 'service' ? await api.fleetEntityDetail(/** @type {never} */ (p.kind), p.key).catch(() => null) : null;
    /** @type {any} */ const d = sub;
    return {
      item,
      service,
      subject: d ? { findings: d.target?.findings, entities: d.source?.entities, health: d.source?.health, consumers: d.external?.consumers } : null,
      partial: snapshotKnowledge(list.meta).incomplete,
    };
  }

  const id = $derived(hashParam('drill'));
  const dp = $derived(hashParam('dp'));
  /** @type {{ id: string, model: import('../../lib/drill.ts').DrillModel } | null} */
  let answer = $state.raw(null);
  let error = $state('');
  $effect(() => {
    const want = id;
    error = '';
    if (!want) { answer = null; return; }
    load(want).then((inp) => { if (want === id) answer = { id: want, model: buildDrill(inp) }; })
      .catch((/** @type {unknown} */ e) => { if (want === id) error = e instanceof Error ? e.message : String(e); });
  });
  const model = $derived(answer && answer.id === id ? answer.model : null);
  const path = $derived(model ? drillPath(model, dp) : []);
  const level = $derived(model ? levelAt(model, path) : null);
  const inner = $derived(model ? zoomIn(model, path) : null);
  const back = $derived(stepBack(path));
  const closeHref = $derived(hashHref({ drill: null, dp: null }));
  const at = (/** @type {string[]} */ p) => hashHref({ dp: p.join(',') });

  /** @type {HTMLDialogElement | null} */ let dialog = $state(null);
  /** @type {Element | null} */ let opener = null;
  $effect(() => {
    if (!dialog) return;
    if (id && !dialog.open) {
      opener = document.activeElement;
      if (typeof dialog.showModal === 'function') dialog.showModal(); else dialog.setAttribute('open', '');
    } else if (!id && dialog.open) {
      if (typeof dialog.close === 'function') dialog.close(); else dialog.removeAttribute('open');
      const o = /** @type {HTMLElement | null} */ (opener);
      opener = null;
      if (o && document.contains(o)) o.focus();
    }
  });
  // Each level puts focus on its question, so a reader of any kind starts at the top.
  $effect(() => {
    void level?.id;
    tick().then(() => {
      const h = /** @type {HTMLElement | null} */ (dialog?.querySelector('.dstage .fig-q, [data-drill-focus]') ?? null);
      h?.setAttribute('tabindex', '-1');
      h?.focus();
    });
  });

  /** @param {string[] | null} p */
  const go = (p) => setHashParams(p ? { dp: p.join(',') } : { drill: null, dp: null });
  /** @param {Event} e */
  function cancel(e) { e.preventDefault(); go(back); }
  // A dialog the browser closed on its own leaves no drill in the URL behind it.
  function closed() { if (id) go(null); }
  /** @param {KeyboardEvent} e */
  function keys(e) {
    // Escape is handled here, before the dialog's own cancel, which a browser may stop
    // honouring after the first press.
    // A dialog opened inside the drill (a confirm) keeps its own keys.
    if (e.target instanceof Element && e.target.closest('dialog') !== dialog) return;
    if (e.key === 'Escape') { e.preventDefault(); go(back); return; }
    if (e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement) return;
    if ((e.key === '+' || e.key === '=') && inner) { e.preventDefault(); go(inner); }
    else if (e.key === '-' && path.length) { e.preventDefault(); go(back); }
  }

  const KEY = [
    { label: 'the problem', glyph: '✕', tone: /** @type {const} */ ('err') },
    { label: 'a warning', glyph: '▲', tone: /** @type {const} */ ('warn') },
    { label: 'unknown, never fine', glyph: '?', tone: /** @type {const} */ ('neutral') },
  ];
</script>

<dialog class="drill" bind:this={dialog} aria-labelledby="drill-h" oncancel={cancel} onclose={closed} onkeydown={keys} data-testid="drill">
  {#if id}
    <div class="drill-head">
      <nav class="dcrumb" aria-label="Drill path">
        {#each path as p, i (p)}
          {@const l = model ? levelAt(model, path.slice(0, i + 1)) : null}
          {#if i}<span class="sep" aria-hidden="true">›</span>{/if}
          {#if i === path.length - 1}<span aria-current="location">{l?.crumb}</span>{:else}<a href={at(path.slice(0, i + 1))}>{l?.crumb}</a>{/if}
        {/each}
      </nav>
      <span class="dact">
        {#if model && path.at(-1) !== 'impact'}<a class="btn" href={at(showImpact(path))} data-testid="drill-impact">Show impact</a>{/if}
        <span class="zbtn">
          <a class="btn" href={back ? at(back) : closeHref} aria-label="Step back" data-testid="drill-out">−</a>
          {#if inner}<a class="btn" href={at(inner)} aria-label="Explain cause" data-testid="drill-in">+</a>{:else}<span class="btn" aria-disabled="true" aria-label="Explain cause: this is the origin">+</span>{/if}
        </span>
        <a class="btn" href={closeHref} aria-label="Close the drill" data-testid="drill-close"><span aria-hidden="true">✕</span></a>
      </span>
    </div>
    <div class="drill-body">
      {#if error}
        <h2 id="drill-h" class="dq" tabindex="-1" data-drill-focus>The problem could not be explained</h2>
        <p role="alert">{error}</p>
      {:else if !model || !level}
        <h2 id="drill-h" class="dq">Explaining the problem…</h2>
      {:else}
        {#key level.id}
          <div class="dstage" data-level={level.id}>
            <h2 id="drill-h" class="dq">{model.headline}</h2>
            <FocusFigure id="drill-{level.id}" question={level.title} summary={level.answer} key={KEY} center={level.center} left={level.left} right={level.right} testid="drill-level" />
          </div>
        {/key}
        <section class="dfix" aria-label="What fixes it" data-testid="drill-action">
          {#if model.action.nextStep}<p title={model.action.nextStep}><strong>Next:</strong> {plainIds(model.action.nextStep)}</p>{/if}
          {#if model.action.nextAction}<p><NextActionLink action={model.action.nextAction} /></p>{/if}
          {#if model.action.decide}<p><a class="btn btn-primary" href={model.action.decide} data-testid="drill-decide">Decide on the change</a></p>{/if}
          {#if model.action.accept}<AcceptProposedRanges serviceKey={model.action.accept.key} service={model.action.accept.name} />{/if}
          {#if model.action.contact}
            <p>Contact <a href={hashForHref(model.action.contact.href)}>{model.action.contact.label || model.action.contact.key}</a>, the owner.</p>
          {:else if !model.action.nextStep}
            <p>No contract names an owner to contact; the problem stays open until someone claims it.</p>
          {/if}
        </section>
      {/if}
    </div>
  {/if}
</dialog>

<style>
  .drill {
    inline-size: 100%; max-inline-size: 100%; block-size: 100%; max-block-size: 100%; margin: 0; padding: 0; border: 0;
    background: var(--c-bg); color: var(--c-text);
  }
  .drill[open] { display: flex; flex-direction: column; }
  .drill::backdrop { background: var(--c-bg); }
  .drill-head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-3); padding: var(--sp-2) var(--sp-5); border-block-end: 1px solid var(--c-border); background: var(--c-surface); }
  .dcrumb { display: flex; flex-wrap: wrap; align-items: center; gap: 2px var(--sp-2); font-size: var(--text-sm); min-inline-size: 0; overflow-wrap: anywhere; }
  .dcrumb a { color: var(--c-accent); }
  .dcrumb [aria-current] { font-weight: 600; }
  .dcrumb .sep { color: var(--c-text-3); }
  .dact { margin-inline-start: auto; display: flex; flex-wrap: wrap; gap: var(--sp-1); align-items: center; }
  .dact .btn { display: inline-flex; align-items: center; justify-content: center; min-block-size: 36px; min-inline-size: 36px; text-decoration: none; }
  .zbtn { display: inline-flex; }
  .zbtn [aria-disabled] { opacity: 0.4; }
  .drill-body { flex: 1; overflow-y: auto; padding: var(--sp-4) var(--sp-5) var(--sp-6); display: flex; flex-direction: column; gap: var(--sp-4); }
  .dstage { max-inline-size: 1200px; inline-size: 100%; margin: 0 auto; display: flex; flex-direction: column; gap: var(--sp-3); animation: zin 0.3s cubic-bezier(0.2, 0.7, 0.2, 1); }
  .dq { margin: 0; font: italic 600 1.3rem/1.3 var(--font-display, inherit); overflow-wrap: anywhere; }
  .dq:focus { outline: none; }
  .dfix { max-inline-size: 1200px; inline-size: 100%; margin: 0 auto; display: flex; flex-direction: column; gap: var(--sp-2); border-block-start: 1px solid var(--c-border); padding-block-start: var(--sp-3); overflow-wrap: anywhere; }
  .dfix p { margin: 0; }
  /* A fade, never a scale: the figure measures its wires from the boxes it lays out. */
  @keyframes zin { from { opacity: 0; } }
  @media (prefers-reduced-motion: reduce) { .dstage { animation: none; } }
  @media (max-width: 640px) { .drill-head, .drill-body { padding-inline: var(--sp-3); } .dact { margin-inline-start: 0; } .dq { font-size: 1.1rem; } }
  @media (pointer: coarse) { .dact .btn, .dcrumb a { min-block-size: 44px; min-inline-size: 44px; display: inline-flex; align-items: center; } }
</style>
