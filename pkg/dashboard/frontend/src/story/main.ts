// The demo story's entry (plan #640). Built only by vite.story.config.js into the
// demo's story.js; the dashboard bundle never contains it (guard.test.ts).
import { mount } from 'svelte';
import { api } from '../lib/api.ts';
import { parseDeepLink } from './engine.ts';
import type { StoryChanges } from './frames.types.ts';
import { FRAMES, readFacts } from './frames.ts';
import StoryApp from './StoryApp.svelte';

declare global {
  interface Window {
    // boot.js: resolves once the engine in the worker answers.
    __pactoReady?: Promise<unknown>;
    // boot.js: runs the agent's requests 1..k in the engine (P4).
    __pactoStoryWorld?: (k: number) => unknown;
  }
}

const ROOT = 'pacto-story-root';
const ready = window.__pactoReady ?? Promise.resolve();
// Each world step re-reads what the frames' routes name: a request adds what they open.
const world = (k: number) => ready.then(() => window.__pactoStoryWorld?.(k)).then(() => readFacts());
// Request 1 is stamped at boot minus 60 s; the ending reads everything after that.
const since = new Date(Date.now() - 120_000).toISOString();

async function changes(): Promise<StoryChanges> {
  const [page, overview] = await Promise.all([
    api.audit({ since, action: ['refused', 'published', 'approved'], limit: 10 }),
    api.fleetOverview(),
  ]);
  return {
    changed: [...(page.events ?? [])].reverse().map((e) => ({
      action: e.action ?? '',
      what: [e.object, e.tags?.find((t) => /^\d/.test(t))].filter(Boolean).join(' '),
    })),
    services: overview.summary.services,
    domains: overview.summary.domains,
  };
}

// A hash route is a deep link into the full dashboard, even mid-story: no chrome, and
// the whole world, so every bookmark and docs link shows the complete fleet. A bare URL
// opens the story (StoryApp resumes the frame a story in this tab was at).
const hash = location.hash;
// A generated fleet (?fleet=N) has no story world. boot.js decides the same way.
const story = !new URLSearchParams(location.search).has('fleet')
  && (parseDeepLink(location.search).frame !== null || !hash || hash === '#');
if (story) {
  let target = document.getElementById(ROOT);
  if (!target) {
    target = document.createElement('div');
    target.id = ROOT;
    const app = document.getElementById('app');
    app ? app.before(target) : document.body.prepend(target);
  }
  // The engine's gzip size the demo build measured (version.json gzipBytes, Decision 17).
  const root = target;
  fetch(new URL('version.json', document.baseURI))
    .then((r) => r.json()).then((v) => (typeof v?.gzipBytes === 'number' ? v.gzipBytes : null)).catch(() => null)
    .then((downloadBytes) => {
      mount(StoryApp, { target: root, props: { frames: FRAMES, world, ready, changes, downloadBytes } });
      // The chrome is interactive, with no engine needed (e2e/story-timing.spec.ts).
      performance.mark('pacto:open-ready');
    });
}
