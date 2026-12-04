<script>
  import CopyableIdentifier from './CopyableIdentifier.svelte';
  import { shortDigest } from '../lib/delivery.ts';
  import { formatCount } from '../lib/format.ts';

  // The operation page's Objects figure (511-S9): what the promotion applies
  // differently, as grouped cards (added, removed, changed with its paths,
  // unknown with why), then the source switch from -> to with its digest to copy.
  // Nothing when the plan carries neither.
  let { objects = null, source = null } = $props();

  const ref = (o) => `${o.kind} ${o.namespace ? `${o.namespace}/` : ''}${o.name}`;
  const groups = $derived(objects ? [
    { key: 'added', title: 'Added', count: objects.addedCount, items: (objects.added ?? []).map((o) => ({ label: ref(o) })) },
    { key: 'removed', title: 'Removed', count: objects.removedCount, items: (objects.removed ?? []).map((o) => ({ label: ref(o) })) },
    { key: 'changed', title: 'Changed', count: objects.changedCount, items: (objects.changed ?? []).map((c) => ({ label: ref(c.object), paths: c.paths ?? [] })) },
    { key: 'unknown', title: 'Unknown', count: objects.unknownCount, items: (objects.unknown ?? []).map((u) => ({ label: u })) },
  ].filter((g) => g.count > 0) : []);
  const side = (s) => `${s.kind} ${s.url}${s.path ? ` (${s.path})` : ''}`;
</script>

{#if objects || source}
  <section class="of" data-testid="objects-diff" aria-labelledby="of-title">
    <h2 id="of-title" class="t-section-title">Objects</h2>
    {#if source}
      <p class="t-body-2 of-source" data-testid="objects-source">
        <span>From <bdi title={side(source.from)}>{side(source.from)}</bdi>{#if source.from.revision}{' '}at <bdi title={source.from.revision}>{shortDigest(source.from.revision)}</bdi>{/if}</span>
        <span aria-hidden="true">→</span>
        <span>to <bdi title={side(source.to)}>{side(source.to)}</bdi>{#if source.to.revision}{' '}<CopyableIdentifier value={source.to.revision} label="digest" display={shortDigest(source.to.revision)} />{/if}</span>
      </p>
    {/if}
    {#if objects}
      <p class="t-meta">{formatCount(objects.unchanged)} unchanged{objects.completeness !== 'complete' ? `, ${objects.completeness}: a person reads the unknown` : ''}</p>
      {#if groups.length}
        <div class="of-groups">
          {#each groups as g (g.key)}
            <div class={`of-group of-${g.key}`} data-testid={`objects-${g.key}`}>
              <h3 class="t-subsection-title">{g.title} <span class="t-meta">{formatCount(g.count)}</span></h3>
              <ul class="of-cards">
                {#each g.items as it, i (`${it.label}/${i}`)}
                  <li class="of-card"><bdi title={it.label}>{it.label}</bdi>
                    {#if it.paths?.length}<ul class="of-paths">{#each it.paths as p (p)}<li><code>{p}</code></li>{/each}</ul>{/if}
                  </li>
                {/each}
              </ul>
              {#if g.count > g.items.length}<p class="t-meta">and {formatCount(g.count - g.items.length)} more</p>{/if}
            </div>
          {/each}
        </div>
      {/if}
    {/if}
  </section>
{/if}

<style>
  .of { margin-top: var(--sp-4); display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  .of p { margin: 0; }
  .of-source { display: flex; flex-wrap: wrap; gap: var(--sp-2); align-items: center; overflow-wrap: anywhere; }
  .of-source > span { min-width: 0; }
  .of-groups { display: grid; gap: var(--sp-3); grid-template-columns: repeat(auto-fill, minmax(min(100%, 16rem), 1fr)); }
  .of-group { border: 1px solid var(--c-border); border-radius: var(--radius-sm); padding: var(--sp-2); background: var(--c-surface); min-width: 0; }
  .of-unknown { border-color: var(--c-warn-border); }
  .of-cards, .of-paths { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .of-card { overflow-wrap: anywhere; font-size: var(--text-sm); }
  .of-paths { padding-left: var(--sp-3); }
  .of-paths code { overflow-wrap: anywhere; }
</style>
