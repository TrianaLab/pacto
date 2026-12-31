// dead-end (unified audit plan, amendment 2026-12-17): on every route of the route map and the extra flow routes, a
// notice, empty state, callout or refusal message that says something cannot happen holds a link or a button that moves
// the reader forward (vqa-detect.js dead-end, which path-graph.mjs also runs after every interaction).
import { scanRoutes, finish, shardOf } from './paths-lib.mjs';

const { findings, errs, routes } = await scanRoutes('dead-end');
for (const e of errs) console.log('FAIL ' + e);
if (errs.length) process.exit(1);
finish('dead-end', findings, `${routes} routes`, shardOf()[0]);
