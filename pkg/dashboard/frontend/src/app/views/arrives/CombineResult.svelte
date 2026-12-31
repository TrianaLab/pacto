<script lang="ts">
  // Combine blocks into one offering, the result (#706 W3 P4, decision D3): the blocks a person selected in the service
  // builder's Combine mode become one composed offering teams request. Its parts are the blocks; what was set on each
  // stays as its defaults (Review's contract shows them) and what was left unset is what teams fill. Publishing is ONE offering change with parts, the
  // call `pacto block plan offering/<name> --set parts=[...]` and pacto_block_plan make, and Review is that plan alone.
  // Arrived with nothing selected (the Build home card, the palette), it says how to select and opens the builder.
  import ChangeFlow from '../../kit/ChangeFlow.svelte';
  import EntityPick from '../../kit/EntityPick.svelte';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import { scope as reader } from '../../kit/scope.ts';
  import { validation, required, form } from '../../kit/validation.ts';
  import Act from '../../kit/Act.svelte';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import { readCombined, dropCombined, type Part } from '../../data/builder/combine.ts';
  import { FieldCheck, ruleCheck } from '../../kit/fieldCheck.svelte.ts';
  import { builderHref } from '../../kit/doors.ts';
  import { hrefFor } from '../../router.ts';
  import { human } from '../../kit/human.ts';
  import type { BlockChangeBody } from '../../../lib/api.ts';

  const got = readCombined();
  let name = $state(got?.name ?? '');
  // the owner the selection carried (its service's served owner), else the one owner default (/api/me owner, scope.owner)
  let owner = $state(got?.owner || reader.owner);
  // the name is refused inline when an offering or a service holds it (the server's NameTaken, P2's one rule)
  const offTaken = new FieldCheck(() => ruleCheck('name', 'offering', name.trim(), 'name', { new: true }));
  const svcTaken = new FieldCheck(() => ruleCheck('name', 'service', name.trim(), 'name', { new: true }));
  const ownerCheck = new FieldCheck(() => (owner.trim() ? ruleCheck('entity', 'team', owner.trim(), 'v') : null));
  const v = $derived(validation([...offTaken.rules, ...svcTaken.rules, ...ownerCheck.rules, required('owner', owner, 'the team that owns it')]));
  const change = $derived<BlockChangeBody | null>(got && v.ok ? { kind: 'offering', name: name.trim(), owner: owner.trim(), edit: { parts: got.parts }, origin: 'canvas' } as BlockChangeBody : null);
  const flow = createBlockFlow(() => (change ? [change] : []));
  // once published the selection is spent: the next arrival starts a new one
  $effect(() => { if (flow.published.length) dropCombined(); });
  // what teams fill of a part, in one line; what the composer set stays its default, shown in Review's contract
  const partSaid = (p: Part) => (p.open?.length ? `teams fill ${p.open.map(human).join(', ')}` : '');
  const offeringOf = (ref: string) => ref.replace(/^oci:\/\//, '').split('@')[0].split(':')[0].split('/').pop() ?? ref;
</script>

{#snippet fields()}<div class="form" use:form={v}>
  <label class="fld"><span>Name teams see</span><input data-cmb="name" bind:value={name} oninput={() => flow.reset()} autocomplete="off" spellcheck="false" aria-describedby="cmb-bad" aria-invalid={v.invalid('name')}></label>
  <EntityPick kind="team" label="Owner (team)" bind:value={owner} check={ownerCheck} attrs={{ 'data-cmb': 'owner' }} oninput={() => flow.reset()} />
  <p class="ferr" id="cmb-bad" hidden={!v.of('name')} data-cmb-bad>{v.of('name')}</p>
  <p class="ferr" hidden={!v.of('owner')} data-cmb-owner-bad>{v.of('owner')}</p>
</div>{/snippet}

{#if !got}
  <section class="cf-own" aria-labelledby="cf-h" data-cmb-empty>
    <h2 id="cf-h" tabindex="-1">Combine blocks into one offering</h2>
    <p>Teams get one thing to request, such as a monitoring stack with its database, bucket, routes and login.</p>
    <ol class="more"><li>Open a service in the builder.</li><li>Turn on <b>Combine</b> and choose <b>Select blocks</b>.</li><li>Tick two or more blocks, then <b>Combine</b>: they come back here as one offering.</li></ol>
    <div class="actions"><Act action={{ owner: PLATFORM, verb: 'request', what: 'a new offering' }} class="btn primary" href={builderHref({ combine: '1' }, 'catalog')} data-cmb-open="1">Open the service builder</Act></div>
  </section>
{:else}
  <section aria-labelledby="cf-h" data-cmb-from={got.from}>
    <h2 id="cf-h" tabindex="-1">One offering from {got.from}</h2>
    <!-- head and parts (D3): the offering drawn as its head with each part under it; a part says only what it holds -->
    <figure class="cmb-tree" aria-label="{name.trim() || 'The new offering'} and its parts" data-cmb-tree>
      <figcaption class="t1" data-cmb-head>{name.trim() || 'The new offering'}</figcaption>
      <ul class="rows">
        {#each got.parts as p (p.name)}{@const said = partSaid(p)}<li data-cmb-part={p.name}><span class="t1">{p.name}</span> <span class="chip">{offeringOf(p.ref)}</span>{#if said}{' '}<span class="s more" data-cmb-said>{said}</span>{/if}</li>{/each}
      </ul>
    </figure>
    <ChangeFlow {flow} owner={PLATFORM} kind="offering" name={name.trim() || 'the new offering'} home={hrefFor('/build/catalog')} sentences={[]} said={change ? 1 : 0} edit={fields} />
  </section>
{/if}

<style>
  .cmb-tree { margin: 0 0 1rem; }
  .cmb-tree ul { margin-left: 1.25rem; border-left: 2px solid var(--line, #ccc); padding-left: .75rem; }
  .cmb-tree li { overflow-wrap: anywhere; }
</style>
