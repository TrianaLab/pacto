// raw-id (unified audit round 1, RC22; maintainer finding 2026-12-29): on every route of the route map and the extra
// routes, under every fixture a value comes from (the default, a thousand services, the long values and the empty fleet),
// folds and menus open, no visible text shows a raw form of kit/rawforms.ts (vqa-detect.js raw-id). Every other job only
// meets raw-id on the routes it opens; the chain view's digests passed because none opened it with a digest mono hid.
import { scanRoutes, finish, shardOf, FIXTURES } from './paths-lib.mjs';

const fixtures = FIXTURES.filter(([n]) => !process.env.FIX || process.env.FIX.split(',').includes(n));
const { findings, errs, routes } = await scanRoutes('raw-id', { fixtures, menus: true });
for (const e of errs) console.log('FAIL ' + e);
if (errs.length) process.exit(1);
finish('raw-id', findings, `${routes} routes under ${fixtures.map(([n]) => n).join(', ')}`, shardOf()[0]);
