<script lang="ts">
  import type { ChangeVM, EditorVM, RawFieldVM } from '../lib/api';
  import { api } from '../lib/api';
  import { S, toast, refreshData, refreshState } from '../lib/stores.svelte';
  import Icon from '../lib/Icon.svelte';
  import FieldControl from './FieldControl.svelte';
  import InventoryEditor, { type InvPending } from './InventoryEditor.svelte';
  import itemCatalog from '../lib/generated/items.json';

  interface CatalogEntry {
    name: string;
    symbol: string;
    rarity: number;
    categories: string[];
    icon: boolean;
  }
  const catalog = itemCatalog as Record<string, CatalogEntry>;

  interface Pending {
    file: string;
    key: string;
    value: string;
    original: string;
    label: string;
    danger: boolean;
  }

  let vm = $state<EditorVM | null>(null);
  let loadError = $state('');
  let pending = $state<Record<string, Pending>>({});
  let activeGroup = $state('');
  let confirming = $state(false);
  let saving = $state(false);

  let raw = $state<RawFieldVM[] | null>(null);
  let rawSearch = $state('');

  // Inventory editor state: a separate pending map,
  // merged into the same save batch and the same confirm/tray flow.
  let invPending = $state<Record<string, InvPending>>({});
  let registryToggle = $state(false);

  let pendingList = $derived(Object.values(pending));
  let dangerCount = $derived(pendingList.filter((p) => p.danger).length);
  let invPendingList = $derived(Object.values(invPending));
  let totalPendingCount = $derived(pendingList.length + invPendingList.length);

  function inventoryLabel(entity: number): string {
    if (entity === -1) return 'Empty';
    return catalog[String(entity)]?.name ?? `Entity ${entity}`;
  }

  function invSlotChanges(p: InvPending): ChangeVM[] {
    const entityKey = `Player0Inventory${p.x},${p.y}_Entity`;
    if (p.entity === -1) {
      return [{ file: 'run', key: entityKey, value: '-1' }];
    }
    return [
      { file: 'run', key: entityKey, value: String(p.entity) },
      { file: 'run', key: `Player0Inventory${p.x},${p.y}_Quantity`, value: String(p.quantity) },
      { file: 'run', key: `Player0Inventory${p.x},${p.y}_InstanceID`, value: String(p.instanceId) },
    ];
  }

  let invChangeVMs = $derived(invPendingList.flatMap(invSlotChanges));

  // Only touched when the registry toggle is on, and only for slots that
  // minted a fresh instance id this batch (the frontend notes: default is to
  // leave IssuedItemInstanceID alone entirely).
  let registryChangeVMs = $derived.by((): ChangeVM[] => {
    if (!registryToggle || !vm) return [];
    const minted = invPendingList.filter((p) => p.entity !== -1 && p.minted);
    if (minted.length === 0) return [];
    const base = vm.issuedItemInstanceIdCount;
    const out: ChangeVM[] = minted.map((p, i) => ({
      file: 'run',
      key: `IssuedItemInstanceID${base + i}`,
      value: String(p.instanceId),
    }));
    out.push({ file: 'run', key: 'IssuedItemInstanceIDCount', value: String(base + minted.length) });
    return out;
  });

  let rawMatches = $derived.by(() => {
    if (!raw || rawSearch.trim().length < 2) return [];
    const q = rawSearch.trim().toLowerCase();
    return raw.filter((r) => r.key.toLowerCase().includes(q)).slice(0, 200);
  });

  async function load() {
    loadError = '';
    try {
      vm = await api.EditorLoad();
      activeGroup = vm.groups[0]?.name ?? '';
      pending = {};
      invPending = {};
    } catch (e) {
      loadError = String(e);
    }
  }

  $effect(() => {
    void load();
  });

  function setPending(file: string, key: string, label: string, danger: boolean, original: string, value: string) {
    if (value === original) {
      delete pending[key];
    } else {
      pending[key] = { file, key, value, original, label, danger };
    }
  }

  function valueOf(key: string, fallback: string): string {
    return pending[key]?.value ?? fallback;
  }

  async function save() {
    saving = true;
    try {
      const changes: ChangeVM[] = [
        ...pendingList.map((p) => ({ file: p.file, key: p.key, value: p.value })),
        ...invChangeVMs,
        ...registryChangeVMs,
      ];
      const res = await api.EditorSave(changes);
      confirming = false;
      if (res.status === 'ok') {
        toast('success', res.message);
        pending = {};
        invPending = {};
        await load();
        await refreshData();
        await refreshState();
      } else if (res.status === 'blocked') {
        toast('error', res.message);
      } else if (res.status === 'unchanged') {
        toast('info', res.message);
      } else {
        toast('error', res.message);
      }
    } finally {
      saving = false;
    }
  }

  function scrollTo(name: string) {
    activeGroup = name;
    document.getElementById(`group-${name}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }

  async function openRaw() {
    activeGroup = '__raw__';
    document.getElementById('group-__raw__')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    if (!raw) {
      try {
        raw = await api.EditorRaw();
      } catch (e) {
        toast('error', String(e));
      }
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
  {:else}
    <nav aria-label="Field groups">
      <span class="t-label nav-head">Sections</span>
      {#each vm.groups as g (g.name)}
        <button class="nav-item" class:active={activeGroup === g.name} onclick={() => scrollTo(g.name)}>
          {g.name}
          <span class="count tnum">{g.fields.length}</span>
        </button>
      {/each}
      {#if vm.hasInventory}
        <button
          class="nav-item"
          class:active={activeGroup === '__inventory__'}
          onclick={() => scrollTo('__inventory__')}
        >
          Inventory
          {#if invPendingList.length > 0}
            <span class="count tnum">{invPendingList.length}</span>
          {/if}
        </button>
      {/if}
      <button class="nav-item" class:active={activeGroup === '__raw__'} onclick={openRaw}>
        All fields
        <span class="count"><Icon name="search" size={11} /></span>
      </button>

      <div class="nav-note t-meta">
        Edits apply to the live save. The previous state is snapshotted first, so everything here is
        undoable.
      </div>
    </nav>

    <div class="content">
      {#if vm.gameRunning}
        <div class="banner warn">
          <Icon name="alert" size={15} />
          Sephiria is running. Edits are read-only until it closes; the game would overwrite them.
        </div>
      {/if}
      {#if vm.saveVersionWarning}
        <div class="banner warn">
          <Icon name="alert" size={15} />
          {vm.saveVersionWarning}
        </div>
      {/if}
      {#if vm.multiplayer}
        <div class="banner warn">
          <Icon name="alert" size={15} />
          Multiplayer save: only player 1's fields are shown here.
        </div>
      {/if}

      {#each vm.groups as g (g.name)}
        <section id="group-{g.name}">
          <h2 class="t-headline group-title">{g.name}</h2>
          {#if g.name === 'Current run' && !vm.inRun}
            <p class="t-meta town-note">No run in progress; these fields sit at their empty defaults.</p>
          {/if}
          <div class="rows card">
            {#each g.fields as f (f.key)}
              <div class="frow" class:dirty={f.key in pending} class:absent={!f.present}>
                <div class="fmeta">
                  <div class="flabel">
                    <span class="t-body flabel-text">{f.label}</span>
                    {#if f.danger}
                      <span class="chip chip-danger" title="Editing this can corrupt or desynchronise the save.">
                        <Icon name="alert" size={10} />danger
                      </span>
                    {/if}
                    {#if f.key in pending}
                      <span class="was t-meta">was {pending[f.key].original === '' ? 'empty' : pending[f.key].original}</span>
                    {/if}
                  </div>
                  {#if f.help}
                    <span class="t-meta fhelp">{f.help}</span>
                  {/if}
                  <span class="t-mono fkey">{f.key}</span>
                </div>
                <div class="fctrl">
                  {#if f.present}
                    <FieldControl
                      field={f}
                      value={valueOf(f.key, f.value)}
                      onchange={(v) => setPending(f.file, f.key, f.label, f.danger, f.value, v)}
                    />
                  {:else}
                    <span class="t-meta">not in this save</span>
                  {/if}
                </div>
              </div>
            {/each}
          </div>
        </section>
      {/each}

      {#if vm.hasInventory}
        <section id="group-__inventory__">
          <h2 class="t-headline group-title">Inventory</h2>
          <InventoryEditor grid={vm.inventory} bind:invPending bind:registryToggle />
        </section>
      {/if}

      <section id="group-__raw__">
        <h2 class="t-headline group-title">All fields</h2>
        <p class="t-meta town-note">
          Every field of both files, uncurated. Type exactly what the save expects; values are
          validated against the field's declared type on save.
        </p>
        <div class="raw-search">
          <Icon name="search" size={14} />
          <input
            class="field"
            placeholder="Search {vm ? 'the pair' : ''} by key, e.g. Player0 or HardModeShard"
            bind:value={rawSearch}
            onfocus={openRaw}
          />
        </div>
        {#if rawSearch.trim().length >= 2}
          {#if raw === null}
            <p class="t-meta">Loading fields...</p>
          {:else if rawMatches.length === 0}
            <p class="t-meta">No key contains "{rawSearch.trim()}".</p>
          {:else}
            <div class="rows card">
              {#each rawMatches as r (r.file + r.key)}
                <div class="frow raw" class:dirty={r.key in pending}>
                  <div class="fmeta">
                    <span class="t-mono raw-key">{r.key}</span>
                    <span class="raw-tags">
                      <span class="chip chip-neutral">{r.file}</span>
                      <span class="chip chip-neutral">{r.type}</span>
                      {#if r.key in pending}
                        <span class="was t-meta">was {pending[r.key].original === '' ? 'empty' : pending[r.key].original}</span>
                      {/if}
                    </span>
                  </div>
                  <div class="fctrl">
                    <input
                      class="field raw-val t-mono"
                      value={valueOf(r.key, r.value)}
                      oninput={(e) =>
                        setPending(r.file, r.key, r.key, false, r.value, (e.target as HTMLInputElement).value)}
                    />
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        {/if}
      </section>

      <div class="tail-space"></div>
    </div>

    {#if totalPendingCount > 0}
      <div class="tray card">
        <span class="t-body tray-count">
          <strong class="tnum">{totalPendingCount}</strong>
          {totalPendingCount === 1 ? 'change' : 'changes'}
          {#if dangerCount > 0}
            <span class="chip chip-danger">{dangerCount} risky</span>
          {/if}
          {#if invPendingList.length > 0}
            <span class="chip chip-accent">{invPendingList.length} inventory</span>
          {/if}
        </span>
        <span class="t-meta">Previous state is snapshotted first.</span>
        <div class="tray-spacer"></div>
        <button
          class="btn btn-ghost"
          onclick={() => {
            pending = {};
            invPending = {};
          }}
        >
          Discard
        </button>
        <button class="btn btn-primary" disabled={vm.gameRunning || saving} onclick={() => (confirming = true)}>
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
      class="modal card"
      role="dialog"
      aria-modal="true"
      aria-label="Confirm changes"
      tabindex="-1"
      onclick={(e) => e.stopPropagation()}
      onkeydown={(e) => {
        if (e.key === 'Escape') confirming = false;
        e.stopPropagation();
      }}
    >
      <h2 class="t-headline">Save {totalPendingCount} {totalPendingCount === 1 ? 'change' : 'changes'}?</h2>
      <div class="diff">
        {#each pendingList as p (p.key)}
          <div class="diff-row" class:danger={p.danger}>
            <span class="diff-label">
              {#if p.danger}<Icon name="alert" size={12} />{/if}
              {p.label}
            </span>
            <span class="t-mono diff-vals">
              <span class="old">{p.original === '' ? 'empty' : p.original}</span>
              <span class="arrow">-&gt;</span>
              <span class="new">{p.value === '' ? 'empty' : p.value}</span>
            </span>
          </div>
        {/each}
        {#each invPendingList as p (p.x + ',' + p.y)}
          <div class="diff-row">
            <span class="diff-label">
              <Icon name="grid" size={12} />
              Slot ({p.x}, {p.y})
            </span>
            <span class="t-mono diff-vals">
              <span class="old">{inventoryLabel(p.original.entity)}</span>
              <span class="arrow">-&gt;</span>
              <span class="new">
                {inventoryLabel(p.entity)}{#if p.entity !== -1 && p.quantity > 1}&nbsp;×{p.quantity}{/if}
              </span>
            </span>
          </div>
        {/each}
      </div>
      {#if registryToggle && invPendingList.some((p) => p.entity !== -1 && p.minted)}
        <p class="t-meta">
          Also appends {invPendingList.filter((p) => p.entity !== -1 && p.minted).length} new id(s) to
          IssuedItemInstanceID.
        </p>
      {/if}
      <p class="t-meta">A pre-edit snapshot preserves the current state; this is undoable.</p>
      <div class="modal-row">
        <button class="btn btn-ghost" onclick={() => (confirming = false)}>Back</button>
        <button class="btn btn-primary" disabled={saving} onclick={save}>
          {saving ? 'Saving...' : 'Save to disk'}
        </button>
      </div>
    </div>
  </div>
{/if}

<style>
  .wrap {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: 230px minmax(0, 1fr);
    position: relative;
  }

  .loading,
  .load-err {
    grid-column: 1 / -1;
    display: grid;
    place-items: center;
    gap: 10px;
    padding: 60px;
  }

  nav {
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 18px 14px;
    border-right: 1px solid var(--line);
    overflow-y: auto;
  }

  .nav-head {
    padding: 0 10px 8px;
  }

  .nav-item {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 8px 12px;
    border-radius: 9px;
    font-size: 13.5px;
    font-weight: 550;
    color: var(--ink-soft);
    text-align: left;
    transition: background-color var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out);
  }

  .nav-item:hover {
    background: color-mix(in srgb, var(--page), var(--ink) 5%);
    color: var(--ink);
  }

  .nav-item.active {
    background: var(--accent-wash);
    color: var(--accent);
  }

  .count {
    font-size: 11px;
    color: var(--ink-faint);
  }

  .nav-note {
    margin-top: 14px;
    padding: 10px 12px;
    border-radius: 9px;
    background: color-mix(in srgb, var(--card), var(--ink) 3%);
    border: 1px solid var(--line);
    line-height: 1.6;
  }

  .content {
    min-height: 0;
    overflow-y: auto;
    padding: 18px 24px 20px;
  }

  .banner {
    display: flex;
    align-items: center;
    gap: 9px;
    padding: 10px 14px;
    border-radius: 10px;
    margin-bottom: 10px;
    font-size: 13px;
  }

  .banner.warn {
    background: var(--warn-wash);
    color: var(--warn);
    border: 1px solid color-mix(in srgb, var(--warn), transparent 60%);
  }

  .group-title {
    margin: 18px 0 4px;
  }

  .town-note {
    margin-bottom: 8px;
  }

  .rows {
    display: flex;
    flex-direction: column;
    margin-top: 8px;
    overflow: hidden;
  }

  .frow {
    display: flex;
    align-items: center;
    gap: 18px;
    padding: 11px 16px;
    border-bottom: 1px solid var(--line);
    border-left: 2px solid transparent;
    transition: border-color var(--dur-fast) var(--ease-out), background-color var(--dur-fast) var(--ease-out);
  }

  .frow:last-child {
    border-bottom: none;
  }

  .frow.dirty {
    border-left-color: var(--accent);
    background: color-mix(in srgb, var(--accent-wash), transparent 45%);
  }

  .frow.absent {
    opacity: 0.55;
  }

  .fmeta {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 1px;
  }

  .flabel {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .flabel-text {
    font-weight: 550;
  }

  .was {
    text-decoration: line-through;
    opacity: 0.85;
  }

  .fhelp {
    line-height: 1.5;
  }

  .fkey {
    font-size: 10.5px;
    color: var(--ink-faint);
  }

  .fctrl {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    width: 260px;
    flex-shrink: 0;
  }

  .raw-search {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 8px 0;
    color: var(--ink-faint);
  }

  .raw-key {
    font-size: 12px;
    color: var(--ink);
  }

  .raw-tags {
    display: flex;
    gap: 6px;
    align-items: center;
    margin-top: 3px;
  }

  .raw-val {
    font-size: 12px;
  }

  .tail-space {
    height: 80px;
  }

  .tray {
    position: absolute;
    left: 254px;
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

  .tray-count {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .tray-spacer {
    flex: 1;
  }

  .scrim {
    position: fixed;
    inset: 0;
    z-index: 60;
    display: grid;
    place-items: center;
    background: var(--scrim);
  }

  .modal {
    width: min(520px, calc(100vw - 48px));
    max-height: min(70vh, 640px);
    padding: 22px;
    display: flex;
    flex-direction: column;
    gap: 14px;
    box-shadow: var(--shadow-2);
    animation: tray-in var(--dur) var(--ease-out);
  }

  .diff {
    display: flex;
    flex-direction: column;
    overflow-y: auto;
    border: 1px solid var(--line);
    border-radius: 10px;
  }

  .diff-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 14px;
    padding: 8px 12px;
    border-bottom: 1px solid var(--line);
    font-size: 13px;
  }

  .diff-row:last-child {
    border-bottom: none;
  }

  .diff-row.danger .diff-label {
    color: var(--danger);
  }

  .diff-label {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-weight: 550;
  }

  .diff-vals {
    font-size: 11.5px;
    display: inline-flex;
    gap: 7px;
    align-items: center;
  }

  .old {
    color: var(--ink-faint);
    text-decoration: line-through;
  }

  .arrow {
    color: var(--ink-faint);
  }

  .new {
    color: var(--accent);
    font-weight: 500;
  }

  .modal-row {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
</style>
