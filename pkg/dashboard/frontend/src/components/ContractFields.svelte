<script>
  // The contract page's Field provenance fold (#600 P20, audit N3): the fields of this
  // revision whose value is not plain declared, each with its letter (A accepted, T
  // attested, I inferred) and one mark whose tip says where it comes from. Everything
  // else is declared in the contract. A segmented filter (fpv) narrows by provenance;
  // inferred rows stay muted. Under them, how completely the declaration's cluster
  // sources were read and what this view leaves out.
  import FieldProvenanceRow from './FieldProvenanceRow.svelte';
  import InferredFieldList from './InferredFieldList.svelte';
  import SegFilter from './SegFilter.svelte';
  import { acceptedRows, PROVENANCE_LETTER } from '../lib/contractFacts.ts';
  import { hashParam } from '../lib/hashQuery.svelte.ts';
  import { countOf } from '../lib/format.ts';
  import { df } from '../lib/serviceCore.ts';

  let { revision } = $props();
  const P = 'ProductRevisionDetail';
  const accepted = $derived(acceptedRows(revision.declaration));
  const inferred = $derived(revision.inferred ?? []);
  const fpv = $derived(hashParam('fpv'));
  const counts = $derived({ accepted: accepted.length, attested: inferred.filter((f) => f.attested).length, inferred: inferred.filter((f) => !f.attested).length });
  const shownInferred = $derived(fpv === 'accepted' ? [] : fpv === 'attested' ? inferred.filter((f) => f.attested) : fpv === 'inferred' ? inferred.filter((f) => !f.attested) : inferred);
  const coverage = $derived(revision.inferredCoverage ?? []);
  const hidden = $derived(revision.inferredHidden ?? null);
  const FIELDS = df(P, ...['asOf', 'attested', 'class', 'completeness', 'confidence', 'field', 'outranks', 'outranksTotal', 'proposed', 'provenance', 'source', 'value'].map((f) => `inferred[].${f}`), 'inferredTotal', 'inferredUnreadable');
</script>

<div class="cf" data-testid="revision-inferred" data-field={FIELDS}>
  <p class="cf-note">Every field not listed here is declared in the contract.</p>
  {#if accepted.length + inferred.length > 1}
    <SegFilter key="fpv" label="Fields by provenance" testid="field-provenance-filter" options={[
      { value: '', label: 'All', count: accepted.length + inferred.length },
      ...['accepted', 'attested', 'inferred'].filter((p) => counts[p]).map((p) => ({ value: p, label: `${PROVENANCE_LETTER[p]} ${p}`, count: counts[p] })),
    ]} />
  {/if}
  {#if accepted.length && (!fpv || fpv === 'accepted')}
    <dl class="cf-rows" data-testid="contract-accepted-fields">
      {#each accepted as f, i (`${i}:${f.field}`)}
        <FieldProvenanceRow label={f.field} value={f.value} mark={f.note} provenance="accepted" />
      {/each}
    </dl>
  {/if}
  {#if shownInferred.length || revision.inferredUnreadable}
    <InferredFieldList items={shownInferred} total={fpv ? shownInferred.length : (revision.inferredTotal ?? 0)} unreadable={!!revision.inferredUnreadable} letters />
  {/if}
  {#if coverage.length}
    <ul class="cf-cov" aria-label="How completely each cluster source was read" data-field={df(P, 'inferredCoverage[].source', 'inferredCoverage[].state', 'inferredCoverage[].reason')}>
      {#each coverage as c, ci (`${c.source}:${ci}`)}
        <li data-state={c.state}><bdi>{c.source}</bdi> <span class="cf-note">{c.state === 'complete' ? 'read in full' : `${c.state}${c.reason ? `: ${c.reason}` : ''}`}</span></li>
      {/each}
    </ul>
  {/if}
  {#if hidden && (hidden.fields || hidden.services || hidden.callers)}
    <p class="cf-note" data-field={df(P, 'inferredHidden.fields', 'inferredHidden.services', 'inferredHidden.callers')}>Hidden by your permissions: {[hidden.fields && countOf(hidden.fields, 'field'), hidden.services && countOf(hidden.services, 'service'), hidden.callers && countOf(hidden.callers, 'caller')].filter(Boolean).join(', ')}.</p>
  {/if}
</div>

<style>
  .cf { container-type: inline-size; display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .cf-note { margin: 0; color: var(--c-text-3); font-size: var(--text-sm); overflow-wrap: anywhere; }
  .cf-rows { margin: 0; display: flex; flex-direction: column; }
  .cf-cov { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--text-sm); overflow-wrap: anywhere; }
</style>
