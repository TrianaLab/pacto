<script lang="ts">
  import { exceptionOfRow, rowText } from '../../data/factRows.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import Calm from '../../kit/Calm.svelte';
  import FactList from '../../kit/FactList.svelte';
  import { fact } from '../../data/facts.registry.ts';
  import { homeScope } from '../../data/shell/home.ts';
  import { figAttrs } from '../../data/figures.ts';
  // secLens() (#600 M15l): what the Security lens lists under its mode bar, the one block it adds to Home. Every open
  // advisory a running revision carries, worst first, each opening its page; then the exceptions in force, the soonest
  // to expire first, each opening the advisory's exception drawer on its own exception. ?exc=<service> keeps one
  // service's exceptions (the service page's count links here) and ?exc=soon the ones that expire within 7 days. RC12:
  // each list is the rows of the fact its heading draws (kit/FactList), paged on the server; the home read only dresses
  // a row it holds (severity, package, expiry), never chooses which rows are listed.
  import { plural, withQ } from '../../kit/kit.ts';
  import { SECW } from '../../kit/vocab.ts';
  import type { HomeExtra } from '../../data/shell/home.ts';
  let { V, base, asOf = '', exc = '' }: { V: NonNullable<HomeExtra['sec']>; base: string; asOf?: string; exc?: string } = $props();
  const SOON = 7;
  const days = (d: string) => Math.ceil((Date.parse(d) - (Date.parse(asOf) || Date.now())) / 864e5);
  const A = $derived(new Map((V.advisories ?? []).map((a) => [a.id, a])));
  const E = $derived(new Map((V.exceptions ?? []).map((e) => [`${e.service}|${e.id}`, e])));
  // the served facts of the address's scope (pkg/facts): each heading and the list under it read one answer
  const FA = $derived(fact('security.advisories', homeScope()));
  // the exceptions the filter keeps: those expiring within 7 days (security.expiringSoon) or one service's
  const excKey = $derived(exc === 'soon' ? 'security.expiringSoon' : 'security.exceptions');
  const excAt = $derived(exc && exc !== 'soon' ? { ...homeScope(), service: exc } : homeScope());
  const FE = $derived(fact(excKey, excAt));
  const FS = $derived(fact('security.expiringSoon', homeScope()));
  const vHref = (id: string, o: Record<string, string> = {}) => withQ('#/vulnerabilities/' + encodeURIComponent(id), o);
  const fHref = (v: string) => withQ(base, { exc: v });
</script>

<section class="sec sec-lens" id="sec-list" aria-labelledby="sec-adv-h">
  <h2 class="h4" id="sec-adv-h">Open advisories <span class="more"><span {...figAttrs('security.advisories')}><FactFig f={FA} many={'advisories'} /></span> in the running revisions</span></h2>
  <FactList k="security.advisories" at={homeScope()} per={50} page="advp" label="Open advisories">{#snippet row(r)}{@const id = rowText(r)}{@const a = A.get(id)}<li data-secadv={id}><span class="t1"><a href={vHref(id)}>{id}</a>{a?.package ? ` in ${a.package}` : ''}</span>{#if a}<span class="r"><span class="sev-b sev-{a.severity}">{a.severity}</span></span><span class="s">{plural(a.services, 'service')}{a.productionKnown ? `, ${a.production} in production` : ', production unknown'}</span>{:else}<span class="s">open it for its severity and the services that carry it</span>{/if}</li>{/snippet}{#snippet none()}<Calm>No running revision carries an open advisory Pacto can read.</Calm>{/snippet}</FactList>
  <h2 class="h4" id="sec-exc-h">Exceptions in force <span class="more"><span {...figAttrs(excKey)}><FactFig f={FE} /></span>{#if !exc} · <FactFig f={FS} bare /> {SECW.expires} within {SOON} days{/if}</span></h2>
  <!-- R10-26 (RC63): a filter chip is a toggle button (aria-pressed) that writes the page state, never a link marked current -->
  <p class="chips" role="group" aria-label="Filter the exceptions"><button type="button" class="chip" aria-pressed={!exc} onclick={() => (location.hash = fHref(''))}>All</button><button type="button" class="chip" aria-pressed={exc === 'soon'} onclick={() => (location.hash = fHref('soon'))} data-excsoon>Expires within {SOON} days</button>{#if exc && exc !== 'soon'}<button type="button" class="chip" aria-pressed="true" aria-label="Stop showing only {exc}" onclick={() => (location.hash = fHref(''))}>{exc} ×</button>{/if}</p>
  <FactList k={excKey} at={excAt} per={50} page="excp" label="Exceptions in force">{#snippet row(key)}{@const e = E.get(rowText(key))}{@const { svc, id } = exceptionOfRow(key)}<li data-secexc={svc}><span class="t1"><a href={vHref(id, { do: 'exception', exc: 'update:' + svc })}>{id}</a> on {svc}{e?.version ? ` ${e.version}` : ''}</span>{#if e}<span class="r">{SECW.expires} {e.expires.slice(0, 10)}{days(e.expires) <= SOON ? ` (in ${plural(Math.max(0, days(e.expires)), 'day')})` : ''}</span><span class="s">signed by {e.signer}{e.reason ? ` · ${e.reason}` : ''}</span>{:else}<span class="s">open it for when it expires and who signed it</span>{/if}</li>{/snippet}{#snippet none()}<Calm>{exc ? 'No exception in force matches this filter.' : 'No exception is in force on a running revision.'}</Calm>{/snippet}</FactList>
</section>
