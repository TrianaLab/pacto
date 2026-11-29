<script lang="ts">
  // #/settings, listed in the sidebar as in the approved mockup (#600 P37-0). 511-S9 P15 draws
  // the guided settings here; until then the page says where the settings live.
  import ListPage from '../components/ListPage.svelte';
</script>

<ListPage view="settings">
  <p data-testid="settings-arrives">Guided settings arrive in a later release. Until then, read and change the chart values of your Pacto installation.</p>
</ListPage>

<style>
  p { margin: 0; }
</style>
