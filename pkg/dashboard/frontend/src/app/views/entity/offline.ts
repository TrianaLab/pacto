// The offline export's area (#600, phase M11): the entity page drawn from the legacy reads a `pacto doc` export fixtures.
import EntityPage from './EntityPage.svelte';
import { page } from '../../router.ts';
import { load } from '../../data/shell/entity.ts';

export const pages = [page({ match: () => true, load, view: EntityPage })];
