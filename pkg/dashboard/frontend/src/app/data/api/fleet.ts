// The fleet reads several areas share (frontend-11): one question, one cache entry per snapshot, whichever page asks.
import { knowPolicies } from '../status.ts';
import { ask, soft } from '../core.ts';
import { nameClusters } from '../../kit/human.ts';
import type { api } from '../../../lib/api.ts';

// An owner only an older revision names (team/payments and payments-team before payments) owns nothing to show (metrics-17).
export const ownsToday = (o: { services?: number }) => (o.services ?? 0) > 0;
// readTeams lists the teams that own a service now, once each; null when Pacto could not read the owners.
export const readTeams = (): Promise<string[] | null> => soft(ask('fleetEntities', { kinds: ['owner'], sort: 'name', limit: 500 }).then((l) => [...new Set((l.entities ?? []).filter(ownsToday).map((o) => o.label).filter(Boolean))]));
// readClusters is the hub and its member clusters; it rejects when they cannot be read.
// the clusters a field may name: the hub and every approved cluster (a pending one is no place to deliver to yet)
export const clusterNames = () => readClusters().then((j) => [j?.hub?.name, ...(j?.clusters ?? []).filter((c) => c.state === 'approved').map((c) => c.name)].filter((x): x is string => !!x));
export const readClusters = () => ask('fleetClusters').then((j) => { if (j) nameClusters([...(j.hub ? [j.hub] : []), ...(j.clusters ?? [])]); return j; });
// readEnvironments is Delivery's environments for a query (a service, a scope, nothing for every one); it rejects when
// they cannot be read.
// readRaw (Delivery's model) and every page ask through here, so one query shares one answer
// R11-04 (RC06): each read tells the status record every Stage's policy, so what publishing leaves to delivery is said from it
export const readEnvironments = (q: Parameters<typeof api.deliveryEnvironments>[0] = {}) => ask('deliveryEnvironments', q).then((e) => { knowPolicies(e?.environments); return e; }) as ReturnType<typeof api.deliveryEnvironments>;
