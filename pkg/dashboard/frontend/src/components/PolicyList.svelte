<script>
  import ContractReference from './ContractReference.svelte';
  import SchemaContent from './SchemaContent.svelte';

  // A revision's policies: name, local or remote kind, definition and target, plus the
  // content of a local policy schema. A remote policy's content is the referenced
  // contract's, so it links there instead.
  let { items = [] } = $props();
</script>

<!-- One card per policy: its name and target first, then its definition. -->
<ul class="pl">
  {#each items as p, pi (`${p.name}:${pi}`)}
    <li class="inset-card pl-card">
      <div class="pl-head"><span class="pl-name">{p.name}</span> <span class="pl-note">{p.ref ? 'Remote' : 'Local'}</span></div>
      {#if p.target}<div class="pl-wrap"><span class="pl-k">Target</span> {p.target}</div>{/if}
      <div class="pl-def">
        {#if p.ref}
          <span class="pl-note">Defined by the referenced contract</span>
          <ContractReference value={p.ref} resolution={p.resolution} />
        {:else}
          <span class="pl-path">{p.schema || 'No schema'}</span>
        {/if}
        <SchemaContent content={p.content} />
      </div>
    </li>
  {/each}
</ul>

<style>
  .pl { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-3); }
  .pl-card { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; }
  .pl-head { display: flex; gap: var(--sp-2); align-items: baseline; flex-wrap: wrap; }
  .pl-name { font-weight: 600; color: var(--c-text); overflow-wrap: anywhere; }
  .pl-k { color: var(--c-text-3); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); }
  .pl-wrap { overflow-wrap: anywhere; }
  .pl-def { display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  .pl-path { font-family: var(--font-mono, monospace); color: var(--c-text); overflow-wrap: anywhere; }
  .pl-note { font-size: var(--text-xs); color: var(--c-text-3); }
</style>
