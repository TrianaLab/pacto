<script lang="ts">
  // #/build/golden-paths/<name> (#600 M16 phase 13b-2, Build builds, Offerings consumes): Build's page of one golden path,
  // the one place it is changed. It draws the golden path's shell (offerings/ViewGoldenPath) with its editors: Change
  // owner, Retire and Delete, what every service created from it requests (Bundled) and the drafts an agent planned for
  // it. A found template is offered through the create flow's accept. See it as teams see it opens its Offerings page.
  import ViewGoldenPath from '../offerings/ViewGoldenPath.svelte';
  import Bundled from './Bundled.svelte';
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import OwnerEdit from '../entity/OwnerEdit.svelte';
  import { gpDel } from '../../kit/del.ts';
  import type { GoldenPathPage, InferredGoldenPath } from '../../data/api/offerings.ts';
  import type { PlatformMap } from '../../data/api/arrives.ts';
  import type { Fact } from '../../data/fact.svelte.ts';

  let { gp, name, map = null }: { gp: GoldenPathPage | InferredGoldenPath | null; name: string; map?: PlatformMap } = $props();
  const d = $derived(gp && 'd' in gp ? gp.d : null);
  const dels = (kids: string[], created: Fact | null, version: string) => gpDel(name, kids, created, version);
</script>

{#snippet more()}<OwnerEdit kind="golden-path" {name} summary={d?.entity.summary ?? ''} team={d?.service.ownership?.owner ?? ''} menu />{/snippet}
{#snippet drafts()}<PendingDrafts kind="golden-path" {name} />{/snippet}
{#snippet bundled(key: string)}<Bundled {name} gpKey={key} />{/snippet}

<ViewGoldenPath {gp} {name} {map} edit={{ dels, more, drafts, bundled }} />
