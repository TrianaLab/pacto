<script>
  // The revision page's figures (SPEC 7): where validation stopped (a Rail of the stages
  // in run order, walked one station at a time, A1b) and where the evidence about it
  // comes from (its sources wired into it in their state's style). Its place among the
  // other revisions is the version history (#600 P37c), not an isometric stack.
  import Figure from './Figure.svelte';
  import Rail from './Rail.svelte';
  import Node from './Node.svelte';
  import HubNode from './HubNode.svelte';
  import { validationModel, evidenceModel } from '../../lib/entityFigures.ts';
  import { countOf, formatCount } from '../../lib/format.ts';
  import { fleetEntityUrl } from '../../lib/router.ts';
  import { elidable } from '../../lib/elide.ts';

  /** @type {{ stages: any[], revision: any, self: string, parts?: string[] }} */
  // parts picks the figures a fold draws: the contract page puts the validation rail in
  // Validation and checks and the evidence in Provenance (#600 P20).
  let { stages, revision, self, parts = ['validation', 'evidence'] } = $props();
  const RAIL_KEY = [
    { glyph: '✓', label: 'Stage passed', tone: 'ok' },
    { glyph: '✕', label: 'Stage failed', tone: 'err' },
    { glyph: '?', label: 'Not verified: the stage could not check everything', tone: 'neutral' },
    { label: 'Hatched with a dashed wire: the stage did not run, never a pass', line: 'proj' },
  ];
  const EVIDENCE_KEY = [
    { label: 'Reported', line: 'obs' }, { label: 'Stale or partial', line: 'stale' }, { label: 'Unavailable', line: 'broken' },
  ];
  const v = $derived(validationModel(stages));
  const ev = $derived(evidenceModel(revision.evidenceSources, revision.evidenceSourceCounts));
  const evc = $derived(revision.evidenceSourceCounts ?? {});
  const evOther = $derived((evc.total ?? 0) - (evc.available ?? 0) - (evc.stale ?? 0) - (evc.partial ?? 0) - (evc.unavailable ?? 0));
  const version = $derived(revision.version || self);
</script>

{#if stages.length && parts.includes('validation')}
  <Figure id="validation" key={RAIL_KEY} testid="revision-validation-figure" question={v.question} alt={v.alt} wires={v.wires} steps={v.steps} walk
    rowMin={v.stations.length * 150} autoplay={v.autoplay} autoKey={v.key}>
    {#snippet stage()}<Rail stations={v.stations} />{/snippet}
    {#snippet caption()}{v.summary}{/snippet}
  </Figure>
{/if}

{#if ev.total && parts.includes('evidence')}
  <Figure id="evidence" key={EVIDENCE_KEY} testid="revision-evidence-figure" narrow question="Where does the evidence about it come from?"
    alt={`${countOf(ev.total, 'source')} report about ${version}: ${formatCount(evc.available ?? 0)} current, ${formatCount((evc.stale ?? 0) + (evc.partial ?? 0))} stale or partial, ${formatCount(evc.unavailable ?? 0)} unavailable.`} wires={ev.wires}>
    {#snippet stage()}
      <div class="evfig">
        <ul class="evfig-s" aria-label="Sources">
          {#each ev.marks as mk (mk.ref.key)}
            <li>
              <span class="evfig-t">
                <a class="id" href={fleetEntityUrl('source', mk.ref.key ?? '')} title={mk.ref.label}><bdi class:fit={elidable(mk.ref.label ?? '')}>{mk.ref.label}</bdi></a>
                <span class="t-meta">{mk.ref.secondary ? `${mk.ref.secondary} · ` : ''}{mk.words}</span>
              </span>
              <Node shape="square" tone={mk.tone} hatch={mk.hatch} glyph={mk.glyph} a={mk.a} m={mk.a} />
            </li>
          {/each}
          {#if ev.more}
            <li>
              <span class="evfig-t"><span data-nofilter>{formatCount(ev.more)} more {ev.more === 1 ? 'source' : 'sources'}</span><span class="t-meta">{ev.restCurrent ? 'all current' : 'not all current'}</span></span>
              <span class="cnt mk" data-a="em" aria-hidden="true">+{formatCount(ev.more)}</span>
            </li>
          {/if}
        </ul>
        <div class="evfig-h"><HubNode kind="revision" a="rv" /><span class="evfig-hl"><b class="id mono" title={version}><bdi class:fit={elidable(version)}>{version}</bdi></b><span class="t-meta">this revision</span></span></div>
      </div>
    {/snippet}
    {#snippet aside()}
      <dl class="facts" data-nofilter>
        <dt>Sources</dt><dd>{formatCount(ev.total)}</dd>
        <dt>Current</dt><dd>{formatCount(evc.available ?? 0)}</dd>
        <dt>Stale or partial</dt><dd>{formatCount((evc.stale ?? 0) + (evc.partial ?? 0))}</dd>
        <dt>Unavailable</dt><dd>{formatCount(evc.unavailable ?? 0)}</dd>
        {#if evOther}<dt>State unknown</dt><dd>{formatCount(evOther)}</dd>{/if}
      </dl>
    {/snippet}
    {#snippet caption()}{countOf(ev.total, 'source')} {ev.total === 1 ? 'reports' : 'report'} this revision or a target that runs it.{evc.unavailable ? ` ${countOf(evc.unavailable, 'source')} ${evc.unavailable === 1 ? 'is' : 'are'} unavailable, so what ${evc.unavailable === 1 ? 'it' : 'they'} would report is unknown.` : ''}{' '}<span class="fig-ref">Solid wire: reported. Dotted: stale or partial. Broken: unavailable.</span>{/snippet}
  </Figure>
{/if}
