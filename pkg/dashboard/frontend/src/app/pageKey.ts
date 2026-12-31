// The page an address shows: tabs of one page are one page, so changing tab keeps the page mounted. Its own module (no
// Svelte import) so the divergence detector reads the same rule in node (e2e-functional/fact-divergence-lib.mjs).
export const pageKey = (path: string) => path.replace(/^\/services\/([^/]+)\/(history|cost)\/?$/, '/services/$1').replace(/^\/delivery\/(history|published|stages|autonomy)\/?$/, '/delivery').replace(/^\/settings\/[a-z]+\/?$/, '/settings').replace(/^\/build\/path\/sources\/(touched|repositories)\/?$/, '/build/path/sources').replace(/\/$/, '');
