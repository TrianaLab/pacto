<script lang="ts">
  // From blocks you combined (maintainer, 2026-12-17: composing blocks from the dashboard, discoverable without help): the
  // blocks a person selected in the service builder (Shift-click, then Combine into one offering) become one block
  // teams can request. Publishing is ONE block change (a blank new service with the selected blocks, their attachments
  // and, offered, its golden path) planned and published like any block: its plan says what it holds and what uses what
  // (plan.says), and the Review states those sentences alone (review-from-plan). Arrived with nothing selected (the Build
  // home card, the palette, a golden path's Your own), it says how to select and opens the builder.
  import ChangeFlow, { type Sentence } from '../../kit/ChangeFlow.svelte';
  import EntityPick from '../../kit/EntityPick.svelte';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import { scope as reader } from '../../kit/scope.ts';
  import { andList } from '../../kit/kit.ts';
  import { validation, required, form } from '../../kit/validation.ts';
  import Act from '../../kit/Act.svelte';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import { readCombined } from './canvas.ts';
  import { FieldCheck, ruleCheck } from '../../kit/fieldCheck.svelte.ts';
  import { builderHref } from '../../kit/doors.ts';
  import { hrefFor } from '../../router.ts';
  import type { BlockChangeBody } from '../../../lib/api.ts';

  const got = readCombined();
  let name = $state(got?.name ?? '');
  // the owner the selection carried (its service's served owner), else the one owner default (/api/me owner, scope.owner);
  // a person no single team decides for chooses
  let owner = $state(got?.owner || reader.owner);
  // what it becomes is asked once, here at publish: offered to teams (a golden path new services start from) or yours
  let offer = $state(true);
  // R15-forms (RC05): the name and the owner are judged by the server's field rules (the one validator), never here; the
  // owner field says itself when it names no team Pacto reads, and until both pass nothing plans
  const nameCheck = new FieldCheck(() => ruleCheck('name', 'service', name.trim(), 'name', { new: true }));
  const ownerCheck = new FieldCheck(() => (owner.trim() ? ruleCheck('entity', 'team', owner.trim(), 'v') : null));
  const v = $derived(validation([...nameCheck.rules, ...ownerCheck.rules, required('owner', owner, 'the team that owns it')]));
  // the one change: a blank new service with the selected blocks set on it, and its golden path when it is offered
  const change = $derived<BlockChangeBody | null>(got && v.ok ? { kind: 'service', name: name.trim(), owner: owner.trim(), start: { scratch: got.domain ? { domain: got.domain } : {} },
    edit: { ...got.edit, ...(offer ? { template: {} } : {}) }, origin: 'canvas' } as BlockChangeBody : null);
  const flow = createBlockFlow(() => (change ? [change] : []), { set: true });
  // the Review's sentences are the plan's own (plan.says); before it is planned the change is named once, as what Review plans
  const said = $derived(flow.plans.flatMap((p) => p.plan?.says ?? []));
  const sentences = $derived<Sentence[]>(!change ? [] : said.length ? said.map((text) => ({ text, of: change.name })) : [{ text: `Combine ${andList(got!.blocks)} into ${change.name}`, of: change.name }]);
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
    <p data-cmb-blocks>From {got.from}: {andList(got.blocks)}.</p>
    <ul class="rows" aria-label="What it is made of">
      <li data-cmb-defaults><span class="t1">The values you set</span><span class="s more">the defaults teams start from</span></li>
      <li data-cmb-open><span class="t1">The fields you left open</span><span class="s more">what teams fill when they request it</span></li>
    </ul>
    <ChangeFlow {flow} owner={PLATFORM} kind="service" name={name.trim() || 'the new block'} home={hrefFor('/build/catalog')} {sentences} edit={fields} />
  </section>
{/if}
