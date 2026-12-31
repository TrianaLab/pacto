<script lang="ts">
  // W9 cold approver: exactly what a decision signs for, the version and the artifact's digest, drawn by the one id
  // component so the digest is shown whole (copyable), never named away as its version. The decision's Details and its
  // confirm step draw it alike.
  import Identifier from './Identifier.svelte';
  import type { SignsFor } from '../data/api/delivery.ts';
  let { s }: { s: SignsFor } = $props();
</script>

<span data-signs-for={s.digest}>{s.version ? `${s.version}, the artifact ` : 'the artifact '}<Identifier full={s.digest} /></span>
