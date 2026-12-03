import { describe, it, expect } from 'vitest';
import { deliveryMap } from './deliveryMap.ts';
import type { DeliveryEnvironments, DeliveryInbox } from './api.ts';

const env = (byEnvironment: object[]) => ({ counts: { byEnvironment } }) as unknown as DeliveryEnvironments;
const inbox = (o: object) => o as unknown as DeliveryInbox;

describe('deliveryMap', () => {
  it('draws the ladder as one line, proposals as muted lines and the held count on the segment into its environment', () => {
    const m = deliveryMap(env([{ environment: 'dev', stages: 2 }, { environment: 'staging', stages: 3, upstream: ['dev'] }, { environment: 'prod', stages: 1, upstream: ['dev', 'staging'] }]), inbox({
      ladder: { declared: [{ name: 'dev', source: 'chart' }, { name: 'staging', upstream: 'dev', source: 'chart' }, { name: 'prod', upstream: 'staging', source: 'chart' }], proposal: [{ name: 'perf', upstream: 'staging', source: 'namespaces *-perf' }] },
      byEnvironment: [{ environment: 'prod', held: 2, upstream: ['staging', 'dev'] }],
    }));
    expect(m.lines.map((l) => [l.id, l.path, !!l.inferred])).toEqual([['ladder', ['dev', 'staging', 'prod'], false], ['proposed:perf', ['staging', 'perf'], true]]);
    expect(m.stations.find((s) => s.id === 'perf')).toMatchObject({ inferred: true, source: 'proposed from namespaces *-perf' });
    // prod's upstream names dev through staging: only staging feeds it directly.
    expect(m.stations.find((s) => s.id === 'prod')!.ups).toEqual(['staging']);
    expect(m.markers).toEqual([{ id: 'wait:prod', line: 'ladder', from: 'staging', to: 'prod', env: 'prod', n: 2 }]);
  });

  it('without a ladder, draws every chain of direct upstream links and leaves an entry\'s waits on its station', () => {
    const m = deliveryMap(env([{ environment: 'a' }, { environment: 'b', upstream: ['a'] }, { environment: 'c', upstream: ['a', 'b'] }]), inbox({ byEnvironment: [{ environment: 'a', held: 1 }] }));
    expect(m.lines).toEqual([{ id: 'path:0', name: 'a to c', path: ['a', 'b', 'c'] }]);
    expect(m.markers).toEqual([]);
    expect(m.stations.find((s) => s.id === 'a')!.held).toBe(1);
  });

  it('draws nothing from nothing', () => {
    expect(deliveryMap(null, null)).toEqual({ stations: [], lines: [], markers: [] });
  });
});
