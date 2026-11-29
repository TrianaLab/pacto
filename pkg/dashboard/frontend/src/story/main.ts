// The demo story's entry (plan #640). Built only by vite.story.config.js into the
// demo's story.js; the dashboard bundle never contains it (guard.test.ts).
import { mount } from 'svelte';
import { api } from '../lib/api.ts';
import { parseDeepLink, resume } from './engine.ts';
import type { Frame, StoryChanges } from './frames.types.ts';
import StoryApp from './StoryApp.svelte';

declare global {
  interface Window {
    // boot.js: resolves once the engine in the worker answers.
    __pactoReady?: Promise<unknown>;
    // boot.js: runs the agent's requests 1..k in the engine (P4).
    __pactoStoryWorld?: (k: number) => unknown;
    // boot.js: the engine's gzip size the demo build measured (version.json gzipBytes).
    __pactoDemoGzipBytes?: number;
  }
}

const ROOT = 'pacto-story-root';
const ready = window.__pactoReady ?? Promise.resolve();
const world = (k: number) => ready.then(() => window.__pactoStoryWorld?.(k));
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

// The opening and the ending; the story frames between them land in frames.ts (P6).
const bookend = (f: Pick<Frame, 'id' | 'act' | 'world' | 'narration' | 'action'> & { route: string }): Frame => ({
  ...f, optional: false, detected: '', pace: 'button', route: () => f.route,
  target: () => null, result: () => null, done: () => false, skip: async () => {},
});
const FRAMES: Frame[] = [
  bookend({ id: 'open', act: 'open', world: 1, route: '', action: 'Start the demo.',
    narration: 'An agent changed this platform a minute ago. Follow its three changes in the dashboard and see what Pacto let through.' }),
  bookend({ id: 'explore', act: 'end', world: 3, route: '#/fleet', action: 'Explore freely.',
    narration: "You followed an agent's changes through Pacto. The whole dashboard is yours now, with the same data." }),
];

// A hash route with no story state is a deep link into the full dashboard: no chrome,
// and the whole world, so every bookmark and docs link shows the complete fleet.
const hash = location.hash;
const story = parseDeepLink(location.search).frame !== null || resume(sessionStorage) !== null || !hash || hash === '#' || hash === '#/';
if (story) {
  let target = document.getElementById(ROOT);
  if (!target) {
    target = document.createElement('div');
    target.id = ROOT;
    const app = document.getElementById('app');
    app ? app.before(target) : document.body.prepend(target);
  }
  mount(StoryApp, { target, props: { frames: FRAMES, world, ready, changes, downloadBytes: window.__pactoDemoGzipBytes ?? null } });
} else {
  void world(3);
}
