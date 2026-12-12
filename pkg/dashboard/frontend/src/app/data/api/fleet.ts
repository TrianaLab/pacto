// The fleet reads several areas share (frontend-11): one question, one cache entry per snapshot, whichever page asks.
import { ask, soft } from '../core.ts';
import type { api } from '../../../lib/api.ts';

// An owner only an older revision names (team/payments and payments-team before payments) owns nothing to show (metrics-17).
export const ownsToday = (o: { services?: number }) => (o.services ?? 0) > 0;
// readTeams lists the teams that own a service now, once each; null when Pacto could not read the owners.
export const readTeams = (): Promise<string[] | null> => soft(ask('fleetEntities', { kinds: ['owner'], sort: 'name', limit: 500 }).then((l) => [...new Set((l.entities ?? []).filter(ownsToday).map((o) => o.label).filter(Boolean))]));
// readClusters is the hub and its member clusters; it rejects when they cannot be read.
export const readClusters = () => ask('fleetClusters');
// readEnvironments is Delivery's environments for a query (a service, a scope, nothing for every one); it rejects when
// they cannot be read.
// one cache key per query, however it is spelled: readRaw (Delivery's model) and every page share the answer
export const readEnvironments = (q: Parameters<typeof api.deliveryEnvironments>[0] = {}) => ask('deliveryEnvironments', Object.fromEntries(Object.entries(q ?? {}).filter(([, v]) => v !== undefined && v !== '')) as typeof q);
