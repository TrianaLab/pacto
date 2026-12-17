// too-close, list-rhythm and focus-ring-overlap (visual direction A, maintainer feedback 8 and 10, 2026-12-17): on every
// route of the route map and the extra flow routes, every fold open, at 1280, 1440 and phone width, the category CAT of
// vqa-detect.js's layout detectors (which every other job of the suite only reports, window.__vqaPending).
import { scanRoutes, finish, shardOf } from './paths-lib.mjs';

const cat = process.env.CAT;
if (!['too-close', 'list-rhythm', 'focus-ring-overlap'].includes(cat)) { console.log('FAIL set CAT to too-close, list-rhythm or focus-ring-overlap'); process.exit(2); }
const { findings, errs, routes } = await scanRoutes(cat, { layout: true });
for (const e of errs) console.log('FAIL ' + e);
if (errs.length) process.exit(1);
finish(cat, findings, `${routes} routes at 1280, 1440 and 390`, shardOf()[0]);
