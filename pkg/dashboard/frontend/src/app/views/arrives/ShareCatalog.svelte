<script lang="ts">
  import Identifier from '../../kit/Identifier.svelte';
  import Waiting from '../../kit/Waiting.svelte';
  import { IMPORT_DOOR } from '../../data/flows/found.ts';
  // Share a catalog (flow audit B12): what another installation types into its Import a catalog to read the same signed
  // catalog this one imported, the starter catalog among them. Each catalog block lists its reference, the identity its
  // signature carries and the issuer, as the catalog.yaml the other installation plans (pacto block plan catalog/<name>
  // --values catalog.yaml). It reads the catalog blocks only; nothing is published here.
  import Cli from '../../kit/Cli.svelte';
  import { untrack } from 'svelte';
  import { openDialog, copyText } from '../../ui.svelte.ts';
  import { listBlocks } from '../../data/builder/reads.ts';
  import { frame, versionOf } from '../../data/frame.svelte.ts';
  import { shareable, catalogLabel } from '../../data/builder/reads.ts';
  type Doc = { name: string; ref: string; identity: string; issuer: string };
  // auto: open on arrival (the palette's and Build home's ?share=1)
  let { auto = false }: { auto?: boolean } = $props();
  let docs = $state<Doc[] | null | undefined>(undefined);
  const yaml = (d: Doc) => `name: ${d.name}\nref: ${d.ref}\nidentity: ${d.identity}\nissuer: ${d.issuer}\n`;
  async function open() {
    docs = undefined;
    openDialog({ kind: 'custom', label: 'Share a catalog', body: dlg });
    try { docs = shareable(((await listBlocks({ kind: 'catalog' })).blocks ?? []).map((b) => ({ name: b.name, ref: '', identity: '', issuer: '', ...(b.values as Partial<Doc>) })), versionOf(frame.version)); } catch { docs = null; }
  }
  $effect(() => { if (auto) untrack(() => void open()); });
</script>

{#snippet dlg()}
  <h2 tabindex="-1">Share a catalog</h2>
  <p class="more">Another installation imports the same signed catalog with these values: its Import a catalog takes them as they are, and it still judges every entry by the publishers it trusts.</p>
  {#if docs === undefined}<Waiting say="Reading the catalogs this installation imported…" />
  {:else if docs === null}<p class="more" role="status">Pacto could not read the catalogs this installation imported, so what it can share is unknown.</p>
  {:else if !docs.length}<p class="more" role="status" data-share-none>This installation imported no catalog yet. Import one, such as the starter catalog, and it can be shared from here.</p>
  {:else}<ul class="rows" aria-label="Catalogs to share">{#each docs as d (d.name)}<li data-share={d.name}><span class="t1">{catalogLabel(d.name)}</span><span class="s">{#if d.ref}<Identifier full={d.ref} />{:else}reference unknown{/if}</span><span class="r"><button type="button" class="btn sm" data-share-copy={d.name} disabled={!d.ref} onclick={() => copyText(yaml(d), `Copied catalog.yaml for ${catalogLabel(d.name)}`)}>Copy catalog.yaml<span class="visually-hidden"> for {catalogLabel(d.name)}</span></button></span></li>{/each}</ul>
    <p class="more" data-share-door>The other installation pastes the values into <a href={IMPORT_DOOR.href}>{IMPORT_DOOR.said}</a>.</p><Cli s="pacto block plan catalog/<name> --values catalog.yaml" mcp="pacto_block_plan" />{/if}
  <div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

<button type="button" class="btn" data-share-open onclick={open}>Share a catalog</button>
