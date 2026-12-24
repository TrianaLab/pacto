// The ax lane's count facts (unified audit round 12, lane ax; RC12). Every figure a Changes, Stage, gate, ladder, contract
// or target page shows that is not a fleet fact is registered here and spread into REGISTRY (data/facts.registry.ts), so it
// has one key, unit and scope: its surface draws it through figAttrs(key, object), facts.figures.test.ts fails a keyless
// one and facts.property.test.ts holds the key to a surface.
import type { FactDef } from '../facts.registry.ts';

export const AX_FACTS = {
  // ── Changes ──
  'changes.window': { unit: 'revision', scope: 'object', read: 'fleet/history', what: 'revisions of one service inside the history window and filters, of all it lists' },
  'changes.history': { unit: 'revision', scope: 'object', read: 'fleet/history', what: 'revisions (or patches) one history section lists' },
  'changes.refusals': { unit: 'refusal', scope: 'object', read: 'impact', what: 'refusals of one change past the three it shows' },
  'changes.unlisted': { unit: 'consumer', scope: 'object', read: 'impact', what: 'affected consumers of one group the impact answer counts and does not list' },
  'check.services': { unit: 'service', scope: 'view', read: 'fleet/entities?kinds=service', what: 'declared services the Check a change picker searches' },
  // ── a gate and a ladder ──
  'gate.held': { unit: 'service', scope: 'object', read: 'block/plan', what: 'services whose promotions into one environment a gate would hold' },
  'gate.stages': { unit: 'Stage', scope: 'object', read: 'delivery/environments', what: 'Stages into one environment that set one gate' },
  'gate.waiting': { unit: 'change', scope: 'object', read: 'delivery/environments', what: 'changes a gate would keep waiting now' },
  'ladder.steps': { unit: 'step', scope: 'object', read: 'block/list', what: 'environments along one ladder' },
  // ── a contract and a target ──
  'contract.sections': { unit: 'section', scope: 'object', read: 'fleet/entities/revision', what: 'sections a contract revision may declare, of which the page says how many it declares' },
  'contract.envs.unlisted': { unit: 'environment', scope: 'object', read: 'fleet/entities/revision', what: 'environments of a revision the answer counts and does not list' },
  'contract.limits.unlisted': { unit: 'limitation', scope: 'object', read: 'fleet/entities/revision', what: 'limitations of a revision the answer counts and does not list' },
  'contract.lines': { unit: 'line', scope: 'object', read: 'fleet/entities/revision', what: 'lines of the pacto.yaml a revision\'s bundle holds' },
  'sbom.packages': { unit: 'package', scope: 'object', read: 'vulnerabilities', what: 'packages a revision\'s SBOM lists, with its licences' },
  'target.unrun': { unit: 'check', scope: 'object', read: 'fleet/entities/target', what: 'required checks of a target no source reports, so they could not run' },
} as const satisfies Record<string, FactDef>;
