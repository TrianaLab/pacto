<script lang="ts">
  // What the app receives from an offering it uses (#452 Lane M, the connection's inspector): each output key of the
  // Secret the offering publishes, injected into the workload's containers by the promoter's connection patch, under the
  // environment variable the app reads. A name typed here maps the key to what the app expects (DB_URL instead of
  // DATABASE_URL); the mapping is declared on the service's configuration (env) and published with its revision.
  import { untrack } from 'svelte';
  import { api } from '../../../lib/api.ts';
  import { refusalOf } from '../../data/errors.ts';
  import type { Canvas, CEdge } from './canvas.ts';

  let { edge, offering, env, disabled = false, onchange }: { c: Canvas; edge: CEdge; offering: string; env: string; disabled?: boolean; onchange: (m: Record<string, string>) => void } = $props();
  type Conn = Awaited<ReturnType<typeof api.blockConnection>>;
  let conn = $state<Conn | null>(null);
  let why = $state('');
  $effect(() => { const o = offering, e = env; untrack(() => { conn = null; why = ''; api.blockConnection(o, e).then((x) => (conn = x), (err) => (why = refusalOf(err).message)); }); });
  // the plan judges each name (the kernel refuses one that is no environment variable name)
  function set(key: string, v: string) {
    const t = v.trim();
    const m = { ...(edge.env ?? {}) };
    if (t) m[key] = t; else delete m[key];
    onchange(m);
  }
</script>

<h4 class="h4">What the app receives</h4>
{#if why}<p class="more" data-cb-conn-unread>Pacto could not read what {offering} gives the app here: {why}</p>
{:else if !conn}<p class="more">Reading what {offering} gives the app…</p>
{:else if conn.unread}<p class="more" data-cb-conn-unread>{conn.unread}</p>
{:else if !conn.keys?.length}<p class="more" data-cb-conn-none>{offering} gives the app no connection Secret.</p>
{:else}
  <p class="more">From the Secret <span class="mono">{conn.secret || `${offering}'s connection Secret`}</span>, in each container of the workload{conn.mount ? `, and as files under ${conn.mount}` : ''}:</p>
  <ul class="rows cb-conn" aria-label="Environment variables the app reads">{#each conn.keys as k (k.key)}<li><label class="cb-f"><span><span class="mono">{k.key}</span> as</span>
    <input class="mono" value={edge.env?.[k.key] ?? ''} placeholder={k.env} aria-label="Environment variable for {k.key}" data-cb-envmap={k.key} {disabled} onchange={(e) => set(k.key, e.currentTarget.value)} /></label></li>{/each}</ul>
  <p class="more">Leave a name empty to keep the default.</p>
{/if}
