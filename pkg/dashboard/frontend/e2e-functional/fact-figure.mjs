// fact-figure (arch lane B, RC12 RC13): on every route of the route map and the extra flow routes, at 1440 once its data
// settled and again with every fold open, every figure carries its fact key and its scope and window or as-of in words
// (vqa-detect.js __vqaFactFigs): kit/Num.svelte draws a figure only from a fact result, and a figure drawn any other way
// fails here.
import { scanRoutes, finish, shardOf } from './paths-lib.mjs';

const { findings, errs, routes } = await scanRoutes('fact-figure');
for (const e of errs) console.log('FAIL ' + e);
if (errs.length) process.exit(1);
finish('fact-figure', findings, `${routes} routes`, shardOf()[0]);
