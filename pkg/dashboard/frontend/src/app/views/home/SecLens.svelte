<script lang="ts">
  import FactFig from '../../kit/FactFig.svelte';
  import Calm from '../../kit/Calm.svelte';
  import { fact, factSaid, factMore, heldFigure } from '../../data/facts.registry.ts';
  import { homeScope } from '../../data/shell/home.ts';
  import { figAttrs } from '../../data/figures.ts';
  // secLens() (#600 M15l): what the Security lens lists under its mode bar, the one block it adds to Home. Every open
  // advisory a running revision carries, worst first, each opening its page; then the exceptions in force, the soonest
  // to expire first, each opening the advisory's exception drawer on its own exception. ?exc=<service> keeps one
  // service's exceptions (the service page's count links here) and ?exc=soon the ones that expire within 7 days. The
  // server bounds both lists; a longer one says how many it leaves out.
  import { plural, withQ } from '../../kit/kit.ts';
  import { SECW } from '../../kit/vocab.ts';
  import type { HomeExtra } from '../../data/shell/home.ts';
  let { V, base, asOf = '', exc = '' }: { V: NonNullable<HomeExtra['sec']>; base: string; asOf?: string; exc?: string } = $props();
  const SOON = 7;
  const days = (d: string) => Math.ceil((Date.parse(d) - (Date.parse(asOf) || Date.now())) / 864e5);
  const A = $derived(V.advisories ?? []);
  // the served facts of the address's scope (pkg/facts): the headings and the Show more read them, never the lists' lengths
  const FA = $derived(fact('security.advisories', homeScope(), 0));
  const FE = $derived(fact('security.exceptions', homeScope(), 0));
  const E = $derived((V.exceptions ?? []).filter((e) => !exc || (exc === 'soon' ? days(e.expires) <= SOON : e.service === exc)));
  // the exceptions that expire within 7 days: the served fact (pkg/facts security.expiringSoon), never a count of the list read here
  const FS = $derived(fact('security.expiringSoon', homeScope(), 0));
  const nSoon = $derived(FS?.known ? FS.total : 0);
  const vHref = (id: string, o: Record<string, string> = {}) => withQ('#/vulnerabilities/' + encodeURIComponent(id), o);
  const fHref = (v: string) => withQ(base, { exc: v });
</script>

<section class="sec sec-lens" id="sec-list" aria-labelledby="sec-adv-h">
  <h2 class="h4" id="sec-adv-h">Open advisories <span class="more"><span {...figAttrs('security.advisories')}><FactFig f={FA} many={'advisories'} /></span> in the running revisions</span></h2>
  <ul class="rows" aria-label="Open advisories">{#each A as a (a.id)}<li data-secadv={a.id}><span class="t1"><a href={vHref(a.id)}>{a.id}</a>{a.package ? ` in ${a.package}` : ''}</span><span class="r"><span class="sev-b sev-{a.severity}">{a.severity}</span></span><span class="s">{plural(a.services, 'service')}{a.productionKnown ? `, ${a.production} in production` : ', production unknown'}</span></li>{:else}<li><Calm>No running revision carries an open advisory Pacto can read.</Calm></li>{/each}</ul>
  {#if factMore(FA, A.length)}<p class="more">{plural(factMore(FA, A.length), 'more advisory', 'more advisories')} past this list: search an id or a package to open one.</p>{/if}
  <h2 class="h4" id="sec-exc-h">Exceptions in force <span class="more"><span {...figAttrs('security.exceptions')}><FactFig f={FE} /></span>{nSoon ? ` · ${nSoon} ${SECW.expires} within ${SOON} days` : ''}</span></h2>
  <!-- R10-26 (RC63): a filter chip is a toggle button (aria-pressed) that writes the page state, never a link marked current -->
  <p class="chips" role="group" aria-label="Filter the exceptions"><button type="button" class="chip" aria-pressed={!exc} onclick={() => (location.hash = fHref(''))}>All</button><button type="button" class="chip" aria-pressed={exc === 'soon'} onclick={() => (location.hash = fHref('soon'))} data-excsoon>Expires within {SOON} days</button>{#if exc && exc !== 'soon'}<button type="button" class="chip" aria-pressed="true" aria-label="Stop showing only {exc}" onclick={() => (location.hash = fHref(''))}>{exc} ×</button>{/if}</p>
  <ul class="rows" aria-label="Exceptions in force">{#each E as e (e.service + e.id)}<li data-secexc={e.service}><span class="t1"><a href={vHref(e.id, { do: 'exception', exc: 'update:' + e.service })}>{e.id}</a> on {e.service}{e.version ? ` ${e.version}` : ''}</span><span class="r">{SECW.expires} {e.expires.slice(0, 10)}{days(e.expires) <= SOON ? ` (in ${plural(Math.max(0, days(e.expires)), 'day')})` : ''}</span><span class="s">signed by {e.signer}{e.reason ? ` · ${e.reason}` : ''}</span></li>{:else}<li><Calm>{exc ? 'No exception in force matches this filter.' : 'No exception is in force on a running revision.'}</Calm></li>{/each}</ul>
</section>
