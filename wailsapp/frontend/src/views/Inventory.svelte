<script lang="ts">
  // The inventory grid as its own view. It shares EditorSave with the field
  // editor, so a write still takes a pre-edit snapshot and verifies itself.
  import type { ChangeVM, EditorVM } from '../lib/api';
  import { api } from '../lib/api';
  import { S, toast, refreshData, refreshState } from '../lib/stores.svelte';
  import { slotChanges, registryChanges } from '../lib/inventory';
  import Icon from '../lib/Icon.svelte';
  import StatGrants from "./StatGrants.svelte";
  import InventoryEditor, { type InvPending } from './InventoryEditor.svelte';

  let vm = $state<EditorVM | null>(null);
  let loadError = $state('');
  let invPending = $state<Record<string, InvPending>>({});
  let registryToggle = $state(false);
  let levelPending = $state<Record<string, number>>({});
  let confirming = $state(false);
  let saving = $state(false);

  // The game writes the save while the app is open, most visibly when it
  // materialises newly granted slots. Re-read on focus so alt-tabbing back
  // shows the real grid, but never discard staged edits to do it.
  let staleOnDisk = $state(false);

  // Run stats edited from this screen. Money is shown as Leaf, which is
  // what the game calls it. Slots can only grow: removing one would mean
  // deleting fields the save format cannot express.
  let leafDraft = $state<number | null>(null);
  let diceDraft = $state<number | null>(null);
  let addSlotsDraft = $state(1);

  let pendingList = $derived(Object.values(invPending));
  let levelChangedCount = $derived(Object.keys(levelPending).length);
  let liveLeaf = $derived(fieldValue("Player0Money"));
  let liveDice = $derived(fieldValue("Player0RerollDice"));
  let addSlots = $state(0);
  // Slots the game has granted but not yet written coordinates for. Kept
  // separate from addSlots so it survives the save that clears the grant.
  let extraSlots = $state(0);
  let statGrantDrafts = $state<Record<string, number>>({});

  let statChanges = $derived.by((): ChangeVM[] => {
    const out: ChangeVM[] = [];
    if (leafDraft !== null && leafDraft !== liveLeaf) {
      out.push({ file: "run", key: "Player0Money", value: String(leafDraft) });
    }
    if (diceDraft !== null && diceDraft !== liveDice) {
      out.push({ file: "run", key: "Player0RerollDice", value: String(diceDraft) });
    }
    return out;
  });

  let changes = $derived<ChangeVM[]>([
    ...pendingList.flatMap(slotChanges),
    ...registryChanges(pendingList, registryToggle, vm?.issuedItemInstanceIdCount),
    ...statChanges,
  ]);

  // Curated groups carry the run fields; read the live value from there so
  // the drafts start populated and a save only writes what actually moved.
  function fieldValue(key: string): number {
    for (const g of vm?.groups ?? []) {
      for (const f of g.fields) {
        if (f.key === key) return Number(f.value);
      }
    }
    return 0;
  }

  let lastDefined = $state(0);

  async function load() {
    loadError = "";
    staleOnDisk = false;
    try {
      vm = await api.EditorLoad();
      // Once the game writes the coordinates, drop the speculation by however
      // many real slots appeared, so the grid never double counts.
      const defined = vm.inventory?.slots ?? 0;
      if (lastDefined > 0 && defined > lastDefined) {
        extraSlots = Math.max(0, extraSlots - (defined - lastDefined));
      }
      lastDefined = defined;
      invPending = {};
      levelPending = {};
      leafDraft = null;
      diceDraft = null;
      addSlots = 0;
      addSlotsDraft = 1;
      statGrantDrafts = {};
    } catch (e) {
      loadError = String(e);
    }
  }

  $effect(() => {
    // Reload on mount, and again whenever the backend reports the save
    // changed, so slots the game has just laid out appear without a restart.
    S.saveChangedTick;
    if (hasPending) {
      staleOnDisk = true;
      return;
    }
    void load();
  });

  // Levels are produced by rewriting the whole engraving list, so the plan
  // must be given every slot that should end up levelled, not just the
  // edited ones. Planned in Go so there is one implementation of the rule.
  async function statGrantChanges(): Promise<ChangeVM[]> {
    const grants = Object.entries(statGrantDrafts)
      .filter(([, v]) => v !== 0)
      .map(([name, value]) => ({ name, value }));
    if (grants.length === 0) return [];
    return api.PlanStatGrants(grants);
  }

  async function slotCountChanges(): Promise<ChangeVM[]> {
    if (addSlots <= 0) return [];
    return api.PlanAddSlots(addSlots);
  }

  async function levelChanges(): Promise<ChangeVM[]> {
    if (levelChangedCount === 0 || !vm) return [];
    const desired = vm.inventory.cells
      .filter((c) => c.exists)
      .map((c) => ({ x: c.x, y: c.y, level: levelPending[`${c.x},${c.y}`] ?? c.level }))
      .filter((l) => l.level > 0);
    return api.PlanSlotLevels(desired);
  }

  let statGrantCount = $derived(Object.values(statGrantDrafts).filter((v) => v !== 0).length);
  let hasPending = $derived(
    pendingList.length > 0 ||
      levelChangedCount > 0 ||
      statChanges.length > 0 ||
      addSlots > 0 ||
      statGrantCount > 0,
  );

  async function onWindowFocus() {
    if (hasPending) {
      staleOnDisk = true;
      return;
    }
    await load();
  }

  async function save() {
    saving = true;
    try {
      const res = await api.EditorSave([
        ...changes,
        ...(await levelChanges()),
        ...(await slotCountChanges()),
        ...(await statGrantChanges()),
      ]);
      confirming = false;
      if (res.status === 'ok') {
        toast('success', res.message);
        // A saved grant is not in the file as coordinates yet, so carry it
        // forward as speculative slots until the game lays them out.
        extraSlots += addSlots;
        invPending = {};
        levelPending = {};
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

<svelte:window onfocus={onWindowFocus} />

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
      {#if staleOnDisk}
        <div class="banner warn stale">
          <Icon name="alert" size={15} />
          <span>
            The save changed on disk, most likely the game laying out new slots. Your staged
            edits are still here; reload to see the current grid and lose them.
          </span>
          <button class="btn btn-secondary" onclick={load}>Reload</button>
        </div>
      {/if}

      <div class="stats card">
        <label class="stat">
          <span class="t-label">Leaf</span>
          <input
            class="field stat-input"
            type="number"
            min="0"
            value={leafDraft ?? liveLeaf}
            oninput={(e) => (leafDraft = Number(e.currentTarget.value))}
          />
        </label>
        <label class="stat">
          <span class="t-label">Reroll dice</span>
          <input
            class="field stat-input"
            type="number"
            min="0"
            value={diceDraft ?? liveDice}
            oninput={(e) => (diceDraft = Number(e.currentTarget.value))}
          />
        </label>
        <label class="stat">
          <span class="t-label">Add slots</span>
          <div class="add-slots">
            <input
              class="field stat-input"
              type="number"
              min="1"
              max="30"
              bind:value={addSlotsDraft}
            />
            <button class="btn btn-secondary" onclick={() => (addSlots += Math.max(1, addSlotsDraft))}>
              Grant
            </button>
          </div>
        </label>
        <label class="stat">
          <span class="t-label">Show extra</span>
          <input
            class="field stat-input"
            type="number"
            min="0"
            max="60"
            bind:value={extraSlots}
          />
        </label>
        <button class="btn btn-ghost reload-btn" onclick={load} title="Re-read the save from disk">Reload</button>
        <p class="t-meta stat-note">
          Capacity is a granted stat. The game only writes the new coordinates at its next
          save, so granted slots are shown here speculatively until then and can be filled
          straight away. "Show extra" reveals more by hand if a grant came from an earlier
          session. Grants stack and cannot be taken back.
          {#if addSlots > 0}<strong>Staged: +{addSlots}, visible after the game reloads.</strong>{/if}
        </p>
      </div>
      <StatGrants bind:drafts={statGrantDrafts} />

      <InventoryEditor
        grid={vm.inventory}
        bind:invPending
        bind:levelPending
        bind:registryToggle
        extraSlots={extraSlots + addSlots}
      />
    </div>

    {#if hasPending}
      <div class="tray card">
        <span class="t-body tray-count">
          <strong class="tnum">{pendingList.length}</strong>
          {pendingList.length === 1 ? "slot" : "slots"} changed
          {#if addSlots > 0}
            <span class="chip chip-accent">+{addSlots} slots</span>
          {/if}
          {#if statGrantCount > 0}
            <span class="chip chip-good">{statGrantCount} stat grants</span>
          {/if}
          {#if statChanges.length > 0}
            <span class="chip chip-neutral">{statChanges.length} stat{statChanges.length === 1 ? "" : "s"}</span>
          {/if}
          {#if levelChangedCount > 0}
            <span class="chip chip-good">{levelChangedCount} levelled</span>
          {/if}
        </span>
        <span class="t-meta">
          {#if vm.gameRunning}
            Sephiria is running. Quit to the main menu first, then load the save
            after writing.
          {:else}
            Previous state is snapshotted first.
          {/if}
        </span>
        <div class="tray-spacer"></div>
        <button class="btn btn-ghost" onclick={() => { invPending = {}; levelPending = {}; }}>Discard</button>
        <button
          class="btn btn-primary"
          disabled={saving}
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

  .stats {
    display: flex;
    align-items: flex-end;
    flex-wrap: wrap;
    gap: 16px;
    padding: 12px 16px;
    margin-bottom: 12px;
  }

  .stat {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .stat-input {
    width: 110px;
  }

  .stale {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 12px;
  }

  .reload-btn {
    align-self: flex-end;
  }

  .add-slots {
    display: flex;
    gap: 8px;
  }

  .stat-note {
    flex: 1 1 240px;
    margin: 0;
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
