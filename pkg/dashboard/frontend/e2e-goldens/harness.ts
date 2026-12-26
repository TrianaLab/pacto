// The UI goldens harness (redesign spec 6.5): the app's own stylesheet and its own drawing components, one state per
// page, so a pixel that moves in a shared component fails components.spec.ts. ?state=<name>&theme=light|dark.
import '../src/app/styles.css';
import { mount } from 'svelte';
import Harness from './Harness.svelte';

const q = new URLSearchParams(location.search);
document.documentElement.dataset.theme = q.get('theme') === 'dark' ? 'dark' : 'light';
mount(Harness, { target: document.body, props: { state: q.get('state') ?? '' } });
