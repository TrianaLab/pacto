<script lang="ts">
  import Act from '../../kit/Act.svelte';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  // One interface's or adapter's own actions (#600 M16 phase 9), where it is used: Change owner, Retire and Delete (each
  // a kernel plan; the kernel refuses a removal while anything uses it, BlockInUse) and, on an interface, Import an
  // adapter. The offering's How it is built and Build > The catalog carry it; its facts are read when it mounts.
  import OwnerEdit from '../entity/OwnerEdit.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import { cfHref } from '../../data/builder/reads.ts';
  import { readCanonical, type CanonicalPage } from '../../data/builder/reads.ts';
  import { removal, type DelItem } from '../../kit/del.ts';

  let { kind, name }: { kind: 'interface' | 'adapter'; name: string } = $props();
  let canon = $state<CanonicalPage | null>(null);
  $effect(() => { void readCanonical(kind, name).then((c) => (canon = c), () => (canon = null)); });
  const tail = (a: string) => a.slice(a.lastIndexOf('/') + 1);
  const del = $derived.by<DelItem[]>(() => {
    if (!canon) return [];
    const f = canon.facts, n = canon.n;
    const uses = [...(f.offerings ?? []), ...(kind === 'interface' ? (f.adapters ?? []).map(tail) : [])];
    const what = kind === 'interface' ? 'Offerings and adapters that use it' : 'Offerings that bind it';
    return [
      { key: `retire-${kind}:${n}`, label: `Retire ${kind}`, verb: 'Retire', kind, name: n, change: removal(kind, n, 'Retire', canon.v), uses, usesLabel: `${what} (they keep running)` },
      { key: `${kind}:${n}`, label: `Delete ${kind}`, verb: 'Delete', kind, name: n, change: removal(kind, n, 'Delete'), uses, usesLabel: what },
    ];
  });
</script>

{#if canon}<span class="cn-ed" data-canon={kind}>{#if kind === 'interface'}<Act action={{ owner: PLATFORM, verb: 'request', what: 'an adapter' }} class="btn sm" href="{cfHref('adapter', 1)}&iface={encodeURIComponent(canon.n)}" data-cat-import="adapter">Import an adapter</Act>{/if}<OwnerEdit {kind} name={canon.n} summary={canon.summary} team={canon.owner} sm /><DelMenu items={del} sm of="the {kind} {canon.n}">{#snippet extra()}<a class="ovm-i" href="#/audit?obj={encodeURIComponent(canon!.n)}">Show in Audit log</a>{/snippet}</DelMenu></span><PendingDrafts {kind} name={canon.n} />{/if}
