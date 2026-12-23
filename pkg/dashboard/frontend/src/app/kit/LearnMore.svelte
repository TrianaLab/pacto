<script lang="ts">
  // "Learn more" (maintainer 2026-12-17 12:15): the link to this screen's or this level's own section of the docs, for
  // the installed release (kit/docs.ts). PageHeader draws it on every page; a builder level passes its LEVELS entry.
  import { docsHref, type DocRef } from './docs.ts';
  import { frame } from '../data/frame.svelte.ts';
  let { r }: { r: DocRef } = $props();
</script>

<a class="learn" href={docsHref(r, frame.version)} target="_blank" rel="noopener" data-docs="{r.page}#{r.anchor}">Learn more<span class="visually-hidden"> about {r.about} in the docs (opens a new tab)</span></a>
