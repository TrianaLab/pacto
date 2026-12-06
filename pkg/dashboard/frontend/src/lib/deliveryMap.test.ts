import { describe, it, expect } from 'vitest';
import { deliveryMap } from './deliveryMap.ts';
import type { DeliveryEnvironments, DeliveryInbox } from './api.ts';

const env = (byEnvironment: object[]) => ({ counts: { byEnvironment } }) as unknown as DeliveryEnvironments;
const inbox = (o: object) => o as unknown as DeliveryInbox;

describe('deliveryMap', () => {
  it('orders the ladder, proposals and the held count by promotion order', () => {
    const m = deliveryMap(env([{ environment: 'prod', stages: 1, upstream: ['dev', 'staging'] }, { environment: 'staging', stages: 3, upstream: ['dev'] }, { environment: 'dev', stages: 2 }]), inbox({
      ladder: { declared: [{ name: 'dev', source: 'chart' }, { name: 'staging', upstream: 'dev', source: 'chart' }, { name: 'prod', upstream: 'staging', source: 'chart' }], proposal: [{ name: 'perf', upstream: 'staging', source: 'namespaces *-perf' }] },
      byEnvironment: [{ environment: 'prod', held: 2, upstream: ['staging', 'dev'] }],
    }));
    // the ladder names prod and perf after staging, and staging after dev: one step keeps the reads' order
    expect(m.stations.map((s) => s.id)).toEqual(['dev', 'staging', 'prod', 'perf']);
    expect(m.stations.find((s) => s.id === 'perf')).toMatchObject({ inferred: true, source: 'proposed from namespaces *-perf' });
    // prod's upstream names dev through staging: only staging feeds it directly.
    expect(m.stations.find((s) => s.id === 'prod')).toMatchObject({ ups: ['staging'], held: 2 });
  });

  it('without a ladder, orders by the upstream links and survives a cycle', () => {
    const m = deliveryMap(env([{ environment: 'c', upstream: ['a', 'b'] }, { environment: 'b', upstream: ['a'] }, { environment: 'a' }]), inbox({ byEnvironment: [{ environment: 'a', held: 1 }] }));
    expect(m.stations.map((s) => s.id)).toEqual(['a', 'b', 'c']);
    expect(m.stations[0].held).toBe(1);
    const cyc = deliveryMap(env([{ environment: 'loop', upstream: ['loop2'] }, { environment: 'loop2', upstream: ['loop'] }]), null);
    expect(cyc.stations.map((s) => s.id).sort()).toEqual(['loop', 'loop2']);
  });

  it('draws nothing from nothing', () => {
    expect(deliveryMap(null, null)).toEqual({ stations: [] });
  });
});
