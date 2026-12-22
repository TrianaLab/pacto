<script lang="ts">
  // #/build/offer/<name> (#600 M16 phase 13b-2, Build builds, Offerings consumes): Build's page of one offering, the one
  // place it is changed. It draws the offering's shell (offerings/ViewOffering, the same tabs Overview | How it is built |
  // History) with its editors: Change owner, Retire and Delete, Offer it for one found running (?accept=1 opens it), the
  // binding of each environment with the interface's and each adapter's actions (ImplEdit, ?bind=<env> opens it), where
  // teams can use it, the drafts an agent planned for it and its owner's to do rail. See it as teams see it opens its Offerings page.
  import type { Snippet } from 'svelte';
  import ViewOffering from '../offerings/ViewOffering.svelte';
  import TodoRail from '../../kit/TodoRail.svelte';
  import { PLATFORM, canChange } from '../../../lib/session.svelte.ts';
  import ImplEdit from './ImplEdit.svelte';
  import AvailEdit from './AvailEdit.svelte';
  import Fold from '../../kit/Fold.svelte';
  import Declare from '../../kit/Declare.svelte';
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import OwnerEdit from '../entity/OwnerEdit.svelte';
  import { offeringDelItems } from '../../kit/del.ts';
  import { plural } from '../../kit/kit.ts';
  import { withFacts, offeringOwner, type OfferingPage } from '../../data/api/offerings.ts';
  import type { PlatformMap } from '../../data/api/arrives.ts';
  import type { Route } from '../../router.ts';

  let { page, name, route, map = null, mine = null }: { page: OfferingPage | null; name: string; route: Route; map?: PlatformMap; mine?: Set<string> | null } = $props();
  const o = $derived(page ? withFacts(page.o, page.facts) : undefined);
  const inferred = $derived(o?.prov === 'inferred');
  const users = $derived([...new Set((page?.d?.offering?.consumers.items ?? []).map((c) => c.consumer.label))]);
  const envs = $derived(page?.d?.offering?.availability.byEnvironment ?? []);
  const dels = $derived(o && !inferred ? offeringDelItems(o.n, o.v, users) : []);
  // the one ownership selector (cold test 11 C23): the header, Change owner and every How it is built control read this team
  const owner = $derived(o ? offeringOwner(o) : PLATFORM);
</script>

{#snippet primary()}{#if o && inferred}<Declare serviceKey={o.key} {name} kind="offering" primary auto={route.query.get('accept') === '1'} />{/if}{/snippet}
{#snippet more()}{#if o && !inferred}<OwnerEdit kind="offering" name={o.n} summary={o.summary ?? ''} team={owner} menu />{/if}{/snippet}
{#snippet drafts()}<PendingDrafts kind="offering" {name} />{/snippet}
{#snippet impl(i: NonNullable<NonNullable<OfferingPage['d']>['entity']['implementation']>, asks: string, lv: number)}<ImplEdit impl={i} {lv} {name} bind={route.query.get('bind')} {asks} {owner} users={page?.d?.offering ? page.d.offering.consumers.total ?? users.length : null} envs={envs.map((e) => e.environment)} />{/snippet}
<!-- its owner's slice of the to do list beside the drawing: what the offering, or a service's request of it, needs -->
{#snippet todo(fig: Snippet)}<TodoRail of={{ name, keep: (x) => x.svc === name || x.raw?.provider?.label === name }} drawing={fig} />{/snippet}
{#snippet avail()}<div class="folds"><Fold id="off-avail" title="Where teams can use it">{#snippet summary()}{plural(envs.length, 'environment')} now; changes go through the platform map draft{/snippet}<AvailEdit {name} {map} /></Fold></div>{/snippet}

<ViewOffering {page} {name} {route} {mine} edit={{ dels, primary, more, drafts, impl, avail, todo: o && canChange(owner) ? todo : undefined }} />
