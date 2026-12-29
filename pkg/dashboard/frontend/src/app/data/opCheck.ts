// Split from verdict.ts so the first load carries none of it: only the day-2 operation dialogs read it.
import { checkTri, gateLabel, fails, passes, type GateVerdict } from './verdict.ts';
import { holds } from './status.ts';
import { toneOf } from './states.ts';

// cold test 14 C8: the checks a day-2 operation's plan runs, in plain sentences: one table every operation dialog reads, so a
// check code (pacto.destructive) never reaches a person. A check the table does not know reads its gate in words and Pacto's
// own message. tone: the glyph tone it draws (kit toneGlyph).
const OP_CHECK: Record<string, Partial<Record<'Pass' | 'Fail' | 'Unknown', string>>> = {
  'pacto.restore': { Pass: 'It can be restored as asked.', Fail: 'It cannot be restored as asked' },
  'pacto.backup': { Pass: 'It can be backed up as asked.', Fail: 'It cannot be backed up as asked' },
  'pacto.destructive': { Unknown: 'It replaces data, so a person approves it before it runs.', Pass: 'It replaces no data.' },
  'pacto.deleteData': { Unknown: 'It deletes data, so a person approves it before it runs.', Pass: 'It deletes only what the retire kept.', Fail: 'It cannot delete that data' },
};
export function opCheckLine(v: Pick<GateVerdict, 'gate' | 'result' | 'message'> & { citation?: Record<string, string> | null }): { text: string; tone: 'ok' | 'warn' | 'err' } {
  // R18-03 (RC10): a check that passed only in that it ran says what it holds the change on, never "ok"
  const h = holds(v as { citation?: { holds?: string } | null });
  if (h) return { text: `${gateLabel(v.gate)}: ${h}.`, tone: 'warn' };
  const r = (passes(v) || fails(v) ? v.result : 'Unknown') as 'Pass' | 'Fail' | 'Unknown';
  const tone = toneOf('verdict.result', r, 'warn') as 'ok' | 'warn' | 'err';
  const own = OP_CHECK[v.gate]?.[r];
  const fix = r === 'Fail' && v.citation?.next ? ` To fix: ${v.citation.next.replace(/([^.])$/, '$1.')}` : '';
  if (own) return { text: r === 'Fail' ? `${own}: ${v.message ?? ''}.${fix}`.replace(/: \.$/, '.').replace(/\.\./g, '.') : own, tone };
  return { text: `${gateLabel(v.gate)}: ${checkTri(v.result).toLowerCase()}${v.message ? `, ${v.message}` : ''}.${fix}`, tone };
}
// R9 M-F2: the one operation registry (data/flows/ops.ts), named here with the checks the operation dialogs read
export { OPS, ACTS, OP_VERB, actOf, confirmSaid, type OpSpec, type OpId } from './flows/ops.ts';
