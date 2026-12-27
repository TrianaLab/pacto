<script lang="ts">
  import { possessive } from '../../kit/words.ts';
  import { figAttrs } from '../../data/figures.ts';
  // The VEX statement's create, read, update and delete (#600 M15b), inside Download a VEX document on the advisory's
  // page. Each revision fleet-affected reads a trusted statement for lists its status and justification. Pacto writes no
  // file and signs nothing here, and every button says so (#600 M15l): Download a VEX document, Download a new status and
  // Download a withdrawal each download one OpenVEX document for the contract
  // directory's vex/ folder, and pacto ci scan (or the next pacto ci --publish) attaches it to the image signed. The
  // newest trusted statement wins, so a newer one supersedes the last and a withdrawal is a newer statement whose status
  // is affected or under_investigation. The product is the package, never a digest: the document speaks about the image
  // it is attached to.
  import { human } from '../../kit/human.ts';
  import { validation, form, required } from '../../kit/validation.ts';
  import { FieldCheck, ruleCheck } from '../../kit/fieldCheck.svelte.ts';
  import { fieldRules } from '../../data/fieldRules.svelte.ts';
  // the bounds a native hint states (GET /api/field-rules): absent until they land
  const RULES = $derived(fieldRules());
  import { toast } from '../../ui.svelte.ts';
  import { revOf, perService, type AffectedItem } from '../../data/flows/reads.ts';
  import { vexInForce } from '../../data/flows/vuln.ts';
  let { id, items }: { id: string; items: AffectedItem[] } = $props();
  type Mode = 'add' | 'update' | 'withdraw';
  const STATUS: Record<Mode, string[]> = { add: ['not_affected', 'fixed', 'under_investigation', 'affected'], update: ['not_affected', 'fixed', 'under_investigation', 'affected'], withdraw: ['affected', 'under_investigation'] };
  const JUST = ['vulnerable_code_not_in_execute_path', 'vulnerable_code_not_present', 'component_not_present', 'vulnerable_code_cannot_be_controlled_by_adversary', 'inline_mitigations_already_exist'];
  // fleet-affected's lowerCamelCase status, as OpenVEX spells it
  const snake = (s: string) => s.replace(/[A-Z]/g, (c) => '_' + c.toLowerCase());
  const inForce = $derived(vexInForce(items));
  const stated = $derived(inForce.rows);
  const svcs = $derived(perService(items));
  let mode = $state<Mode>('add');
  let svc = $state(''), status = $state('not_affected'), just = $state(JUST[0]), why = $state('');
  let saved = $state('');
  // the statement's time: when it is written, so it is newer than the one it supersedes
  let stamp = $state(new Date().toISOString());
  const target = $derived(items.find((it) => it.service === (svc || svcs[0]?.service)) ?? items[0]);
  const file = $derived(`vex/${id.toLowerCase()}.openvex.json`);
  const doc = $derived(JSON.stringify({ '@context': 'https://openvex.dev/ns/v0.2.0', '@id': `https://openvex.dev/docs/${target?.service ?? 'service'}/${id.toLowerCase()}`, author: target?.owner || 'the service owner', timestamp: stamp, version: 1,
    statements: [{ vulnerability: { name: id }, products: [{ '@id': target?.packages?.[0]?.purl || target?.service || '<package purl>' }], status, ...(status === 'not_affected' ? { justification: just } : {}), ...(why.trim() ? { [status === 'not_affected' ? 'impact_statement' : 'status_notes']: why.trim() } : {}) }] }, null, 2));
  // R6-19, R15-forms (RC05): one validation result drives the reason's message and Download; the reason is judged by the
  // server's one reason rule (POST /api/field-check), the rule every record that keeps a reason applies
  const fc = new FieldCheck(() => (status === 'not_affected' ? ruleCheck('reason', "the owner's reason", why, 'why') : null));
  const v = $derived(validation([required('svc', target?.service, 'the service the statement is for'), ...fc.rules]));
  function start(m: Mode, it?: AffectedItem) { mode = m; svc = it?.service ?? ''; status = m === 'withdraw' ? 'under_investigation' : it?.vex ? snake(it.vex.status) : 'not_affected'; just = it?.vex?.justification || JUST[0]; why = ''; saved = ''; stamp = new Date().toISOString(); }
  function download() {
    const a = Object.assign(document.createElement('a'), { href: URL.createObjectURL(new Blob([doc], { type: 'application/json' })), download: file.slice(4) });
    a.click(); URL.revokeObjectURL(a.href); saved = file; toast(`Downloaded ${file.slice(4)}: put it in ${possessive(target?.service)} ${file}, then scan again from CI`);
  }
</script>

<h3 class="h4">VEX statements in force</h3>
<ul class="rows" aria-label="VEX statements in force">{#each stated as it (it.service + revOf(it))}<li data-vexrow={it.service}><span class="t1">{it.service} {revOf(it)}</span><span class="r">{human(it.vex?.status ?? '')}</span><span class="s">{(it.vex?.justification && human(it.vex.justification)) || 'no justification'}</span><span class="actions"><button type="button" class="btn sm" data-vexedit={it.service} onclick={() => start('update', it)}>Download a new status</button><button type="button" class="btn sm" data-vexwd={it.service} onclick={() => start('withdraw', it)}>Download a withdrawal</button></span></li>{:else}<li><span class="t1">No trusted VEX statement speaks about {id} here.</span></li>{/each}</ul>
<h3 class="h4">{mode === 'add' ? 'Download a VEX document' : mode === 'update' ? `A new status for ${target?.service}` : `A withdrawal for ${target?.service}`}{#if mode !== 'add'}{' '}<button type="button" class="btn sm" onclick={() => start('add')}>Download a new one instead</button>{/if}</h3>
<div class="form" data-vexform={mode} use:form={v}>
  {#if mode === 'add'}<label class="fld"><span>Service</span><select data-vexsvc="1" data-field="svc" bind:value={svc} onchange={() => (saved = '')}>{#each svcs as it (it.service)}<option value={it.service}>{it.service}</option>{/each}</select></label>{/if}
  <label class="fld"><span>Status</span><select data-vexstatus="1" data-field="status" bind:value={status} onchange={() => (saved = '')}>{#each STATUS[mode] as s (s)}<option value={s}>{human(s)}</option>{/each}</select></label>
  {#if status === 'not_affected'}<label class="fld"><span>Justification</span><select data-vexjust="1" data-field="just" bind:value={just} onchange={() => (saved = '')}>{#each JUST as j (j)}<option value={j}>{human(j)}</option>{/each}</select></label>{/if}
  <label class="fld"><span>{status === 'not_affected' ? "The owner's reason, in their words" : 'Notes (optional)'}</span><textarea data-vexwhy="1" data-field="why" bind:value={why} oninput={() => (saved = '')} maxlength={RULES?.reasonMax} rows="2" aria-describedby="vex-why-e"></textarea><p class="ferr" id="vex-why-e" hidden={!(v.of('why') && why.trim())}>{why.trim() ? v.of('why') : ''}</p></label>
  <div class="actions"><button type="button" class="btn primary" data-vexdl="1" data-form-uses onclick={download}>Download {file.slice(4)}</button></div>
</div>
<details class="md"><summary>{file}</summary><pre class="code">{doc}</pre></details>
{#if saved}<p class="callout ok" role="status"><span class="g g-ok" aria-hidden="true">✓</span> Downloaded {saved.slice(4)}. Put it in {possessive(target?.service ?? '')} {saved}; the next CI scan attaches it to the image signed, and the newest trusted statement wins.</p>{/if}
