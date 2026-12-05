<script>
  // The contract page's Provenance, signature and software inventory fold (#600 P20,
  // audit G4 and G11): the signing chain from the declared publish.sign policy to the
  // owner-right check, each station with its state in a glyph and a word; then what the
  // registry reported (BundleProvenance), where the contract publishes, its artifacts as
  // cards and the software inventory as its top licences plus the rest folded into one
  // bar. What no source checked says so, never a pass.
  import BundleProvenance from './BundleProvenance.svelte';
  import Copyable from './Copyable.svelte';
  import CardList from './CardList.svelte';
  import HorizontalBars from './viz/HorizontalBars.svelte';
  import { signChain, licenceBars } from '../lib/contractFacts.ts';
  import { formatCount } from '../lib/format.ts';
  import { formatDate } from '../lib/dateFormat.ts';
  import { df } from '../lib/serviceCore.ts';

  let { revision } = $props();
  const P = 'ProductRevisionDetail';
  const prov = $derived(revision.provenance ?? {});
  const publish = $derived(revision.publish ?? null);
  const sig = $derived(prov.bundle?.signature ?? null);
  const chain = $derived(signChain(publish, prov.bundle));
  const GLYPH = { ok: '✓', warn: '▲', err: '✕', unknown: '?' };
  const sbom = $derived(revision.sbom ?? null);
  const SBOM_FORMATS = { spdx: 'SPDX', cyclonedx: 'CycloneDX' };
  // the format and the specification version the document declares (SPDX 2.3)
  const sbomFormat = $derived([SBOM_FORMATS[sbom?.format] ?? (sbom?.format || 'Unrecognized'), sbom?.version].filter(Boolean).join(' '));
  const sbomDir = $derived(sbom?.format === 'cyclonedx' ? 'sbom/*.cdx.json' : 'sbom/*.spdx.json');
  const lic = $derived(licenceBars(sbom));
  const artifacts = $derived(publish?.artifacts ?? []);
  const PUBLISH_FIELDS = ['publish.bundle', 'publish.deploy', ...['keyless', 'identity', 'issuer', 'key', 'kms', 'transparencyLog'].map((k) => `publish.sign.${k}`), df(P, 'publish.bundle', 'publish.deploy', 'publish.sign')].join(' ');
  const ARTIFACT_FIELDS = ['name', 'type', 'ref', 'build.dockerfile.context', 'build.dockerfile.file', 'build.dockerfile.platforms[]', 'build.command[]', 'sbom', 'scan']
    .map((f) => `publish.artifacts[].${f}`).concat(df(P, 'publish.artifacts')).join(' ');
  const buildWords = (b) => (b?.dockerfile ? `Dockerfile ${b.dockerfile.file || 'Dockerfile'} in ${b.dockerfile.context}` : b?.command?.length ? `command ${b.command.join(' ')}` : 'build detected at publish');
</script>

<div class="cp">
  <ol class="cp-chain" aria-label="How this contract is signed" data-testid="sign-chain" data-field={PUBLISH_FIELDS}>
    {#each chain as s (s.name)}
      <li class="cp-station" data-state={s.state}><span class="cp-k">{s.name}</span><span class="cp-w"><span aria-hidden="true">{GLYPH[s.state]}</span>{' '}<bdi>{s.words}</bdi></span></li>
    {/each}
  </ol>
  {#if sig?.signerRepository || sig?.signerCommit}
    <div class="cp-rows">
      {#if sig.signerRepository}<div class="cp-row"><span class="cp-k">Repository</span><bdi class="cp-v">{sig.signerRepository}</bdi></div>{/if}
      {#if sig.signerCommit}<div class="cp-row"><span class="cp-k">Commit</span><Copyable value={sig.signerCommit} /></div>{/if}
    </div>
  {/if}

  <div class="cp-rows" data-field={df(P, 'provenance.bundle', 'provenance.source', 'provenance.sources', 'provenance.fetchedAt')}>
    {#if prov.source}<div class="cp-row"><span class="cp-k">Primary source</span><span>{prov.source}</span></div>{/if}
    {#if (prov.sources?.count ?? 0) > 0}<div class="cp-row"><span class="cp-k">Seen by</span><span>{prov.sources.items.join(', ')}{prov.sources.truncated ? ` (${formatCount(prov.sources.count)} of ${formatCount(prov.sources.total)})` : ''}</span></div>{/if}
    {#if prov.fetchedAt}<div class="cp-row"><span class="cp-k">Fetched</span><span>{formatDate(prov.fetchedAt)}</span></div>{/if}
  </div>
  <BundleProvenance bundle={prov.bundle ?? null} />

  {#if publish}
    <h3 class="t-subsection-title cp-h">Publishes to</h3>
    <div class="cp-rows">
      <div class="cp-row"><span class="cp-k">Bundle</span><Copyable value={publish.bundle} /></div>
      {#if publish.deploy}<div class="cp-row"><span class="cp-k">Deploys</span><bdi class="cp-v">{publish.deploy}</bdi></div>{/if}
    </div>
    {#if artifacts.length}
      <div data-field={ARTIFACT_FIELDS}>
        <CardList items={artifacts} key={(a) => a.name} label="Artifacts" noun="artifacts" testid="publish-artifacts">
          {#snippet card(a)}
            <div class="cp-card">
              <span class="cp-name"><bdi>{a.name}</bdi> <span class="cp-k">{a.type}</span></span>
              <Copyable value={a.ref} />
              <span class="cp-meta">{[a.build?.dockerfile?.platforms?.join(', '), buildWords(a.build), a.sbom ? `SBOM ${a.sbom}` : 'no SBOM'].filter(Boolean).join(' · ')}</span>
            </div>
          {/snippet}
        </CardList>
      </div>
    {/if}
  {:else}
    <p class="cp-note">The contract declares no publish section.</p>
  {/if}

  {#if sbom}
    <h3 class="t-subsection-title cp-h" data-testid="revision-sbom">Software inventory <span class="t-meta">{formatCount(sbom.packages)} {sbom.packages === 1 ? 'package' : 'packages'} · {sbomFormat}</span></h3>
    <div data-field={df(P, 'sbom.format', 'sbom.licenses', 'sbom.otherLicensed', 'sbom.packages', 'sbom.version')}>
      <HorizontalBars title="Licences" level={4} description="Every package counted once, including those that declare no licence." items={lic.bars} unit="packages" unitOne="package" emptyLabel="This inventory records no packages." />
      {#if lic.rest.length}
        <details class="disclosure" data-testid="sbom-other-licences">
          <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>The {formatCount(lic.rest.length)} other licences</summary>
          <ul class="cp-lic">{#each lic.rest as l (l.license)}<li><bdi>{l.license}</bdi> <span class="cp-meta">{formatCount(l.count)}</span></li>{/each}</ul>
        </details>
      {/if}
      <p class="cp-note">The dashboard keeps only this summary. Read the package list from the bundle's {sbomDir} directory.</p>
    </div>
  {/if}
</div>

<style>
  .cp { display: flex; flex-direction: column; gap: var(--sp-3); min-inline-size: 0; }
  .cp-chain { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: var(--sp-2); }
  .cp-station { display: flex; flex-direction: column; gap: var(--sp-1); padding: var(--sp-2); border: 1px solid var(--c-border); border-radius: var(--radius-sm); flex: 1 1 10rem; min-inline-size: 0; }
  .cp-station[data-state="err"] { border-color: var(--c-err); }
  .cp-station[data-state="err"] .cp-w { color: var(--c-err); }
  .cp-station[data-state="unknown"] .cp-w { color: var(--c-text-3); }
  .cp-w { overflow-wrap: anywhere; min-inline-size: 0; font-size: var(--text-sm); }
  .cp-rows { display: flex; flex-wrap: wrap; gap: var(--sp-2) var(--sp-5); min-inline-size: 0; }
  .cp-row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); min-inline-size: 0; }
  .cp-k { color: var(--c-text-3); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); }
  .cp-v, .cp-name, .cp-meta { overflow-wrap: anywhere; min-inline-size: 0; }
  .cp-meta, .cp-note { color: var(--c-text-3); font-size: var(--text-sm); }
  .cp-note { margin: 0; }
  .cp-h { margin: 0; }
  .cp-card { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; }
  .cp-lic { list-style: none; margin: var(--sp-1) 0 0; padding: 0; display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-3); font-size: var(--text-sm); }
</style>
