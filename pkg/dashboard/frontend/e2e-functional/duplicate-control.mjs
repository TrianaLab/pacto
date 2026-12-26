// duplicate-control (maintainer, 2026-12-20): on every route of the route map and the extra flow routes, at 1440 once
// its data settled and again with every fold open, no screen draws two visible controls with the same accessible name and
// the same action (vqa-detect.js __vqaDupCtl). The Audit log drew Ask an agent twice; AgentPrompt now keeps one per screen.
// R8-29 (RC63): and no container (a section, card, dialog, drawer, form or the header's actions) draws two primaries.
import { scanRoutes, finish, shardOf } from './paths-lib.mjs';

const { findings, errs, routes } = await scanRoutes('duplicate-control');
for (const e of errs) console.log('FAIL ' + e);
if (errs.length) process.exit(1);
finish('duplicate-control', findings, `${routes} routes`, shardOf()[0]);
