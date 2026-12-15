<script lang="ts">
  import type { Component } from 'svelte';
  import { plural } from '../../kit/kit.ts';
  import NotFound from '../../kit/NotFound.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import NotYet from '../../NotYet.svelte';
  // The entity area's page: the entity page for the answer, the search list when a name names more than one
  // entity, or the not-found state.
  import ViewService from './ViewService.svelte';
  import ViewInferred from './ViewInferred.svelte';
  import ViewContributed from './ViewContributed.svelte';
  import ViewContract from './ViewContract.svelte';
  import ViewTarget from './ViewTarget.svelte';
  import ViewExternal from './ViewExternal.svelte';
  import ViewOwner from './ViewOwner.svelte';
  import ViewPerson from './ViewPerson.svelte';
  import ViewDomain from './ViewDomain.svelte';
  import ViewCluster from './ViewCluster.svelte';
  import ViewCreated from './ViewCreated.svelte';
  import { createdNamed } from '../../data/created.ts';
  import Crumb from '../../kit/Crumb.svelte';
  import type { ProductEntityRef } from '../../../lib/api.ts';
  import type { EntityModel } from '../../data/api/entity.ts';
  import { appHref } from '../../router.ts';
  type Props = { noun: string; name: string; model?: EntityModel; candidates?: ProductEntityRef[]; missing?: boolean };
  let { noun, name, model, candidates = [], missing }: Props = $props();
  // each answer's view, by its kind: a view whose props do not take its kind's model does not compile
  type Drawn = Exclude<EntityModel, { kind: 'nocontract' }>;
  const VIEWS: { [K in Drawn['kind']]: Component<{ m: Extract<Drawn, { kind: K }> }> } = {
    service: ViewService, inferred: ViewInferred, contributed: ViewContributed, contract: ViewContract, target: ViewTarget, external: ViewExternal,
    owner: ViewOwner, person: ViewPerson, domain: ViewDomain, cluster: ViewCluster,
  };
  // the one view for this answer; TypeScript cannot pair a union of views with a union of models, so the pairing the
  // map above checks is widened here
  const drawn = $derived(model && model.kind !== 'nocontract' ? { V: VIEWS[model.kind] as Component<{ m: Drawn }>, m: model } : null);
  // a service this tab just created that nothing runs yet: its page opens with the confirmation and the next step
  // (cold test 2, C12), and the fleet's own sections below it
  const fresh = $derived(noun === 'service' && model?.kind === 'service' && (model.undelivered || !model.targets.length) ? createdNamed(name) : null);
  const href = (e: ProductEntityRef) => appHref(e.href, { parentService: e.parentService ?? e.label });
</script>

{#if missing}<NotYet />
{:else if drawn}{#if fresh}<ViewCreated c={fresh} banner />{/if}<drawn.V m={drawn.m} />
{:else if model?.kind === 'nocontract'}<Crumb parts={[[name, '#/services/' + encodeURIComponent(name)], ['Contract']]} /><PageHeader title="{name} has no contract yet" /><div class="empty"><b>No contract describes {name}</b>Pacto infers it from what runs. Declare it to publish its first contract.<a class="btn primary" href="#/services/{encodeURIComponent(name)}?declare=1">Describe it in a contract</a></div>
{:else if candidates.length}<Crumb parts={[[name]]} /><PageHeader title="{plural(candidates.length, 'entity', 'entities')} named {name}" /><ul class="rows" aria-label="Entities named {name}">{#each candidates as e (e.key)}<li><a class="t1" href={href(e)}>{e.label}</a><span class="s">{e.secondary ?? e.kind}</span></li>{/each}</ul>
{:else if noun === 'service' && createdNamed(name)}<ViewCreated c={createdNamed(name)!} />
{:else}<NotFound kind={noun[0].toUpperCase() + noun.slice(1)} {name} />{/if}
