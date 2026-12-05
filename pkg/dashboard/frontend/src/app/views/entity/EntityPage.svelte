<script lang="ts">
  import { plural } from '../../kit/kit.ts';
  // The entity area's page: the ported mockup page for the answer, the search list when a name names more than one
  // entity, or the mockup's not-found state.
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
  import ViewOwners from './ViewOwners.svelte';
  import ViewDomains from './ViewDomains.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import type { ProductEntityRef } from '../../../lib/api.ts';
  type Props = { noun: string; name: string; model?: { kind: string }; candidates?: ProductEntityRef[]; notyet?: string };
  let { noun, name, model, candidates = [], notyet }: Props = $props();
  const href = (e: ProductEntityRef) => '#' + (e.href ?? '').replace(/^\/fleet/, '').replace(/^\/revisions\/.*/, '/services/' + encodeURIComponent(e.parentService ?? e.label));
</script>

{#if notyet}<div class="empty" data-port="pending"><b>This page is not on the new dashboard yet</b><a href={notyet}>Open it on the current dashboard</a></div>
{:else if model?.kind === 'service'}<ViewService m={model as never} />
{:else if model?.kind === 'inferred'}<ViewInferred m={model as never} />
{:else if model?.kind === 'contributed'}<ViewContributed m={model as never} />
{:else if model?.kind === 'contract'}<ViewContract m={model as never} />
{:else if model?.kind === 'target'}<ViewTarget m={model as never} />
{:else if model?.kind === 'external'}<ViewExternal m={model as never} />
{:else if model?.kind === 'owner'}<ViewOwner m={model as never} />
{:else if model?.kind === 'person'}<ViewPerson m={model as never} />
{:else if model?.kind === 'domain'}<ViewDomain m={model as never} />
{:else if model?.kind === 'cluster'}<ViewCluster m={model as never} />
{:else if model?.kind === 'owners'}<ViewOwners m={model as never} />
{:else if model?.kind === 'domains'}<ViewDomains m={model as never} />
{:else if model?.kind === 'nocontract'}<Crumb parts={[[name, '#/services/' + encodeURIComponent(name)], ['Contract']]} /><div class="ph"><h1>{name} has no contract yet</h1></div><div class="empty"><b>No contract describes {name}</b>Pacto infers it from what runs. Declare it to publish its first contract.<a class="btn primary" href="#/services/{encodeURIComponent(name)}?declare=1">Declare it</a></div>
{:else if candidates.length}<Crumb parts={[[name]]} /><div class="ph"><h1>{plural(candidates.length, 'entity', 'entities')} named {name}</h1></div><ul class="rows" aria-label="Entities named {name}">{#each candidates as e (e.key)}<li><a class="t1" href={href(e)}>{e.label}</a><span class="s">{e.secondary ?? e.kind}</span></li>{/each}</ul>
{:else}<Crumb parts={[[name]]} /><div class="ph"><h1>{noun[0].toUpperCase() + noun.slice(1)} not found</h1></div><div class="empty"><b>No {noun} named {name}</b>It may have been removed, or your permissions hide it. Check the name, or search for it from the top bar.</div>{/if}
