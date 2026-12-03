<script module lang="ts">
  // The mockup's delItems for a service page and its contract: retire the current version, deprecate the service, delete
  // each claim. Pacto cannot tell which offering is stateful, so a claim's impact names the default deletionPolicy Orphan.
  export type DelItem = { key: string; label: string; verb: string; kind: string; name: string; uses: string[]; usesLabel: string; refuse?: [string, string]; sensitive?: boolean };
  export function svcDelItems(name: string, version: string, consumers: number, claims: string[]): DelItem[] {
    const it: DelItem[] = [];
    if (version) it.push({ key: `retire:${name}@${version}`, label: `Retire version ${version}`, verb: 'Retire', kind: 'contract version', name: `${name} ${version}`, uses: consumers ? [`${consumers === 1 ? '1 consumer accepts' : consumers + ' consumers accept'} this version`] : [], usesLabel: 'Consumers', refuse: consumers ? ['VersionInUse', `${consumers === 1 ? '1 consumer still accepts' : consumers + ' consumers still accept'} ${version}; publish a newer version they accept first.`] : undefined });
    it.push({ key: `deprecate:${name}`, label: 'Deprecate service', verb: 'Deprecate', kind: 'service', name, uses: [`${consumers === 1 ? '1 consumer sees' : consumers + ' consumers see'} a deprecation warning`, 'history and records stay; nothing is hard-deleted'], usesLabel: 'Impact' });
    for (const o of claims) it.push({ key: `claim:${name}:${o}`, label: `Delete claim ${o}`, verb: 'Delete', kind: 'claim', name: `${o} of ${name}`, uses: ['the request leaves the contract', 'deletionPolicy: Orphan (default): a stateful resource keeps its data'], usesLabel: 'Impact', sensitive: true });
    return it;
  }
</script>

<script lang="ts">
  // The mockup's delMenu and delDialog: one lifecycle for everything a person can remove, beside the header actions and
  // never the primary. The dashboard plans, previews and refuses here; publishing the removal arrives with the
  // building-block writes, so the dialog says how to do it today and never pretends to run it.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  let { items }: { items: DelItem[] } = $props();
  let x = $state<DelItem | null>(null);
  const open = (i: DelItem) => { x = i; openDialog({ kind: 'custom', label: `${i.label} ${i.name}`, body: dlg }); };
  const spec = (i: DelItem) => promptOf({ kind: 'deletion', name: `${i.kind} ${i.name}`, goal: `Prepare this deletion: ${i.label.toLowerCase()} (${i.kind} ${i.name})`, person: true, personAct: `${i.label.toLowerCase()} ${i.name}`, ev: i.uses.length ? i.uses : ['nothing uses it'], codes: i.refuse ? [i.refuse[0]] : [], cmd: `pacto fleet get service:${i.name.split(' ').pop()}`, mcp: 'pacto_fleet_get', steps: ['List everything that uses it and check the list is current.', i.refuse ? `Resolve ${i.refuse[0]} first: ${i.refuse[1]}` : 'Draft the contract change.', 'Stop before publishing: a person confirms the deletion.'] });
</script>

{#snippet dlg()}{#if x}
  <h2 tabindex="-1">{x.label} <span class="more">{x.name}</span></h2><ol class="del-steps">{#each ['Plan', 'Impact', x.sensitive ? 'Second person' : 'Confirm', 'Publish'] as s2, i (s2)}<li aria-current={i === (x.refuse ? 1 : 0) ? 'step' : undefined}>{s2}</li>{/each}</ol>
  <h3 class="h4">{x.usesLabel} <span class="more">{x.uses.length}</span></h3>{#if x.uses.length}<ul class="rows del-uses">{#each x.uses.slice(0, 8) as u (u)}<li><span class="t1">{u}</span></li>{/each}</ul>{:else}<p class="more">Nothing uses it.</p>{/if}
  {#if x.refuse}<div class="callout err" role="alert"><b class="mono">{x.refuse[0]}</b> {x.refuse[1]}</div>{:else if x.sensitive}<p class="more"><span class="g g-wait" aria-hidden="true">⧗</span> Sensitive: a second person approves before it applies.</p>{/if}
  <p class="more">Publishing the removal from the dashboard arrives with the building-block writes. Until then, change the contract and publish it as you do today: the gate checks the change like any other.</p>
  <div class="actions"><AgentPrompt spec={spec(x)} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/if}{/snippet}

{#if items.length < 3}{#each items as i (i.key)}<button type="button" class="btn ph-del" data-del={i.key} onclick={() => open(i)}>{i.label}</button>{/each}
{:else}<details class="ovm"><summary class="btn" aria-label="More actions">⋯</summary><div class="ovm-l">{#each items as i (i.key)}<button type="button" class="ovm-i" data-del={i.key} onclick={(e) => { e.currentTarget.closest('details')?.removeAttribute('open'); open(i); }}>{i.label}</button>{/each}</div></details>{/if}
