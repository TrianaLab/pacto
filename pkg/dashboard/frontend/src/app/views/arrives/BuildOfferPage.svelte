<script lang="ts">
  // #/build/offer/<name> (#600 M16 phase 13b-2, Build builds, Offerings consumes): Build's page of one offering, the one
  // place it is changed. It draws the offering's shell (offerings/ViewOffering, the same tabs Overview | How it is built |
  // History) with its editors: Change owner, Retire and Delete, Offer it for one found running (?accept=1 opens it), the
  // binding of each environment with the interface's and each adapter's actions (ImplEdit, ?bind=<env> opens it), where
  // teams can use it, the drafts an agent planned for it and its owner's to do rail. See it as teams see it opens its Offerings page.
  import type { Snippet } from 'svelte';
  import ViewOffering from '../offerings/ViewOffering.svelte';
  import TodoRail from '../../kit/TodoRail.svelte';
  import { PLATFORM, canAct, objRef, when } from '../../data/builder/perm.ts';
  import OfferDefaults from './OfferDefaults.svelte';
  import AvailEdit from './AvailEdit.svelte';
  import Fold from '../../kit/Fold.svelte';
  import Act from '../../kit/Act.svelte';
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import OwnerEdit from '../entity/OwnerEdit.svelte';
  import { offeringDelItems } from '../../kit/del.ts';
  import { plural } from '../../kit/kit.ts';
  import { withFacts, offeringOwner, cfAcceptHref, type OfferingPage } from '../../data/builder/reads.ts';
  import type { PlatformMap } from '../../data/builder/reads.ts';
  import type { Route } from '../../router.ts';
  import { readPending } from '../../data/builder/drafts.ts';
  import { W } from '../../kit/words.ts';
  import { waitingOfferings } from '../../data/builder/catalog.ts';
  import { live } from '../../../lib/live.svelte.ts';

  let { page, name, route, map = null, mine = null }: { page: OfferingPage | null; name: string; route: Route; map?: PlatformMap; mine?: Set<string> | null } = $props();
  const o = $derived(page ? withFacts(page.o, page.facts) : undefined);
  const inferred = $derived(o?.prov === 'inferred');
  // the old Offer it address (?accept=1) lands on the one flow, the offer wizard with the found offering picked
  $effect(() => { if (inferred && route.query.get('accept') === '1') location.replace(cfAcceptHref('offer', name)); });
  const users = $derived([...new Set((page?.d?.offering?.consumers.items ?? []).map((c) => c.consumer.label))]);
  // the environments teams can use it in, by name (#706: a summary joins names, never the availability rows)
  const envs = $derived((page?.d?.offering?.availability.byEnvironment ?? []).map((e) => e.environment));
  const dels = $derived(o && !inferred ? offeringDelItems(o.n, o.v, users) : []);
  // the one ownership selector (cold test 11 C23): the header, Change owner and every How it is built control read this team
  const owner = $derived(o ? offeringOwner(o) : PLATFORM);
  // the editors are drawn once the answer allows them; while it loads the page reads as it is, nothing said refused (RC85)
  const may = $derived(!!o && when(canAct(objRef('offering', name), 'blockPublish'), { loading: false, allowed: true, refused: false }));
  // R9-09 (RC03): a found offering already proposed waits for review (the one drafts read): it is never offered again
  let waits = $state('');
  $effect(() => { void live.tick; const n = name; let on = true; void readPending().then((l) => { if (on) waits = waitingOfferings(l).get(n) ?? ''; }); return () => { on = false; }; });
</script>

<!-- Offer it is the one accept path of a found offering (U42), for every person: off team platform it saves a draft they sign -->
{#snippet primary()}{#if o && inferred}{#if waits}<p class="more" data-offer-waiting={name}>Proposed, not published: it {waits}. <a href="#pd-h-offering">See it in {W.pendingDrafts}</a></p>{:else}<!-- R17-12 (RC101): offering a found offering is the offer wizard, the found offering picked, its environments step included: one flow, never a drawer of its own --><Act action={{ ref: objRef('offering', name), verb: 'declare', what: name }} class="btn primary" href={cfAcceptHref('offer', name)} data-offer-accept={name}>Offer it</Act>{/if}{/if}{/snippet}
{#snippet more()}{#if o && !inferred}<OwnerEdit kind="offering" name={o.n} summary={o.summary ?? ''} team={owner} contacts={page?.owner?.contacts} truncated={page?.owner?.contactsTruncated} menu />{/if}{/snippet}
{#snippet drafts()}<PendingDrafts kind="offering" {name} />{/snippet}
<!-- D2 (#706 4.2): the offering's own level: its defaults and limits for teams; the adapters, the interface and the producer
     and scope are the screens below it (W3 P3) -->
{#snippet defaults(i: NonNullable<NonNullable<OfferingPage['d']>['entity']['implementation']>)}<OfferDefaults impl={i} {name} {owner} envs={envs.filter((e): e is string => !!e)} />{/snippet}
<!-- its owner's slice of the to do list beside the drawing: what the offering, or a service's request of it, needs -->
{#snippet todo(fig: Snippet)}<TodoRail of={{ name, scope: { service: name }, keep: (x) => x.svc === name || x.raw?.provider?.label === name }} drawing={fig} />{/snippet}
{#snippet avail()}<div class="folds"><Fold id="off-avail" title="Where teams can use it">{#snippet summary()}{envs.length ? `${envs.slice(0, 3).join(', ')}${envs.length > 3 ? ' and more' : ''} now` : 'nowhere yet'}; changes go through the platform map draft{/snippet}<AvailEdit {name} {map} /></Fold></div>{/snippet}

<!-- view only (flow audit C1): who may not change the offering gets no editor of its own, from the one permission check (canAct);
     Change owner and How it is built stay, as proposals to the owning team (cold test 11 B5) -->
<ViewOffering {page} {name} {route} {mine} edit={may ? { dels, primary, more, drafts, defaults, avail, todo } : { dels, more, drafts, defaults, primary }} />
