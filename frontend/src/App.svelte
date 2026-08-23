<script lang="ts">
  import { onMount } from 'svelte';
  import { S, boot } from './lib/stores.svelte';
  import { api } from './lib/api';
  import Icon from './lib/Icon.svelte';
  import Topbar from './views/Topbar.svelte';
  import Timeline from './views/Timeline.svelte';
  import Inventory from './views/Inventory.svelte';
  import Editor from './views/Editor.svelte';
  import Settings from './views/Settings.svelte';
  import Setup from './views/Setup.svelte';
  import AssetWizard from './views/AssetWizard.svelte';
  import Toasts from './views/Toasts.svelte';
  import RestoreModal from './views/RestoreModal.svelte';
  import BulkDeleteModal from './views/BulkDeleteModal.svelte';

  onMount(() => {
    void boot();
  });
</script>

<div class="titlebar" style="--wails-draggable:drag" ondblclick={() => api.ToggleMaximise()} role="presentation">
  <div class="brand">
    <span class="brand-mark"><Icon name="aperture" size={15} strokeWidth={1.6} /></span>
    <span class="t-label brand-name">Sephiria Save Manager</span>
  </div>
  <div class="win-controls" style="--wails-draggable:no-drag">
    <button class="win-btn" title="Minimise" aria-label="Minimise" onclick={() => api.MinimiseWindow()}>
      <Icon name="minus" size={14} />
    </button>
    <button class="win-btn" title="Maximise" aria-label="Maximise" onclick={() => api.ToggleMaximise()}>
      <Icon name="square" size={11} />
    </button>
    <button
      class="win-btn win-close"
      title="Hide to tray - hotkeys stay active"
      aria-label="Hide to tray"
      onclick={() => api.HideWindow()}
    >
      <Icon name="x" size={14} />
    </button>
  </div>
</div>

{#if !S.booted}
  <div class="boot"></div>
{:else if !S.state?.saveDirValid}
  <Setup />
{:else if S.showWizard}
  <AssetWizard />
{:else}
  <Topbar />
  <main>
    {#if S.view === 'timeline'}
      <Timeline />
    {:else if S.view === 'inventory'}
      <Inventory />
    {:else if S.view === 'editor'}
      <Editor />
    {:else}
      <Settings />
    {/if}
  </main>
{/if}

<Toasts />
{#if S.pendingRestore}
  <RestoreModal />
{/if}
{#if S.pendingBulkDelete}
  <BulkDeleteModal />
{/if}

<style>
  .titlebar {
    flex: 0 0 40px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding-left: 14px;
    background: var(--page);
    border-bottom: 1px solid var(--line);
  }

  .brand {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .brand-mark {
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border-radius: 7px;
    background: var(--accent-wash);
    color: var(--accent);
  }

  .brand-name {
    color: var(--ink-faint);
  }

  .win-controls {
    display: flex;
    align-self: stretch;
  }

  .win-btn {
    display: grid;
    place-items: center;
    width: 46px;
    color: var(--ink-faint);
    transition: background-color var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out);
  }

  .win-btn:hover {
    background: color-mix(in srgb, var(--page), var(--ink) 7%);
    color: var(--ink);
  }

  .win-close:hover {
    background: var(--danger);
    color: var(--card);
  }

  .boot {
    flex: 1;
    background: var(--page);
  }

  main {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }
</style>
