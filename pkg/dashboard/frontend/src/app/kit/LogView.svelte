<script lang="ts">
  import { readLogs } from '../data/ax/reads.ts';
  // The newest lines of each pod of a service (cold test 13 C16), read as the person through GET /api/delivery/logs, so a
  // temporary environment and a service are tried from the dashboard and not only through kubectl. Read again reads them
  // once more; nothing streams on its own.
  import { untrack } from 'svelte';
  import { whyText } from '../data/errors.ts';
  import Waiting from './Waiting.svelte';
  import Act from './Act.svelte';
  import { localStamp, localTime } from './kit.ts';

  // since: when the environment started (RFC 3339), '' when unknown: lines stamped before it are left out (cold test 15 C11)
  let { ns, svc, since = '' }: { ns: string; svc: string; since?: string } = $props();
  let r = $state<Awaited<ReturnType<typeof readLogs>> | null>(null);
  let why = $state('');
  let busy = $state(false);
  let seq = 0;
  // each read is numbered and timed, so Read again says it read even when the pods wrote nothing new since (path graph:
  // a read that came back the same changed nothing on the page)
  let reads = $state(0), readAt = $state('');
  async function read() {
    const n = ++seq;
    busy = true;
    try { const x = await readLogs(ns, svc); if (n === seq) { r = x; why = ''; } } catch (e) { if (n === seq) why = whyText(e); } finally { if (n === seq) { busy = false; reads++; readAt = localTime(Date.now()); } }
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
  // cold test 16 C7: a line's RFC 3339 stamp reads on the reader's clock, as the environment's "started" and every other
  // time do (localStamp), with its seconds; the UTC stamp stays on hover (title of the block). A line with no stamp stays.
  export function localLine(l: string): string {
    const [w] = l.split(' ', 1), t = Date.parse(w);
    if (!/^\d{4}-\d\d-\d\dT/.test(w) || Number.isNaN(t)) return l;
    const sec = new Date(t).toISOString().slice(17, 19);
    return `${localStamp(w)}:${sec}${l.slice(w.length)}`;
  }
</script>

<section class="logv" data-logs={svc} aria-label="Logs of {svc} in {ns}">
  <p class="more" title="namespace {ns}">The newest lines {svc} writes, on your clock. <Act action="local" class="btn sm" data-logs-again {busy} onclick={() => void read()}>{busy ? 'Reading…' : 'Read again'}</Act>{#if reads > 1}<span role="status" data-logs-read> Read {reads} times, the last at {readAt}.</span>{/if}</p>
  {#if unread}<p class="more" data-logs-why>Pacto could not read its logs: {unread}</p>
  {:else if r && !r.pods?.length}<p class="more" data-logs-none>No pod of {svc} runs here yet, so it has written nothing.</p>
  {:else if r}{#each r.pods ?? [] as p (p.pod)}{@const k = kept(p.lines ?? [])}{@const lines = k.lines}<p class="more">Pod {p.pod}{p.why ? `: Pacto could not read it, ${p.why}` : lines.length ? '' : k.dropped ? ': nothing written since the environment started' : ': nothing written yet'}{k.dropped ? `. ${k.dropped === 1 ? 'One line' : `${k.dropped} lines`} from before the environment started ${k.dropped === 1 ? 'is' : 'are'} left out` : ''}</p>{#if lines.length}<pre class="code logv-pre" data-logs-pod={p.pod} title={lines.join('\n')}>{lines.map(localLine).join('\n')}</pre>{/if}{/each}
  {:else}<Waiting say="Reading its logs…" retry={() => void read()} />{/if}
</section>

<style>
  .logv-pre { max-block-size: 16rem; overflow: auto; }
</style>
