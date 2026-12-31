// The drill and Fix key grammar for a module on the first load (kit/post.ts): its builders from findings.ts alone, so
// importing them never pulls the Home selectors (shell/home.ts) into the entry chunk (TestFirstLoadBudget).
export { drillKey } from '../api/findings.ts';
