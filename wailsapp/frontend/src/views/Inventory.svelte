<script lang="ts">
  // The inventory grid as its own view. It shares EditorSave with the field
  // editor, so a write still takes a pre-edit snapshot and verifies itself.
  import type { ChangeVM, EditorVM } from '../lib/api';
  import { api } from '../lib/api';
  import { S, toast, refreshData, refreshState } from '../lib/stores.svelte';
  import { slotChanges, registryChanges } from '../lib/inventory';
  import Icon from '../lib/Icon.svelte';
  import InventoryEditor, { type InvPending } from './InventoryEditor.svelte';

  let vm = $state<EditorVM | null>(null);
  let loadError = $state('');
  let invPending = $state<Record<string, InvPending>>({});
  let registryToggle = $state(false);
  let confirming = $state(false);
  let saving = $state(false);

  let pendingList = $derived(Object.values(invPending));
  let changes = $derived<ChangeVM[]>([
    ...pendingList.flatMap(slotChanges),
    ...registryChanges(pendingList, registryToggle, vm?.issuedItemInstanceIdCount),
  ]);

  async function load() {
    loadError = '';
    try {
      vm = await api.EditorLoad();
      invPending = {};
    } catch (e) {
      loadError = String(e);
    }
  }

  $effect(() => {
    void load();
  });

  async function save() {
    saving = true;
    try {
      const res = await api.EditorSave(changes);
      confirming = false;
      if (res.status === 'ok') {
        toast('success', res.message);
        invPending = {};
        await load();
        await refreshData();
        await refreshState();
      } else {
        toast(res.status === 'unchanged' ? 'info' : 'error', res.message);
      }
    } finally {
      saving = false;
    }
  }
</script>

<div class="wrap">
  {#if loadError}
    <div class="load-err">
      <Icon name="alert" size={18} />
      <p class="t-body">{loadError}</p>
      <button class="btn btn-secondary" onclick={load}>Try again</button>
    </div>
  {:else if !vm}
    <div class="loading"></div>
  {:else if !vm.inRun}
    <div class="empty">
      <Icon name="grid" size={22} />
      <p class="t-body">No run in progress on {vm.slot.replace('SLOT', 'slot ')}.</p>
      <p class="t-meta">The inventory lives in the run file, so there is nothing to edit until a run is under way.</p>
    </div>
  {:else if !vm.hasInventory}
    <div class="empty">
      <Icon name="grid" size={22} />
      <p class="t-body">This save defines no inventory slots.</p>
    </div>
  {:else}
    <div class="body">
      <InventoryEditor grid={vm.inventory} bind:invPending bind:registryToggle />
    </div>

    {#if pendingList.length > 0}
      <div class="tray card">
        <span class="t-body tray-count">
          <strong class="tnum">{pendingList.length}</strong>
          {pendingList.length === 1 ? 'slot' : 'slots'} changed
          <span class="chip chip-accent">{changes.length} fields</span>
        </span>
        <span class="t-meta">
          {#if vm.gameRunning}
            Sephiria is running. Quit to the main menu and close the game first, or it will
            overwrite this at its next autosave.
          {:else}
            Previous state is snapshotted first.
          {/if}
        </span>
        <div class="tray-spacer"></div>
        <button class="btn btn-ghost" onclick={() => (invPending = {})}>Discard</button>
        <button
          class="btn btn-primary"
          disabled={vm.gameRunning || saving}
          title={vm.gameRunning ? 'Close Sephiria first; the game overwrites edits at its next autosave.' : ''}
          onclick={() => (confirming = true)}
        >
          <Icon name="check" size={15} />
          Save changes
        </button>
      </div>
    {/if}
  {/if}
</div>

{#if confirming}
  <div class="scrim" role="presentation" onclick={() => (confirming = false)}>
    <div
      class="dialog card"
      role="dialog"
      aria-modal="true"
      aria-label="Confirm inventory changes"
      tabindex="-1"
      onclick={(e) => e.stopPropagation()}
      onkeydown={(e) => {
        if (e.key === 'Escape') confirming = false;
      }}
    >
      <h2 class="t-headline">Write {changes.length} fields to {vm?.slot}?</h2>
      <p class="t-body">
        The current save is snapshotted first, so this is undoable with the undo hotkey.
      </p>
      <div class="dialog-actions">
        <button class="btn btn-ghost" onclick={() => (confirming = false)}>Cancel</button>
        <button class="btn btn-primary" disabled={saving} onclick={save}>
          {saving ? 'Saving...' : 'Write changes'}
        </button>
      </div>
    </div>
  </div>
{/if}

<style>
  .wrap {
    position: relative;
    height: 100%;
    overflow: hidden;
  }

  .body {
    height: 100%;
    overflow-y: auto;
    padding: 20px 24px 88px;
  }

  .load-err,
  .empty {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 8px;
    height: 100%;
    color: var(--ink-soft);
    text-align: center;
    padding: 0 32px;
  }

  .loading {
    height: 100%;
  }

  .tray {
    position: absolute;
    left: 24px;
    right: 24px;
    bottom: 16px;
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 16px;
    box-shadow: var(--shadow-2);
    animation: tray-in var(--dur) var(--ease-out);
    z-index: 20;
  }

  @keyframes tray-in {
    from {
      opacity: 0;
      transform: translateY(10px);
    }
  }

  .tray-spacer {
    flex: 1;
  }

  .tray-count {
    display: flex;
    align-items: center;
    gap: 8px;
    white-space: nowrap;
  }

  .scrim {
    position: fixed;
    inset: 0;
    background: var(--scrim);
    display: grid;
    place-items: center;
    z-index: 40;
  }

  .dialog {
    width: min(460px, calc(100vw - 48px));
    padding: 20px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .dialog-actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 6px;
  }
</style>
