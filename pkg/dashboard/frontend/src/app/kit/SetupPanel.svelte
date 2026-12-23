<script lang="ts" module>
  import type { BlockDetail } from '../../lib/api.ts';
  // The setup as pacto block get --setup prints it: the steps, the agent prompt and the post-setup check. Copy all gives
  // exactly this text, so the page and the terminal never disagree.
  export const setupText = (d: Pick<BlockDetail, 'steps' | 'agentPrompt' | 'readiness'>) =>
    (d.steps ?? '') + (d.agentPrompt ? `\nAgent prompt:\n${d.agentPrompt}` : '') + (d.readiness?.length ? `\nPost-setup check: readiness ${d.readiness.join(', ')}\n` : '');
  const PROVS: Record<string, string> = { aws: 'AWS', gcp: 'Google Cloud', azure: 'Azure', generic: 'Generic' };
  const PROV_KEY = 'pacto-setup-prov';
</script>

<script lang="ts">
  // setupPanel() (#600, C0 F14/F18): how to set a block up, one tab per provider its bundle ships steps for,
  // read from GET /api/block/get?detail=setup (the kernel's one setup loader). Steps are shown as text, never as markup.
  // The post-setup check names the readiness claims; whether they hold is unknown until their evidence arrives.
  import { api } from '../../lib/api.ts';
  import { copyText } from '../ui.svelte.ts';
  import Cli from './Cli.svelte';
  let { ref, tool = '' }: { ref: string; tool?: string } = $props();
  let provs = $state<string[] | null>(null);
  let prov = $state('');
  let doc = $state<BlockDetail | null>(null);
  let failed = $state('');
  $effect(() => {
    const r = ref; provs = null; doc = null; failed = '';
    api.blockGet({ ref: r }).then((s) => {
      provs = s.setup ?? [];
      let saved = ''; try { saved = localStorage.getItem(PROV_KEY) ?? ''; } catch { /* storage off */ }
      prov = provs.includes(saved) ? saved : provs[0] ?? '';
    }).catch(() => (provs = []));
  });
  $effect(() => {
    const p = prov; if (!p) return;
    doc = null; failed = '';
    api.blockGet({ ref, detail: 'setup', provider: p }).then((d) => (doc = d)).catch((e) => (failed = String(e?.message ?? e)));
  });
  const pick = (p: string) => { prov = p; try { localStorage.setItem(PROV_KEY, p); } catch { /* storage off: this page only */ } };
</script>

{#if provs?.length}
  <section class="card setup" data-setup={ref} aria-labelledby="su-h"><div class="su-h"><h2 class="h4" id="su-h">Set up{tool ? ` · ${tool}` : ''}</h2><span class="seg" role="group" aria-label="Provider">{#each provs as p (p)}<button type="button" class="segb" data-su-prov={p} aria-pressed={p === prov} onclick={() => pick(p)}>{PROVS[p] ?? p}</button>{/each}</span></div>
    {#if doc}
      <ol class="su-steps"><li><span class="t1">Steps on {PROVS[prov] ?? prov}</span><div class="su-cmd"><pre class="code">{doc.steps}</pre><button type="button" class="btn sm" data-su-copy aria-label="Copy: steps on {PROVS[prov] ?? prov}" onclick={() => copyText(doc!.steps ?? '', 'Copied the steps')}>Copy</button></div></li>
        {#if doc.agentPrompt}<li><span class="t1">Agent prompt</span><div class="su-cmd"><pre class="code">{doc.agentPrompt}</pre><button type="button" class="btn sm" data-su-copy aria-label="Copy: agent prompt" onclick={() => copyText(doc!.agentPrompt ?? '', 'Copied the agent prompt')}>Copy</button></div></li>{/if}</ol>
      <p class="su-check" role="status">{#if doc.readiness?.length}{#each doc.readiness as r, i (r)}{#if i}<span aria-hidden="true">·</span>{/if}<span><span class="g g-unknown" aria-hidden="true">?</span>{r}: waiting for evidence</span>{/each}{:else}<span class="more">The block names no post-setup check.</span>{/if}</p>
      <div class="actions"><button type="button" class="btn sm" data-su-all onclick={() => copyText(setupText(doc!), 'Copied the setup')}>Copy all</button></div><Cli s={`pacto block get ${ref} --setup ${prov}`} />
    {:else if failed}<p class="more">Pacto could not read the steps for {PROVS[prov] ?? prov}: {failed}</p>
    {:else}<p class="more">Reading the steps…</p>{/if}
  </section>
{/if}
