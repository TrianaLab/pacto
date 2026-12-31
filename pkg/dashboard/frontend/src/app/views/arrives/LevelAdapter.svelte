<script lang="ts">
  // #/build/offer/<name>/adapter[/<adapter>] (W3 P3, #706 4.2): the adapter level of an offering, its own screen: the
  // adapter each environment binds (one adapter when the address names it), with Change adapter (ImplEdit, ?bind=<env>
  // opens it on that environment).
  import LevelScreen from './LevelScreen.svelte';
  import ImplEdit from './ImplEdit.svelte';
  import { offeringOwner, withFacts, providedBy, type OfferingPage } from '../../data/builder/reads.ts';
  import { stepDownHref, levelOfPath } from '../../kit/kit.ts';
  import { readTone } from '../../data/flows/states.ts';
  import { confOf } from '../../data/flows/reads.ts';
  import type { FocusSpec } from '../../kit/Focus.svelte';
  import type { Route } from '../../router.ts';

  let { page, name, route }: { page: OfferingPage | null; name: string; route: Route } = $props();
  const impl = $derived(page?.d?.entity.implementation);
  const o = $derived(page ? withFacts(page.o, page.facts) : undefined);
  const adapter = $derived(levelOfPath(route.path).adapter);
  const back = $derived(route.query.get('back') ?? ''), from = $derived(route.query.get('from') ?? '');
  const envs = $derived((page?.d?.offering?.availability.byEnvironment ?? []).map((e) => e.environment ?? '').filter(Boolean));
  const rows = $derived(impl ? providedBy(impl).filter((a) => !adapter || a.adapter === adapter) : []);
  const spec = $derived<FocusSpec>({ center: { label: adapter || `Adapters of ${name}`, sub: 'adapter', tone: readTone(rows.length > 0) }, lt: 'Interface', rt: 'Serves',
    left: impl ? [{ label: impl.interface.name, sub: 'interface', href: stepDownHref(name, back, from, 3), edge: { label: 'implements' } }] : [],
    right: rows.map((a) => ({ label: a.where, sub: a.adapter || 'adapter', tone: confOf(a.conf.state)[0], edge: { label: 'serves' } })) });
</script>

<LevelScreen {name} {route} lv={4} {adapter} title={adapter || `Adapters of ${name}`} found={!!o && !!impl && (!adapter || rows.length > 0)} question="Which adapter builds it in each environment?" answer="Each environment binds an adapter, else the default one." {spec}>
  {#if impl && o}<ImplEdit {impl} {name} lv={4} {adapter} bind={route.query.get('bind')} owner={offeringOwner(o)} users={page?.d?.offering ? o.consumers : null} {envs} />{/if}
</LevelScreen>
