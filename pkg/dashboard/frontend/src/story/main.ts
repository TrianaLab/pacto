// The demo story's entry. Built only by vite.story.config.js into the
// demo's story.js; the dashboard bundle never contains it (guard.test.ts).
import { mount } from 'svelte';
import { api } from '../lib/api.ts';
import type { StoryChanges } from './frames.types.ts';
import { FIX_STORY } from './frames.ts';
import { DELIVERY, ENVIRONMENT, OFFER, PREVIEW, REQUEST, WHO_BREAKS } from './demos.ts';
import StoryApp from './StoryApp.svelte';

declare global {
  interface Window {
    // boot.js: resolves once the engine in the worker answers.
    __pactoReady?: Promise<unknown>;
    // boot.js: runs the agent's requests 1..k in the engine (the story boots before them).
    __pactoStoryWorld?: (k: number) => unknown;
    // boot.js: whether the page opened the story (a bare address or ?frame), read before
    // the dashboard lands a bare address on #/.
    __pactoStoryMode?: boolean;
  }
}

const ROOT = 'pacto-story-root';
const ready = window.__pactoReady ?? Promise.resolve();
// One demo per user story (#600 M16 phase 12b), the long tour first, then who a change breaks; each brings the engine to what its frames need.
const STORIES = [FIX_STORY, WHO_BREAKS, DELIVERY, OFFER, REQUEST, ENVIRONMENT, PREVIEW];
// Leaving the story opens the full dashboard over the whole world: the agent's three requests run then.
const whole = () => ready.then(() => window.__pactoStoryWorld?.(3));
// The reader's records are the ones after the page loaded.
const since = new Date(Date.now() - 5_000).toISOString();

// What changed is what the reader did: the records after the page loaded but those the engine wrote while it brought a
// frame's world (setup: the agent's requests, a held change approved for a later frame), so an ending lists only what its
// story did (cold test W8: See who a change breaks listed two publishes it never made).
async function changes(setup: readonly [number, number][] = []): Promise<StoryChanges> {
  const [page, overview] = await Promise.all([
    api.audit({ since, action: ['published', 'approved'], limit: 10 }),
    api.fleetOverview(),
  ]);
  const bySetup = (time: string) => { const at = Date.parse(time); return setup.some(([a, b]) => at >= a - 1000 && at <= b + 1000); };
  return {
    changed: [...(page.events ?? [])].filter((e) => !bySetup(e.time)).reverse().map((e) => ({
      action: e.action ?? '',
      what: [e.object, e.tags?.find((t) => /^\d+\.\d+\.\d+$/.test(t))].filter(Boolean).join(' '),
    })),
    // the services are the served fact services.declared (pkg/facts) the overview carries, never a count of its own
    services: overview.facts?.find((f) => f.key === 'services.declared')?.total ?? 0,
    domains: overview.summary.domains,
  };
}

// A hash route is a deep link into the full dashboard, even mid-story: no chrome, and
// the whole world, so every bookmark and docs link shows the complete fleet. A bare URL
// opens the story (StoryApp resumes the frame a story in this tab was at). boot.js
// decides it before the dashboard lands a bare address on #/.
const story = window.__pactoStoryMode === true;
if (story) {
  let target = document.getElementById(ROOT);
  if (!target) {
    target = document.createElement('div');
    target.id = ROOT;
    // First in the page, so the demo bar sits above the dashboard in the page flow.
    document.body.prepend(target);
  }
  // The engine's gzip size the demo build measured (version.json gzipBytes, Decision 17).
  const root = target;
  fetch(new URL('version.json', document.baseURI))
    .then((r) => r.json()).then((v) => (typeof v?.gzipBytes === 'number' ? v.gzipBytes : null)).catch(() => null)
    .then((downloadBytes) => {
      mount(StoryApp, { target: root, props: { stories: STORIES, whole, ready, changes, downloadBytes } });
      // The chrome is interactive, with no engine needed (e2e/story-timing.spec.ts).
      performance.mark('pacto:open-ready');
    });
}
