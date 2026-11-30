// The ported dashboard (#600): the approved mockup's stylesheet and frame. Pages and their data arrive phase by phase.
import './styles.css';
import { mount } from 'svelte';
import Frame from './Frame.svelte';

mount(Frame, { target: document.body });
