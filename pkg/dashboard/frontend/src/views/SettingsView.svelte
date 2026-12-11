<script>
  import { onDestroy } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { countOf, formatCount } from '../lib/format.ts';
  import { andList } from '../lib/delivery.ts';
  import { fieldsOf, sensitiveKeysFromSchema, valueOf, sourceOf, changes, mergeEdits, show, parseInput, matches } from '../lib/settings.ts';
  import PageHeader from '../components/PageHeader.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import RefusalNotice from '../components/RefusalNotice.svelte';
  import CopyableIdentifier from '../components/CopyableIdentifier.svelte';

  // Settings (511-S9): Pacto's own chart values as a form drawn from the settings
  // kind's input schema (GET /api/block/get?ref=settings), over the newest signed
  // declaration (the settings history). Edits collect into one pending change; the
  // plan (POST /api/block/plan) shows the keys it changes and its code, then a
  // confirm step publishes it as the next signed declaration the operator
  // reconciles. A key tagged sensitive-person needs a second person: the page
  // prepares the decision and publishes nothing. A release Argo CD or Flux applies
  // gets the change as code to commit, never an apply button. A caller who may not
  // write settings here reads every value and its code.
  let { q = '', capabilities = null, refreshTick = 0 } = $props();

  const schemaLoader = createProductLoader(() => api.blockGet({ ref: 'settings', detail: 'input_schema' }));
  const historyLoader = createProductLoader(() => api.blockList({ kind: 'settings', pageSize: 5 }));
  $effect(() => { schemaLoader.sync(String(refreshTick)); historyLoader.sync(String(refreshTick)); });
  onDestroy(() => { schemaLoader.destroy(); historyLoader.destroy(); });

  const schema = $derived(schemaLoader.data?.inputSchema ?? null);
  const groups = $derived(schema ? fieldsOf(schema) : []);
  const fields = $derived(groups.flatMap((g) => g.fields));
  const sensitive = $derived(schema ? sensitiveKeysFromSchema(schema) : []);
  const history = $derived(historyLoader.data?.blocks ?? []);
  const current = $derived(history[0]?.values ?? {});
  const canEdit = $derived(capabilities?.settingsWrite === true);

  // svelte-ignore state_referenced_locally
  let search = $state(q);
  let edits = $state({});
  let opened = $state({});
  let plan = $state(null);
  let planError = $state(null);
  let planning = $state(false);
  let confirming = $state(false);
  let published = $state(null);
  let publishError = $state(null);

  const pending = $derived(changes(current, fields, edits));
  const personKeys = $derived(pending.filter(([k]) => fields.find((f) => f.key === k)?.sensitive).map(([k]) => k));
  const hits = $derived(search.trim() ? fields.filter((f) => matches(f, search)).length : fields.length);
  const values = () => mergeEdits(current, Object.fromEntries(pending.map(([k, , now]) => [k, now])));

  function set(f, raw) {
    edits = { ...edits, [f.key]: parseInput(f, raw) };
    plan = null; planError = null; confirming = false; published = null;
  }
  function discard() { edits = {}; plan = null; planError = null; confirming = false; }

  async function preview() {
    planning = true; planError = null; plan = null;
    try { plan = await api.blockPlan({ kind: 'settings', values: values() }); } catch (e) { planError = e; } finally { planning = false; }
  }
  async function publish() {
    publishError = null;
    try {
      published = await api.blockPublish({ kind: 'settings', values: values(), intentDigest: plan.intentDigest });
      edits = {}; plan = null; confirming = false;
      historyLoader.refresh();
    } catch (e) { publishError = e; }
  }

  const id = (key) => `set-${key.replace(/\W+/g, '-')}`;
  const CLI = 'pacto block plan settings --values settings.yaml';
  const MCP = 'pacto_block_plan {kind: "settings"}';
  const prompt = $derived(`Prepare a settings change for a second person to approve: call pacto_block_plan with kind settings and these keys: ${personKeys.join(', ')}. Show the plan and do not publish; a person publishes it with pacto block publish settings.`);
</script>

<div class="page sv">
  <PageHeader title="Settings" subtitle="Pacto's own chart values: preview a change, then apply it as a signed declaration." />

  {#if schemaLoader.error}
    <EmptyState title="Settings cannot be read here" error={schemaLoader.error} onRetry={() => schemaLoader.refresh()} />
  {:else if !schema}
    <EmptyState loading message="Reading the settings…" />
  {:else}
    <p class="t-body-2 sv-ctx" data-testid="settings-version">
      {#if history[0]}<span>Version <bdi>{history[0].ref.split('@')[0].split(':').at(-1)}</bdi> is current</span><CopyableIdentifier value={history[0].ref} label="settings declaration" display="signed declaration" />
      {:else if historyLoader.error}No settings declaration could be read, so the values shown are the chart's defaults.
      {:else if !historyLoader.loading}No settings declaration is published yet: the values shown are the chart's defaults.{/if}
    </p>
    {#if !canEdit}
      <p class="sv-callout t-body-2" data-testid="settings-readonly">You can read every setting and its code. Changing them happens on a local dashboard (<code>pacto dashboard</code>) or with <code>{CLI}</code>.</p>
    {/if}

    {#if pending.length}
      <section class="sv-card" data-testid="settings-pending" aria-labelledby="sv-pending">
        <h2 id="sv-pending" class="sv-h">{countOf(pending.length, 'setting')} changed</h2>
        <ul class="sv-rows">
          {#each pending as [k, was, now] (k)}
            <li><code>{k}</code>: {show(was)} → <b>{show(now)}</b>{#if personKeys.includes(k)} <span class="sv-tag" title="Only a person changes this setting: a second person approves it">needs a second person</span>{/if}</li>
          {/each}
        </ul>
        <div class="sv-actions">
          <button type="button" class="btn btn-sm btn-primary" disabled={planning} onclick={preview} data-testid="settings-preview">Preview the plan</button>
          <button type="button" class="btn btn-sm" onclick={discard} data-testid="settings-discard">Discard the change</button>
        </div>
        {#if planError}<RefusalNotice error={planError} />{/if}
        {#if plan}
          <div class="sv-plan" data-testid="settings-plan">
            {#each plan.refusals ?? [] as r (r.code + r.path)}<RefusalNotice error={r} />{/each}
            {#if plan.changed?.length}<p class="t-meta">The plan changes {plan.changed.join(', ')}.</p>{/if}
            {#if plan.level}
              <div class="sv-callout" data-testid="settings-level">
                <p class="t-body-2">Pacto's write scale moves from <b>{plan.level.from}</b> to <b>{plan.level.to}</b>.</p>
                {#each plan.level.adds ?? [] as a (a)}<p class="t-body-2">Adds {a}</p>{/each}
                {#each plan.level.stops ?? [] as s (s)}<p class="t-body-2">Stops {s}</p>{/each}
              </div>
            {/if}
            {#if plan.ownedBy}
              <p class="sv-callout t-body-2" data-testid="settings-gitops"><bdi>{plan.ownedBy}</bdi> applies Pacto's release. The settings are still published to OCI and the operator applies them; {plan.gitOpsPath}.</p>
            {/if}
            {#if plan.personKeys?.length || personKeys.length}
              <div class="sv-callout" data-testid="settings-needs-person">
                <p class="t-body-2">{andList(plan.personKeys?.length ? plan.personKeys : personKeys, 5)} needs a second person. Prepare the decision: an agent or you plan it, and a person publishes it with their own signature.</p>
                <p class="t-body-2 sv-line"><span>Person:</span><CopyableIdentifier value="pacto block publish settings --values settings.yaml" label="person's command" /></p>
                <p class="t-body-2 sv-line"><span>Agent prompt:</span><CopyableIdentifier value={prompt} label="agent prompt" display="copy the prompt" /></p>
              </div>
            {:else if canEdit && !plan.refusals?.length}
              {#if !confirming}
                <div class="sv-actions"><button type="button" class="btn btn-sm btn-primary" onclick={() => (confirming = true)} data-testid="settings-apply">Apply the change</button></div>
              {:else}
                <div class="sv-confirm" role="group" aria-labelledby="sv-confirm" data-testid="settings-confirm">
                  <p id="sv-confirm" class="t-body-2">Publish {countOf(pending.length, 'setting')} as the next signed settings declaration; the operator reconciles it and rolls itself when a key needs a restart. Signed, cannot undo: to go back, plan an earlier version again.</p>
                  <div class="sv-actions">
                    <button type="button" class="btn btn-sm btn-primary" onclick={publish} data-testid="settings-confirm-publish">Confirm and publish</button>
                    <button type="button" class="btn btn-sm" onclick={() => (confirming = false)}>Cancel</button>
                  </div>
                  {#if publishError}<RefusalNotice error={publishError} />{/if}
                </div>
              {/if}
            {/if}
            <details class="disclosure sv-code" data-testid="settings-code">
              <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>Code</summary>
              {#if plan.declarations}<pre class="sv-pre" data-testid="settings-declarations"><code>{plan.declarations}</code></pre>
                <CopyableIdentifier value={plan.declarations} label="declarations" iconOnly />{/if}
              <p class="t-body-2 sv-line"><span>CLI:</span><CopyableIdentifier value={CLI} label="CLI command" /></p>
              <p class="t-body-2 sv-line"><span>Over MCP:</span><code>{MCP}</code></p>
            </details>
          </div>
        {/if}
      </section>
    {/if}
    {#if published}
      <p class="sv-callout sv-line t-body-2" role="status" data-testid="settings-published"><span>{published.draft ? 'Written as a draft a person accepts with their own signature' : 'Published and signed'}:</span><CopyableIdentifier value={published.ref} label="published reference" /></p>
    {/if}

    <div class="sv-find">
      <label class="sv-search">Find a setting <input type="search" bind:value={search} autocomplete="off" aria-describedby="sv-count" data-testid="settings-search" /></label>
      <span class="t-meta" id="sv-count" role="status">{search.trim() ? `${countOf(hits, 'setting')} match` : `${countOf(fields.length, 'setting')} in ${formatCount(groups.length)} groups`}</span>
    </div>

    {#each groups as g (g.key)}
      {@const shown = g.fields.filter((f) => matches(f, search))}
      {@const changed = pending.filter(([k]) => g.fields.some((f) => f.key === k)).length}
      {#if shown.length}
        <details class="disclosure sv-group" data-testid="settings-group" open={!!search.trim() || opened[g.key]} ontoggle={(e) => (opened = { ...opened, [g.key]: e.currentTarget.open })}>
          <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span><h2 class="sv-gt">{g.title}</h2>
            <span class="t-meta">{countOf(shown.length, 'setting')}{changed ? ` · ${changed} changed` : ''}</span></summary>
          {#if search.trim() || opened[g.key]}
            {#if g.help}<p class="t-meta sv-help">{g.help}</p>{/if}
            {#each shown as f (f.key)}
              {@const v = f.key in edits ? edits[f.key] : valueOf(current, f)}
              <div class="sv-row" data-testid="settings-row" data-key={f.key}>
                <div class="sv-l">
                  <label for={id(f.key)}><b>{f.label}</b></label>
                  {#if f.sensitive}<span class="sv-mark" title="Only a person changes this setting: a second person approves it"><span aria-hidden="true">●</span><span class="visually-hidden">needs a second person</span></span>{/if}
                  {#if f.help}<span class="t-meta sv-help" id={`${id(f.key)}-h`}>{f.help}</span>{/if}
                  <span class="t-meta"><code>{f.key}</code> · {sourceOf(current, f)}</span>
                </div>
                <div class="sv-c">
                  {#if f.readOnly}
                    <output id={id(f.key)} class="sv-ro" data-testid="settings-readonly-field"><bdi>{show(v)}</bdi></output>
                    <span class="t-meta">read-only here</span>
                  {:else if f.control === 'bool'}
                    <input type="checkbox" role="switch" id={id(f.key)} checked={v === true} disabled={!canEdit} aria-describedby={f.help ? `${id(f.key)}-h` : undefined} onchange={(e) => set(f, e.currentTarget.checked)} />
                  {:else if f.control === 'enum'}
                    <select id={id(f.key)} disabled={!canEdit} aria-describedby={f.help ? `${id(f.key)}-h` : undefined} onchange={(e) => set(f, e.currentTarget.value)}>
                      {#if v === undefined || v === null || v === ''}<option value="" selected>not set</option>{/if}
                      {#each f.options as o (o)}<option value={o} selected={o === v}>{o}</option>{/each}
                    </select>
                  {:else if f.control === 'number'}
                    <input type="number" id={id(f.key)} value={v ?? ''} min={f.min} max={f.max} readonly={!canEdit} aria-describedby={f.help ? `${id(f.key)}-h` : undefined} onchange={(e) => set(f, e.currentTarget.value)} />
                  {:else if f.control === 'text' || f.control === 'list'}
                    <input type="text" id={id(f.key)} value={f.control === 'list' ? (v ?? []).join(', ') : (v ?? '')} readonly={!canEdit} spellcheck="false" autocomplete="off" aria-describedby={f.help ? `${id(f.key)}-h` : undefined} onchange={(e) => set(f, e.currentTarget.value)} />
                  {:else}
                    <output id={id(f.key)} class="sv-ro"><bdi>{show(v)}</bdi></output>
                    <span class="t-meta">change it in the code: <code>{CLI}</code></span>
                  {/if}
                </div>
              </div>
            {/each}
          {/if}
        </details>
      {/if}
    {/each}
  {/if}
</div>

<style>
  .sv-ctx, .sv-line { display: flex; flex-wrap: wrap; gap: var(--sp-2); align-items: center; min-width: 0; overflow-wrap: anywhere; }
  .sv-ctx { margin: 0 0 var(--sp-2); }
  .sv-callout { border: 1px solid var(--c-border); border-left: 3px solid var(--c-accent); border-radius: var(--radius-sm); background: var(--c-surface); padding: var(--sp-2) var(--sp-3); margin: var(--sp-2) 0; overflow-wrap: anywhere; }
  .sv-callout p { margin: 0 0 var(--sp-1); }
  .sv-card { border: 1px solid var(--c-border); border-radius: var(--radius-sm); background: var(--c-surface); padding: var(--sp-3); margin: var(--sp-3) 0; display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  .sv-h { font-size: var(--text-md); margin: 0; }
  .sv-rows { margin: 0; padding-left: var(--sp-4); overflow-wrap: anywhere; }
  .sv-actions { display: flex; flex-wrap: wrap; gap: var(--sp-2); }
  .sv-tag { font-size: var(--text-sm); border: 1px dashed var(--c-border); border-radius: 999px; padding: 0 var(--sp-2); color: var(--c-text-2); }
  .sv-plan, .sv-confirm { display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  .sv-pre { max-height: 24rem; overflow: auto; background: var(--c-bg); border: 1px solid var(--c-border); border-radius: var(--radius-sm); padding: var(--sp-2); font-size: var(--text-sm); white-space: pre; }
  .sv-find { display: flex; flex-wrap: wrap; gap: var(--sp-3); align-items: center; margin: var(--sp-3) 0; }
  .sv-search { display: inline-flex; flex-wrap: wrap; gap: var(--sp-2); align-items: center; }
  .sv-group { margin-top: var(--sp-2); }
  .sv-gt { display: inline; font-size: var(--text-md); margin: 0 var(--sp-2) 0 0; overflow-wrap: anywhere; }
  .sv-help { display: block; overflow-wrap: anywhere; }
  .sv-row { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 1fr); gap: var(--sp-3); padding: var(--sp-2) 0; border-bottom: 1px solid var(--c-border); }
  .sv-l { display: flex; flex-direction: column; gap: 2px; min-width: 0; overflow-wrap: anywhere; }
  .sv-c { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .sv-c input[type='text'], .sv-c input[type='number'], .sv-c select { max-width: 100%; min-width: 0; }
  .sv-mark { color: var(--c-warn); font-size: var(--text-sm); }
  .sv-ro { overflow-wrap: anywhere; }
  @media (max-width: 640px) { .sv-row { grid-template-columns: minmax(0, 1fr); } }
</style>
