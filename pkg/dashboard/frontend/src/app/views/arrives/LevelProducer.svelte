<script lang="ts">
  // #/build/offer/<name>/producer (W3 P3, #706 4.2): the producer and scope level of an offering, its own screen: the cloud
  // accounts its claims may reach (ImplEdit, Change allowed cloud accounts) and the producers that make it (Producers).
  import LevelScreen from './LevelScreen.svelte';
  import ImplEdit from './ImplEdit.svelte';
  import { offeringOwner, withFacts, providedBy, type OfferingPage } from '../../data/builder/reads.ts';
  import { stepDownHref } from '../../kit/kit.ts';
  import type { FocusSpec } from '../../kit/Focus.svelte';
  import type { Route } from '../../router.ts';

  let { page, name, route }: { page: OfferingPage | null; name: string; route: Route } = $props();
  const impl = $derived(page?.d?.entity.implementation);
  const o = $derived(page ? withFacts(page.o, page.facts) : undefined);
  const back = $derived(route.query.get('back') ?? ''), from = $derived(route.query.get('from') ?? '');
  const accs = $derived(impl?.allowedAccounts ?? []);
  const adapters = $derived(impl ? [...new Set(providedBy(impl).map((a) => a.adapter).filter(Boolean))] : []);
  const spec = $derived<FocusSpec>({ center: { label: `Producer and scope of ${name}`, sub: 'producer and scope', tone: 'ok' }, lt: 'Adapters', rt: 'Cloud accounts',
    left: adapters.map((a) => ({ label: a, sub: 'adapter', href: stepDownHref(name, back, from, 4, a), edge: { label: 'runs on' } })),
    right: accs.length ? accs.map((a) => ({ label: a, sub: 'cloud account', edge: { label: 'may reach' } })) : [{ label: 'Every account', sub: "its producers' identities name", edge: { label: 'may reach' } }] });
</script>

<LevelScreen {name} {route} lv={5} title="Producer and scope of {name}" found={!!o && !!impl} question="Where may it create resources?" answer="Its producers create them in the cloud accounts it allows." {spec}>
  {#if impl && o}<ImplEdit {impl} {name} lv={5} owner={offeringOwner(o)} />{/if}
  <!-- the producers have one home (R4-32): Build › The catalog's Producers and their scope, linked here -->
  <p class="more" data-lvp-producers><a href="#/build/catalog?open=producers">Producers and their scope</a>: what makes it and the cloud identity each creates resources with.</p>
</LevelScreen>
