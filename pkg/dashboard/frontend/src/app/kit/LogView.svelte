<script lang="ts">
  // The newest lines of each pod of a service (cold test 13 C16), read as the person through GET /api/delivery/logs, so a
  // temporary environment and a service are tried from the dashboard and not only through kubectl. Read again reads them
  // once more; nothing streams on its own.
  import { untrack } from 'svelte';
  import { api } from '../../lib/api.ts';
  import { whyText } from '../data/errors.ts';
  import Waiting from './Waiting.svelte';

  // since: when the environment started (RFC 3339), '' when unknown: lines stamped before it are left out (cold test 15 C11)
  let { ns, svc, since = '' }: { ns: string; svc: string; since?: string } = $props();
  let r = $state<Awaited<ReturnType<typeof api.deliveryLogs>> | null>(null);
  let why = $state('');
  let busy = $state(false);
  let seq = 0;
  async function read() {
    const n = ++seq;
    busy = true;
    try { const x = await api.deliveryLogs(ns, svc); if (n === seq) { r = x; why = ''; } } catch (e) { if (n === seq) why = whyText(e); } finally { if (n === seq) busy = false; }
  }
  $effect(() => { void ns; void svc; untrack(() => void read()); });
  const unread = $derived(why || r?.why || '');
  const kept = (lines: readonly string[]) => sinceLines(lines, since);
</script>

<script module lang="ts">
  // cold test 15 C11: a line stamped before since (its first word an RFC 3339 time) was written before the environment
  // existed, so it is left out; a line with no stamp stays. dropped: how many were left out.
  export function sinceLines(lines: readonly string[], since: string): { lines: string[]; dropped: number } {
    const t = since ? Date.parse(since) : NaN;
    if (Number.isNaN(t)) return { lines: [...lines], dropped: 0 };
    const out = lines.filter((l) => { const at = Date.parse(l.split(' ', 1)[0]); return Number.isNaN(at) || at >= t; });
    return { lines: out, dropped: lines.length - out.length };
  }
</script>

<section class="logv" data-logs={svc} aria-label="Logs of {svc} in {ns}">
  <p class="more">The newest lines {svc} writes in namespace {ns}. <button type="button" class="btn sm" data-logs-again disabled={busy} onclick={() => void read()}>{busy ? 'Reading…' : 'Read again'}</button></p>
  {#if unread}<p class="more" data-logs-why>Pacto could not read its logs: {unread}</p>
  {:else if r && !r.pods?.length}<p class="more" data-logs-none>No pod of {svc} runs in {ns} yet, so it has written nothing.</p>
  {:else if r}{#each r.pods ?? [] as p (p.pod)}{@const k = kept(p.lines ?? [])}{@const lines = k.lines}<p class="more">Pod {p.pod}{p.why ? `: Pacto could not read it, ${p.why}` : lines.length ? '' : k.dropped ? ': nothing written since the environment started' : ': nothing written yet'}{k.dropped ? `. ${k.dropped === 1 ? 'One line' : `${k.dropped} lines`} from before the environment started ${k.dropped === 1 ? 'is' : 'are'} left out` : ''}</p>{#if lines.length}<pre class="code logv-pre" data-logs-pod={p.pod}>{lines.join('\n')}</pre>{/if}{/each}
  {:else}<Waiting say="Reading its logs…" retry={() => void read()} />{/if}
</section>

<style>
  .logv-pre { max-block-size: 16rem; overflow: auto; }
</style>
