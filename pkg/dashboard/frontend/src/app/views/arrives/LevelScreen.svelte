<script lang="ts">
  // W3 P3 (#706 4.2), the shell of one level below an offering, each level its own screen: the trail down from the
  // offering (stepDownCrumb), the level's own title and badge (LEVEL_OF, the route map), its object drawn in the same
  // isometric scene (focusScene: the level above on one side, the level below on the other), and "How is this made?" one
  // level down (StepDown). One [data-level] root per page; the body is the level's own editor.
  import type { Snippet } from 'svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import StepDown from '../../kit/StepDown.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus, { type FocusSpec } from '../../kit/Focus.svelte';
  import NotFound from '../../kit/NotFound.svelte';
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import { LEVEL_OF } from '../../kit/BuildLevel.svelte';
  import { DOOR_TITLE } from '../../kit/doors.ts';
  import { focusScene } from '../../iso/scenes.ts';
  import { stepDownCrumb, stepDownHref } from '../../kit/kit.ts';
  import type { Route } from '../../router.ts';

  type Props = { name: string; route: Route; lv: 3 | 4 | 5; adapter?: string; title: string; found: boolean; question: string; answer: string; spec: FocusSpec; children: Snippet };
  let { name, route, lv, adapter = '', title, found, question, answer, spec, children }: Props = $props();
  const kind = $derived((['interface', 'adapter', 'producer'] as const)[lv - 3]);
  const back = $derived(route.query.get('back') ?? ''), from = $derived(route.query.get('from') ?? '');
</script>

{#if !found}<NotFound kind="Offering" {name} back={[DOOR_TITLE.catalog, '#/build/catalog']} />
{:else}<div data-level={lv}>
  <Crumb parts={[['Build', '#/build'], ...stepDownCrumb(route.query, name, lv, adapter)]} />
  <PageHeader {title} drafts={false}>{#snippet sub()}{LEVEL_OF[kind][1]} of {name}{/snippet}</PageHeader>
  <div class="lv-bar" data-lv-bar={lv}><StepDown n={lv} what={title} href={lv < 5 ? stepDownHref(name, back, from, lv + 1) : ''} /></div>
  <Fig {question} {answer} iso={{ label: `${title}, ${LEVEL_OF[kind][1]} of ${name}`, build: () => focusScene(spec, kind === 'producer' ? 'producer' : null) }}><Focus {spec} /></Fig>
  {@render children()}
  <!-- the drafts proposed for the offering, whichever level they change, so a proposal sent here is listed where it was made -->
  <PendingDrafts kind="offering" {name} />
</div>{/if}

<style>
  .lv-bar { position: sticky; inset-block-start: calc(var(--navbar-h) + var(--story-bar, 0px)); z-index: var(--z-sticky); background: var(--c-bg); padding-block: var(--sp-1); }
</style>
