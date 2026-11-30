// The ported dashboard (#600): the approved mockup's stylesheet and frame. Pages and their data arrive phase by phase.
import './styles.css';
import { mount } from 'svelte';
import Frame from './Frame.svelte';
import GlossTip from './kit/GlossTip.svelte';
import { installSelection } from './kit/selection.ts';

mount(Frame, { target: document.body });
// the glossary tooltip lives at the end of the page, as the mockup appends it at boot
mount(GlossTip, { target: document.body });
// hover, focus and shift-click on any data-ent mark: the linked selection
installSelection();
