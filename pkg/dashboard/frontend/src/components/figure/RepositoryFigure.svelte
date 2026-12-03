<script>
  // The repository page's figure (508-S9): "What does <name> publish, and for whom?".
  // The owners of its services wire into the repository and the repository into the
  // services it publishes; each mark's name opens its page (primary click) and its
  // title previews the full name. The hub's tone is the last plan's, never green for
  // an unknown plan. Ambient: no narration.
  import Figure from './Figure.svelte';
  import Node from './Node.svelte';
  import HubNode from './HubNode.svelte';
  import { repositoryFigureModel, planWord, callerWord } from '../../lib/repositories.ts';
  import { countOf, formatCount, statusTone } from '../../lib/format.ts';
  import { hashForHref, fleetEntityUrl } from '../../lib/router.ts';
  import { elidable } from '../../lib/elide.ts';

  /** @type {{ name: string, facts: any, owners: any[], services: any[], servicesTotal: number }} */
  let { name, facts, owners, services, servicesTotal } = $props();
  const m = $derived(repositoryFigureModel(name, owners ?? [], services ?? [], servicesTotal ?? 0));
  const href = (/** @type {any} */ r) => (r.href ? hashForHref(r.href) : fleetEntityUrl(r.kind, r.key));
  const KEY = [{ label: 'owns or publishes, read from a verified CI signature', tone: 'ok', line: 'obs' }, { label: 'named, but no verified publish', tone: 'neutral', line: 'proj' }];
</script>

<Figure id="repository" testid="repository-figure" question={`What does ${name} publish, and for whom?`} alt={m.alt} wires={m.wires} key={KEY}>
  {#snippet stage()}
    <div class="repofig">
      <div class="repofig-side repofig-own">
        <p class="repofig-lt t-meta" id="repofig-own-l">Owned by</p>
        <ul aria-labelledby="repofig-own-l">
        {#each m.owners as o, k (o.key)}
          <li><Node shape="square" glyph="" a="o{k}" /><a class="id" href={href(o)} title={o.label ?? o.key}><bdi class:fit={elidable(o.label ?? o.key)}>{o.label ?? o.key}</bdi></a></li>
        {:else}
          <li class="t-meta">No known owner</li>
        {/each}
        {#if m.ownersMore}<li class="t-meta" data-nofilter>{formatCount(m.ownersMore)} more {m.ownersMore === 1 ? 'owner' : 'owners'}</li>{/if}
        </ul>
      </div>
      <!-- Wires end on the hub's label block, so they never cross its words. -->
      <div class="repofig-h" data-a="hub">
        <HubNode kind="repository" a="hub-n" />
        <b class="id" title={name}><bdi class:fit={elidable(name)}>{name}</bdi></b>
      </div>
      <div class="repofig-side repofig-svc">
        <p class="repofig-lt t-meta" id="repofig-svc-l">Publishes</p>
        <ul aria-labelledby="repofig-svc-l">
        {#each m.services as s, k (s.key)}
          <li><Node tone={statusTone(s.status)} a="s{k}" /><a class="id" href={href(s)} title={s.label ?? s.key}><bdi class:fit={elidable(s.label ?? s.key)}>{s.label ?? s.key}</bdi></a></li>
        {:else}
          <li class="t-meta">No service you may see</li>
        {/each}
        {#if m.servicesMore > 0}<li class="t-meta" data-nofilter>{formatCount(m.servicesMore)} more {m.servicesMore === 1 ? 'service' : 'services'}</li>{/if}
        </ul>
      </div>
    </div>
  {/snippet}
  {#snippet caption()}
    <span data-nofilter>{name} publishes {countOf(Math.max(servicesTotal ?? 0, services?.length ?? 0), 'service')}{facts?.hiddenServices ? `, and ${countOf(facts.hiddenServices, 'service')} you may not see ${facts.hiddenServices === 1 ? 'is' : 'are'} not named` : ''}. {callerWord(facts?.caller)}; last plan {planWord(facts?.plan?.state)}. Owners are the declared or attested owners of its services.</span>
  {/snippet}
</Figure>
