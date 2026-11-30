// The ported dashboard (#600): the approved mockup's stylesheet and frame, the page for the address and the data layer
// that feeds them from the generated SDK and the real poll.
import './styles.css';
import { mount } from 'svelte';
import Root from './Root.svelte';
import GlossTip from './kit/GlossTip.svelte';
import { installSelection } from './kit/selection.ts';
import { installActing } from './kit/acting.ts';
import { installPost } from './kit/post.ts';
import { installHooks } from './hooks.ts';
import { loadFrame } from './data/frame.svelte.ts';
import { startLive } from './data/live.svelte.ts';
import { installPalette } from './data/api/home.ts';

if (!location.hash) history.replaceState(null, '', '#/');
mount(Root, { target: document.body });
// the glossary tooltip lives at the end of the page, as the mockup appends it at boot
mount(GlossTip, { target: document.body });
// hover, focus and shift-click on any data-ent mark: the linked selection
installSelection();
// data-act buttons confirm with the server's plan; the page post-processors run after every change of the page
installActing();
installPost();
installHooks();
void loadFrame();
// the palette searches the fleet as you type
installPalette();
startLive();
