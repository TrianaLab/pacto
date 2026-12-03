<script>
  // A person as the cluster knows them, named for a reader: the name or email
  // from the session, a service account by its namespace and name, an
  // issuer#subject username by its subject. The username itself, often an
  // opaque identity provider subject, is in the copy button's tooltip and
  // copied whole. The name wraps after @ . / # and never inside a word. `link` makes a
  // person's name open their person page (their teams and what they decided).
  import { fleetPersonUrl } from '../lib/router.ts';
  import { personLabel } from '../lib/session.svelte.ts';
  import { breakableIdentifierHtml } from '../lib/format.ts';
  import Copyable from './Copyable.svelte';

  let { user, people = null, link = false } = $props();
  const name = $derived(personLabel(user, people));
  const sa = $derived(/^system:serviceaccount:([^:]+):([^:]+)$/.exec(user ?? ''));
  const own = $derived(!!sa && name === sa[2]);
</script>

{#if own}<span title={user}><bdi data-format="account">{sa[1]}/{sa[2]}</bdi></span>{:else}<span class="person">{#if link && user}<a href={fleetPersonUrl(user)}><bdi>{@html breakableIdentifierHtml(name)}</bdi></a>{:else}<bdi>{@html breakableIdentifierHtml(name)}</bdi>{/if}{#if user && name !== user}{' '}<span class="person-id"><Copyable value={user} label="username" iconOnly /></span>{/if}</span>{/if}

<style>
  .person { overflow-wrap: break-word; }
  /* The name before the copy button and the text after it (", signed in", ": note") keep the 8px a reader
     needs between two boxes: a space alone is under 4px in the smaller type of a panel. */
  .person-id { display: inline-flex; max-width: 100%; min-width: 0; vertical-align: middle; font-weight: normal; margin-inline: 4px; }
</style>
