<script lang="ts">
  // From blocks you combined (maintainer, 2026-12-17: composing blocks from the dashboard, discoverable without help): the
  // blocks a person selected in the service builder (Shift-click, then Combine into one offering) become one block
  // teams can request. The selected boxes are its blocks, what one uses of another stays as it was drawn, the values set are
  // its defaults and the fields left open are what teams fill. Publishing is the same block plan and Review and publish as
  // any block: a new workload-less service with a copy of each block, which a golden path offers to teams (or a service of
  // your own). Arrived with nothing selected (the Build home card, the palette, a golden path's Your own), it says how to
  // select and opens the builder.
  import ChangeFlow, { type Sentence } from '../../kit/ChangeFlow.svelte';
  import Waiting from '../../kit/Waiting.svelte';
  import EntityPick from '../../kit/EntityPick.svelte';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import { catalogWithFacts, withEntries, type Off } from '../../data/builder/reads.ts';
  import { actor } from '../../../lib/session.svelte.ts';
  import { andList } from '../../kit/kit.ts';
  import { validation, required, form } from '../../kit/validation.ts';
  import Act from '../../kit/Act.svelte';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import { changesOf, combinedWords, renamedCanvas, readCombined } from './canvas.ts';
  import { FieldCheck, ruleCheck } from '../../kit/fieldCheck.svelte.ts';
  import { builderHref } from '../../kit/doors.ts';
  import { hrefFor } from '../../router.ts';

  const got = readCombined();
  let name = $state(got?.canvas.scope ?? '');
  // the owner the selection carried (its service's served owner), else the one the server proposes (self.owner); a person
  // with several teams chooses
  let owner = $state(got?.canvas.nodes.find((n) => n.kind === 'service')?.owner || actor().owner);
  // what it becomes is asked once, here at publish: offered to teams (a golden path new services start from) or yours
  let offer = $state(true);
  let offs = $state<Off[] | null>(null);
  $effect(() => {
    if (!got) return;
    const used = new Set(got.canvas.nodes.map((n) => n.offering));
    void catalogWithFacts().then(async (ct) => { const list = (ct?.offerings ?? []) as Off[]; offs = await Promise.all(list.map((o) => (used.has(o.n) ? withEntries(o).then((x) => x ?? o) : o))); }, () => (offs = []));
  });
  const cc = $derived(got ? renamedCanvas(got.canvas, name.trim()) : null);
  const words = $derived(cc && offs ? combinedWords(cc) : null);
  // R15-forms (RC05): the name and the owner are judged by the server's field rules (the one validator), never here; the
  // owner field says itself when it names no team Pacto reads, and until both pass nothing plans
  const nameCheck = new FieldCheck(() => ruleCheck('name', 'service', name.trim(), 'name', { new: true }));
  const ownerCheck = new FieldCheck(() => (owner.trim() ? ruleCheck('entity', 'team', owner.trim(), 'v') : null));
  const v = $derived(validation([...nameCheck.rules, ...ownerCheck.rules, required('owner', owner, 'the team that owns it')]));
  const planned = $derived(cc && offs && v.ok ? changesOf({ ...cc, nodes: cc.nodes.map((n) => (n.kind === 'service' ? { ...n, owner: owner.trim() } : n)) }, offs, {}) : null);
  const flow = createBlockFlow(() => planned?.now ?? [], { set: true, then: () => (planned?.later ?? []).map((c) => (offer ? { ...c, edit: { ...(c.edit as object), template: {} } } : c)) });
  const sentences = $derived<Sentence[]>(!cc || !words ? [] : [
    { text: `Create ${name.trim()}, owned by ${owner.trim()}, a service that runs no workload` },
    ...words.blocks.map((b) => ({ text: `Add ${b} with the values you set` })),
    ...(offer ? [{ text: `Offer ${name.trim()} to teams: a new service starts from it as a golden path` }] : []),
  ]);
</script>

{#snippet fields()}<div class="form" use:form={v}>
  <label class="fld"><span>Name teams see</span><input data-cmb="name" bind:value={name} oninput={() => flow.reset()} autocomplete="off" spellcheck="false" aria-describedby="cmb-bad" aria-invalid={v.invalid('name')}></label>
  <EntityPick kind="team" label="Owner (team)" bind:value={owner} check={ownerCheck} attrs={{ 'data-cmb': 'owner' }} oninput={() => flow.reset()} />
  <fieldset class="fld" data-cmb="becomes"><legend>What it becomes</legend>
    <label class="chk"><input type="radio" name="cmb-becomes" checked={offer} onchange={() => { offer = true; flow.reset(); }} data-cmb-offer="1"> Offer it to teams: new services start from it, as a golden path</label>
    <label class="chk"><input type="radio" name="cmb-becomes" checked={!offer} onchange={() => { offer = false; flow.reset(); }} data-cmb-offer="0"> Use it yourself: one new service with these blocks</label>
  </fieldset>
  <p class="ferr" id="cmb-bad" hidden={!v.of('name')} data-cmb-bad>{v.of('name')}</p>
  <p class="ferr" hidden={!v.of('owner')} data-cmb-owner-bad>{v.of('owner')}</p>
</div>{/snippet}

{#if !got}
  <section class="cf-own" aria-labelledby="cf-h" data-cmb-empty>
    <h2 id="cf-h" tabindex="-1">Combine blocks into one offering</h2>
    <p>Teams get one thing to request, such as a monitoring stack with its database, bucket, routes and login.</p>
    <ol class="more"><li>Open a service in the builder.</li><li>Shift-click two or more of the blocks it uses.</li><li>Choose <b>Combine into one offering</b>: they come back here as one block.</li></ol>
    <div class="actions"><Act action={{ owner: PLATFORM, verb: 'request', what: 'a new offering' }} class="btn primary" href={builderHref({ combine: '1' }, 'catalog')} data-cmb-open="1">Open the service builder</Act></div>
  </section>
{:else}
  <section aria-labelledby="cf-h" data-cmb-from={got.from}>
    <h2 id="cf-h" tabindex="-1">From blocks you combined</h2>
    {#if !words}<Waiting say="Reading the catalog…" />
    {:else}
      <p data-cmb-blocks>From {got.from}: {andList(words.blocks)}.</p>
      <ul class="rows" aria-label="What it is made of">
        {#each words.uses as u (u)}<li data-cmb-use><span class="t1">{u}</span><span class="s more">kept as you drew it</span></li>{/each}
        <li data-cmb-defaults><span class="t1">The values you set</span><span class="s more">the defaults teams start from</span></li>
        <li data-cmb-open><span class="t1">The fields you left open</span><span class="s more">what teams fill when they request it</span></li>
      </ul>
      <ChangeFlow {flow} owner={PLATFORM} kind="service" name={name.trim() || 'the new block'} home={hrefFor('/build/catalog')} {sentences} edit={fields} />
      <!-- what the round after the create refused (the edit that adds the blocks), said where the result is: the service exists, its blocks wait -->
      {#if flow.refused && flow.published.length}<p class="callout warn" role="alert" data-cmb-refused={flow.refused.code}>{flow.refused.message}</p>{/if}
    {/if}
  </section>
{/if}
