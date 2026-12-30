<script lang="ts">
  import { possessive } from '../../kit/words.ts';
  // What the app receives from an offering it uses (#452 Lane M, the connection's inspector): each output key of the
  // Secret the offering publishes, injected into the workload's containers by the promoter's connection patch, under the
  // environment variable the app reads. A name typed here maps the key to what the app expects (DB_URL instead of
  // DATABASE_URL); the mapping is declared on the service's configuration (env) and published with its revision.
  import { untrack } from 'svelte';
  import { readConnection } from '../../data/builder/reads.ts';
  import { refusalOf } from '../../data/errors.ts';
  import { node, secretName, tlsOf, certsOf, tlsSnippets, tlsSecret, dnsWords, replacedBy, type Canvas, type CEdge, type Tls } from './canvas.ts';
  import { copyText } from '../../ui.svelte.ts';
  import { tokensOf } from '../../iso/geo.ts';

  // dnsHosts: the hosts the served prerequisites say need a DNS record (HostNeedsDnsRecord, pkg/prereq): the panel never
  // judges a host itself (R15-fields)
  // domain: the consuming service's business domain, which the promoter's names carry (resourceName)
  // envs: every environment the service runs in, which the workload snippet's one Secret value covers (cold test 13 C3)
  let { c, edge, offering, env, envs = [], domain = '', disabled = false, dnsHosts = [], onchange }: { c: Canvas; edge: CEdge; offering: string; env: string; envs?: readonly string[]; domain?: string; disabled?: boolean; dnsHosts?: readonly string[]; onchange: (m: Record<string, string>) => void } = $props();
  type Conn = Awaited<ReturnType<typeof readConnection>>;
  let conn = $state<Conn | null>();
  let why = $state('');
  // the claim (the service and its configuration) asks for the real Secret name the claim gets
  const svcName = $derived(node(c, edge.from)?.name ?? ''), cfgName = $derived(node(c, edge.to)?.name ?? '');
  // cold test 3 C4: what attaches to the claimed block and names a host (a certificate, whatever its offering is called)
  // changes the connection: it is encrypted, for that host, signed by its issuer; what it changes in the workload is the
  // server's TLS record on the same answer (R15-fields, pkg/prereq TLSOf: the record Review's WorkloadNeedsTls names)
  const tls = $derived(tlsOf(c, edge.to));
  const certs = $derived(certsOf(tls).join(','));
  $effect(() => { const o = offering, e = env, cl = { service: svcName, configuration: cfgName }, cs = certs ? certs.split(',') : []; untrack(() => { conn = undefined; why = ''; readConnection(o, e, cl, cs).then((x) => (conn = x), (err) => (why = refusalOf(err).message)); }); });
  // the Secret by its real name: the server's, else the offering's template filled with the configuration's name
  const secret = $derived(conn?.secret ? secretName(conn.secret, node(c, edge.to)?.name ?? offering) : `${possessive(offering)} connection Secret`);
  // cold test 2 M2 and 11 C3, R15-fields: each key arrives under the name the server gives it, prefixed by its block
  // (POSTGRESQL_URI, delivery.EnvName), so two blocks never give the app the same bare uri; nothing here builds a name
  // the names the app reads, each under its new name when it has one
  const gets = $derived((conn?.keys ?? []).map((k) => edge.env?.[k.key] || k.env));
  // the served TLS record of a certificate drawn on the claimed block (absent while it is read)
  const recOf = (t: Tls) => conn?.tls?.find((x) => x.cert === t.cert);
  // R12-16 (RC67): when the connection is encrypted, said once from the same facts the You change part reads (the DNS
  // record and the variables the app still has to switch to), so the panel never says encrypted and without TLS at once
  const tlsSaid = (noDns: boolean, mustSwitch: boolean) => `The connection is encrypted once you deliver${noDns ? '' : ', its DNS record exists (see below)'}${mustSwitch ? ' and your app reads the TLS variables under You change; until then it connects without TLS' : ''}.`;
  // each certificate's Secret in this environment, named after its claim as the promoter names it
  let secrets = $state<Record<string, string>>({});
  $effect(() => { const ts = tls, e = env, d = domain; void Promise.all(ts.map(async (t) => [t.cert, await tlsSecret(t, e, d)] as const)).then((xs) => { secrets = Object.fromEntries(xs); }); });
  // cold test 16 B1: one snippet per environment, each with that environment's literal Secret (tlsSnippets reads tlsSecret,
  // the resolver of the line above), on a tab per environment that opens on the one this panel shows
  let snips = $state<Record<string, Awaited<ReturnType<typeof tlsSnippets>>>>({});
  let snipEnv = $state('');
  $effect(() => { const ts = tls.flatMap((t) => { const r = recOf(t); return r ? [[t, r] as const] : []; }), es = envs.length ? envs : [env], d = domain; void Promise.all(ts.map(async ([t, r]) => [t.cert, await tlsSnippets(t, r, es, d)] as const)).then((xs) => { snips = Object.fromEntries(xs); }); });
  // what a certificate on the claimed block gives the app: the served TLS variables (the snippet adds them with the mount)
  const varsOf = (t: Tls) => recOf(t)?.variables ?? [];
  // cold test 14 C1: with a certificate on the block, the plain address variables are replaced by the TLS ones; one rule
  // (replacedBy) names which variable replaces each, read by the list and by the sentence that says to switch
  // R14-17 (RC67): the same served variables the temporary environment's line reads, so the two never disagree
  const tlsVarsAll = $derived((conn?.tls ?? []).flatMap((x) => x.variables));
  const repl = $derived((key: string) => replacedBy(key, tlsVarsAll.map((v) => v.name)));
  const switches = $derived((conn?.keys ?? []).map((k, i) => ({ from: gets[i], to: repl(k.key) })).filter((x) => x.to));
  // the plan judges each name (the kernel refuses one that is no environment variable name)
  function set(key: string, v: string) {
    const t = v.trim();
    const m = { ...(edge.env ?? {}) };
    if (t) m[key] = t; else delete m[key];
    onchange(m);
  }
</script>

<!-- R18-47 (RC39): a long value or path breaks only after a '/', '_', '-' or '.' (geo.ts tokensOf, the drawings' one token
     rule), never mid-word: '/etc/tls/postgresql-certificate/ca.crt', never 'postgr | esql' -->
{#snippet tok(v: string)}{#each tokensOf(v) as t, i (i)}{t}<wbr />{/each}{/snippet}

<h4 class="h4">What the app receives</h4>
{#if why}<p class="more" data-cb-conn-unread>Pacto could not read what {offering} gives the app here: {why}</p>
{:else if !conn}<p class="more">Reading what {offering} gives the app…</p>
{:else if !conn.keys?.length && conn.declared?.length}<!-- #706 W3: what the interface declares every adapter writes, read even where this adapter's own outputs are not -->
  <p data-cb-conn-declared title={conn.unread || conn.none || undefined}>Its interface declares these keys for the app:</p>
  <ul class="rows cb-vars" aria-label="Keys the interface declares">{#each conn.declared as k (k)}<li><code class="mono">{k}</code></li>{/each}</ul>
{:else if conn.unread}<p class="more" data-cb-conn-unread>{conn.unread}</p>
{:else if !conn.keys?.length}<p class="more" data-cb-conn-none title={conn.none || undefined}>{offering} passes nothing to the app: no address, user name or password arrives in its environment variables.</p>
{:else}
  <!-- cold test 15 C4: one count from the lists drawn below, split into what Pacto delivers and what the person changes -->
  <!-- the open draft's variables, a list only this page holds (the held key connection.variables): what Pacto delivers and what you add -->
  <p data-cb-conn-gets>Your app reads the environment variables below, named exactly as the container sees them{tlsVarsAll.length ? ': Pacto delivers some and you add the rest' : ''}.</p>
  <p class="h4" data-cb-conn-pacto>Pacto delivers</p>
  <!-- cold test 8 C5: each row is the variable as the process reads it, its full example and the Secret key it comes from -->
  <ul class="rows cb-vars" data-cb-conn-vars aria-label="Environment variables Pacto delivers">{#each conn.keys as k, i (k.key)}{@const ex = k.example ?? ''}<li data-cb-var-replaced={repl(k.key) || undefined}><code class="mono" title="The environment variable exactly as the container sees it">{@render tok(`${gets[i]}=${ex || '…'}`)}</code><span class="more">from the Secret key <code class="mono">{k.key}</code>{#if repl(k.key)}; your app switches to <code class="mono">{repl(k.key)}</code>: see You change{/if}</span></li>{/each}</ul>
  <p class="more" data-cb-conn-how>Each arrives as an environment variable in every container of the workload, read from the Secret <span class="mono" data-cb-secret>{secret}</span> in {env}. Every environment has its own Secret with its own values; the variable names stay the same in each.</p>
  <!-- cold test 8 C6: what the certificate changes, from this connection's own values, split into what Pacto does and what
       the person changes in the workload, each with its snippet -->
  <!-- cold test 8 C6, 12 C2 and C3: what the certificate changes, from the one TLS record: what Pacto does, the variables
       the connection gains, where the host resolves, and the workload change as a snippet to copy -->
  {#each tls as t (t.cert)}{@const vs = varsOf(t)}{@const sec = secrets[t.cert] ?? `${possessive(t.cert)} Secret`}{@const ss = snips[t.cert] ?? []}{@const cur = ss.find((x) => x.env === (snipEnv || env)) ?? ss[0]}<div class="callout info" data-cb-conn-tls><p>{t.cert} protects this connection for <code class="mono">{t.host}</code>. {tlsSaid(!dnsHosts.includes(t.host), switches.length > 0)}</p>
    <p class="more" data-cb-tls-dns>The host is the name the certificate is valid for.{dnsHosts.includes(t.host) ? ` ${dnsWords(t.host, t.target)}` : ''}</p>
    <p class="h4" data-cb-tls-pacto>Pacto delivers</p><ul>
      <li>The certificate for <code class="mono">{t.host}</code>{t.issuer ? `, signed by ${t.issuer}` : ''}, in the Secret <code class="mono" data-cb-tls-secret>{sec}</code> in {env}. Its key <code class="mono">ca.crt</code> is the CA file the app trusts.</li></ul>
    <p class="h4" data-cb-tls-you>You change</p>
    {#if switches.length}<p data-cb-tls-switch>Switch your app from {#each switches as x, i (x.from)}{i ? ' and ' : ''}<code class="mono">{x.from}</code> to <code class="mono">{x.to}</code>{/each}: the plain {switches.length > 1 ? 'variables connect' : 'variable connects'} without TLS.</p>{/if}
    <p class="more" data-cb-tls-vars>Pacto does not edit your workload: add {vs.length > 1 ? 'these variables' : 'this variable'} and the <code class="mono">ca.crt</code> mount at <code class="mono">{@render tok(recOf(t)?.mount ?? '')}</code> with the snippet below.{ss.length > 1 ? ' Each environment has its own Secret, so copy the snippet of each environment into its workload.' : ''} The password stays in its own variable.</p>
    <ul class="rows cb-vars" aria-label="TLS variables you add">{#each vs as v (v.name)}<li><code class="mono">{@render tok(`${v.name}=${v.value}`)}</code></li>{/each}</ul>
    {#if ss.length > 1}<div class="seg" role="tablist" aria-label="Snippet for each environment" data-cb-tls-envs>{#each ss as x (x.env)}<button type="button" role="tab" aria-selected={x === cur} data-cb-tls-env={x.env} onclick={() => (snipEnv = x.env)}>{x.env}</button>{/each}</div>{/if}
    {#if cur}<pre class="code cb-snip" role={ss.length > 1 ? 'tabpanel' : undefined} data-cb-tls-snippet={cur.env}>{cur.text}</pre><p><button type="button" class="btn sm" data-cb-tls-copy onclick={() => copyText(cur.text, `Copied the workload snippet for ${cur.env}`)}>Copy the snippet{ss.length > 1 ? ` for ${cur.env}` : ''}</button></p>{/if}</div>{/each}
  <details class="cb-rename" data-cb-rename open={!!Object.keys(edge.env ?? {}).length}><summary>Use other variable names</summary>
    <p class="more" data-cb-rename-why>{disabled ? 'Only a person who may change this service renames them.' : 'Only when your app reads a key under a different variable; leave a field empty to keep its name.'}</p>
    {#if (conn.keys ?? []).length}<p class="more" data-cb-envsuggest-done>Every key already has its own name.</p>{/if}
    <ul class="rows cb-conn" aria-label="Environment variables the app reads">{#each conn.keys as k (k.key)}<li><label class="cb-f"><span><span class="mono">{k.key}</span>: your app reads <span class="mono">${edge.env?.[k.key] || k.env}</span></span>
      <input class="mono" value={edge.env?.[k.key] ?? ''} aria-label="Other variable name for {k.key}" data-cb-envmap={k.key} {disabled} onchange={(e) => set(k.key, e.currentTarget.value)} /></label></li>{/each}</ul>
  </details>
{/if}
