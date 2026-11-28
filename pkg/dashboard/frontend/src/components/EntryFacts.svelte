<script>
  import { versionLabel, shortDigest, verificationLabel, gateLabel, verdictBadge, timeLabel, OUTCOMES, PHASES } from '../lib/delivery.ts';

  // The auditor's facts of one change in a Stage's stream, as rows of a <dl> its
  // panel opens under More details: the record, how it ended, what it moved, its
  // consumer impact and when. E names the field-homes ids of an entry field.
  let { e, record = '', versions = null, E } = $props();
  const v = (d) => versionLabel(d, versions);
</script>

<dt>Record</dt><dd data-field={E('record', 'kind', 'seq')}><code class="ef-mono" title={e.record || record}>{shortDigest(e.record || record) || 'none'}</code>{#if e.kind}, {e.kind}{/if}{#if e.seq}, number {e.seq} in the stream{/if}</dd>
{#if e.unverifiedRecord}<dt>Unverified record</dt><dd data-field={E('unverifiedRecord')}><code class="ef-mono" title={e.unverifiedRecord}>{shortDigest(e.unverifiedRecord)}</code>: the recorder wrote it, but nothing vouches for it</dd>{/if}
<dt>How it ended</dt><dd data-field={E('phase', 'outcome', 'verification', 'reason')}>{[e.phase && (e.phase === 'Concluded' ? 'Concluded' : `It ${PHASES[e.phase] ?? e.phase}`), e.outcome && `it ${OUTCOMES[e.outcome] ?? e.outcome}`, verificationLabel(e.verification)].filter(Boolean).join(', ') || 'Not recorded'}{#if e.reason}: <bdi>{e.reason}</bdi>{/if}</dd>
{#if e.pointer}<dt>Moved</dt><dd data-field={E('pointer')}>{v(e.pointer.before) || 'nothing'} to {v(e.pointer.after) || 'nothing'}</dd>{/if}
{#if e.impact}{@const ib = verdictBadge(e.impact)}<dt>Consumer impact</dt><dd data-field={E('impact')}><span class="badge {ib.tone}">{ib.label}</span>{#if e.impact.message}{' '}{e.impact.message}{/if}{#if gateLabel(e.impact.gate) !== 'Consumer impact'}{' '}({gateLabel(e.impact.gate)}){/if}</dd>{/if}
{#if e.since}<dt>Waiting since</dt><dd data-field={E('since')}><time datetime={e.since}>{timeLabel(e.since)}</time></dd>{/if}
{#if e.operationUID}<dt>Operation uid</dt><dd data-field={E('operationUID')}><code class="ef-mono">{e.operationUID}</code></dd>{/if}

<style>
  dd { margin: 0; min-inline-size: 0; }
  .ef-mono { font-family: var(--font-mono); }
</style>
