// The composed-service read only the pages that act on a stack use (#452 composable blocks): the decision page draws a
// provision's changes under the heads the server folds the service into. Apart from entity.ts so the first load of the
// dashboard never carries it.
import { api, isServiceDetail } from '../../../lib/api.ts';
import { cached } from '../core.ts';
import { detail, type Stack } from './entity.ts';

// The service's configurations as the server folds them (fleet ServiceParts): each head with its parts, each part two
// heads share, each empty need and, when some needs were not read, why (unread). null for a service nothing folds in;
// a read that fails throws, so the page says it could not tell.
export async function serviceParts(name: string): Promise<Stack | null> {
  const l = await cached(`svc-key:${name}`, () => api.fleetEntities({ kinds: ['service'], name, limit: 5 }));
  const key = l?.entities?.find((e) => e.label === name)?.key;
  if (!key) throw new Error(`Pacto reads no service ${name}`);
  const d = await detail('service', key);
  if (!d || !isServiceDetail(d)) throw new Error(`Pacto reads no service ${name}`);
  return d.service.parts ?? null;
}
