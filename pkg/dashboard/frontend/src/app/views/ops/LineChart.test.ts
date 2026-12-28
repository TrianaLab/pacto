// lineChart(): a series that is not a percent takes its ceiling from the data, so a lead time above 100 h is drawn,
// never clipped off the top (#600 M16 phase 13b-1, the Time to prod chart).
import { describe, expect, it } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import LineChart from './LineChart.svelte';

const ticks = (t: HTMLElement) => [...t.querySelectorAll('text[text-anchor="end"]')].map((e) => e.textContent ?? '');

describe('LineChart', () => {
  it('hours above 100 stay inside the chart, and percent keeps its 100 ceiling', () => {
    const t = document.createElement('div');
    document.body.appendChild(t);
    const c = mount(LineChart, { target: t, props: { id: 'ttp', labels: ['w1', 'w2', 'w3'], series: [{ name: 'Time to prod', col: 'red', pts: [20, 150, 310] }], yfmt: (v: number) => v + ' h' } });
    flushSync();
    const top = Math.max(...ticks(t).map((x) => parseFloat(x)));
    expect(top).toBeGreaterThanOrEqual(310);
    expect(ticks(t).length, 'a readable number of gridlines').toBeLessThanOrEqual(11);
    unmount(c);
    const p = mount(LineChart, { target: t, props: { labels: ['w1', 'w2'], series: [{ name: 'Match', col: 'red', pts: [90, 99] }] } });
    flushSync();
    expect(Math.max(...ticks(t).map((x) => parseFloat(x)))).toBe(100);
    unmount(p); t.remove();
  });

  it('draws at its cell width, so its text never scales: the viewBox is the drawn size in pixels', () => {
    const css = readFileSync(join(process.cwd(), 'src/app/styles/views.css'), 'utf8');
    expect(css).toMatch(/\.lc-w\s*\{[^}]*inline-size:\s*100%/);
    const src = readFileSync(join(process.cwd(), 'src/app/views/ops/LineChart.svelte'), 'utf8');
    expect(src).toMatch(/viewBox="0 0 \{W\} \{H\}" width=\{W\} height=\{H\}/);
  });

  it('reserves room on the right for each end label, so it never runs into the next figure', () => {
    const t = document.createElement('div');
    document.body.appendChild(t);
    const c = mount(LineChart, { target: t, props: { id: 'ttp', labels: ['w1', 'w2', 'w3'], series: [{ name: 'Lead time to production', col: 'red', pts: [2, 3, 3.7] }], yfmt: (v: number) => v + ' h' } });
    flushSync();
    const svg = t.querySelector('svg')!, end = svg.querySelector('text[font-size="12"]')!;
    const W = Number(svg.getAttribute('width'));
    expect(Number(end.getAttribute('x')) + 7 * end.textContent!.length, 'the end label fits inside the drawn width').toBeLessThanOrEqual(W);
    // at the narrowest drawing (320 px) the name would take over half of it: the value alone, the plot keeps its width
    expect(end.textContent).toBe('3.7 h');
    unmount(c);
    const n = mount(LineChart, { target: t, props: { labels: ['w1', 'w2'], series: [{ name: 'Match', col: 'red', pts: [90, 99] }] } });
    flushSync();
    expect(t.querySelector('text[font-size="12"]')!.textContent, 'a short name stays beside its value').toBe('Match 99%');
    unmount(n); t.remove();
  });
});
