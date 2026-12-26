// too-close, list-rhythm and focus-ring-overlap (visual direction A, maintainer feedback 8 and 10, 2026-12-17): on every
// route of the route map and the extra flow routes, every fold open, at 1280, 1440 and phone width, the category CAT of
// vqa-detect.js's layout detectors (which every other job of the suite only reports, window.__vqaPending).
import { scanRoutes, finish, shardOf } from './paths-lib.mjs';

const cat = process.env.CAT;
if (!['too-close', 'list-rhythm', 'focus-ring-overlap', 'dead-column'].includes(cat)) { console.log('FAIL set CAT to too-close, list-rhythm, focus-ring-overlap or dead-column'); process.exit(2); }
// dead-column (maintainer finding 2026-12-26) judges columns side by side: at the three desktop widths, where they stand,
// on the page as it opens (a fold the reader opens grows its own column)
const sizes = cat === 'dead-column' ? [[1280, 800], [1440, 900], [1920, 1080]] : undefined;
const { findings, errs, routes } = await scanRoutes(cat, { layout: true, sizes, folds: !sizes });
for (const e of errs) console.log('FAIL ' + e);
if (errs.length) process.exit(1);
finish(cat, findings, `${routes} routes at ${sizes ? '1280, 1440 and 1920' : '1280, 1440 and 390'}`, shardOf()[0]);
