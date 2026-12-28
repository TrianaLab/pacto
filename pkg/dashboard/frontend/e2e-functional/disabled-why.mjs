// disabled-why (R11-16, RC02): on every route of the route map and the extra flow routes, a control the reader sees
// disabled says why beside it (vqa-detect.js disabled-why), the one permission and enablement result rendered at the
// action's home, never a greyed button alone.
import { scanRoutes, finish, shardOf } from './paths-lib.mjs';

const { findings, errs, routes } = await scanRoutes('disabled-why');
for (const e of errs) console.log('FAIL ' + e);
if (errs.length) process.exit(1);
finish('disabled-why', findings, `${routes} routes`, shardOf()[0]);
