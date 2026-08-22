<script lang="ts">
  // Experimental live inventory grid editor. Pure UI +
  // pending-state logic; the actual write goes through Editor.svelte's
  // existing EditorSave batch, same as every other field here.
  import type { InventoryGridVM, InventoryCellVM, CatalogEntryVM } from '../lib/api';
  import { S, itemName as catalogItemName } from '../lib/stores.svelte';
  import Icon from '../lib/Icon.svelte';

  let catalog = $derived(S.assets?.items ?? ({} as Record<string, CatalogEntryVM>));
  // haystack is what the search box matches against: the name, the internal
  // symbol, the combo categories (so "precision" finds that whole set), and
  // the flavour text where the game has one.
  let catalogEntries = $derived(
    Object.entries(catalog)
      .map(([id, e]) => ({
        id: Number(id),
        ...e,
        haystack: [e.name, e.symbol, e.flavor ?? '', ...(e.categories ?? [])]
          .join(' ')
          .toLowerCase(),
      }))
      .sort((a, b) => a.name.localeCompare(b.name)),
  );
  // Tier names are a display-only guess, not sourced from the game,
  // purely cosmetic, so a wrong guess costs nothing.
  const rarityLabels = ['Common', 'Uncommon', 'Rare', 'Epic', 'Legendary'];
  const rarityChipClass = ['chip-neutral', 'chip-good', 'chip-accent', 'chip-warn', 'chip-danger'];

  // One staged slot edit. instanceId/minted are decided once, at pick time
  // (see pick()), never recomputed, so the diff and the eventual save
  // always agree on the same id.
  export interface InvPending {
    x: number;
    y: number;
    entity: number; // -1 = clear
    quantity: number;
    instanceId: number;
    minted: boolean; // true when instanceId is freshly minted, not reused
    original: InventoryCellVM;
  }

  let {
    grid,
    invPending = $bindable({} as Record<string, InvPending>),
    levelPending = $bindable({} as Record<string, number>),
    registryToggle = $bindable(false),
    extraSlots = 0,
  }: {
    grid: InventoryGridVM;
    invPending?: Record<string, InvPending>;
    levelPending?: Record<string, number>;
    registryToggle?: boolean;
    extraSlots?: number;
  } = $props();

  const failedIcons = $state<Record<number, boolean>>({});

  function key(x: number, y: number): string {
    return `${x},${y}`;
  }

  function itemName(entity: number): string {
    return catalogItemName(entity);
  }

  function effective(cell: InventoryCellVM): { entity: number; quantity: number } {
    const p = invPending[key(cell.x, cell.y)];
    return p ? { entity: p.entity, quantity: p.quantity } : { entity: cell.entity, quantity: cell.quantity };
  }

  function mintInstanceId(): number {
    // A stable per-item handle; not security sensitive,
    // just needs to look like the game's own random positive int32s.
    return 1 + Math.floor(Math.random() * 0x7fffffff);
  }

  let pickerCell = $state<InventoryCellVM | null>(null);
  let search = $state('');
  let quantityDraft = $state(1);

  // The list grows as it is scrolled. A fixed cap silently hid every item
  // past it, which with an alphabetical catalog meant nothing after C.
  const pageSize = 60;
  let visibleCount = $state(pageSize);

  let filtered = $derived.by(() => {
    const q = search.trim().toLowerCase();
    return q ? catalogEntries.filter((e) => e.haystack.includes(q)) : catalogEntries;
  });
  let matches = $derived(filtered.slice(0, visibleCount));

  function onListScroll(e: Event) {
    const el = e.currentTarget as HTMLElement;
    if (el.scrollTop + el.clientHeight >= el.scrollHeight - 160 && visibleCount < filtered.length) {
      visibleCount = Math.min(visibleCount + pageSize, filtered.length);
    }
  }

  function openPicker(cell: InventoryCellVM) {
    if (!cell.exists) return;
    pickerCell = cell;
    // The search term deliberately survives, so filling nine slots with
    // precision items means typing the query once, not nine times.
    visibleCount = pageSize;
    const eff = effective(cell);
    quantityDraft = eff.entity !== -1 ? eff.quantity : 1;
  }

  function closePicker() {
    pickerCell = null;
  }

  function pick(entityId: number) {
    if (!pickerCell) return;
    const orig = pickerCell;
    const qty = Math.max(1, Math.round(quantityDraft) || 1);
    // Reuse the instance id only when the item itself is unchanged and the
    // slot already had one; any different item is a new item instance.
    const sameItem = orig.entity === entityId && orig.entity !== -1;
    const reuse = sameItem && orig.hasInstanceId;
    invPending[key(orig.x, orig.y)] = {
      x: orig.x,
      y: orig.y,
      entity: entityId,
      quantity: qty,
      instanceId: reuse ? orig.instanceId : mintInstanceId(),
      minted: !reuse,
      original: orig,
    };
    closePicker();
  }

  function clearSlot() {
    if (!pickerCell) return;
    const orig = pickerCell;
    invPending[key(orig.x, orig.y)] = {
      x: orig.x,
      y: orig.y,
      entity: -1,
      quantity: 0,
      instanceId: 0,
      minted: false,
      original: orig,
    };
    closePicker();
  }

  function revertSlot() {
    if (!pickerCell) return;
    delete invPending[key(pickerCell.x, pickerCell.y)];
    closePicker();
  }

  // The game only writes new coordinates at its next save, so a grant is
  // visible in game long before it reaches the file. extraSlots appends
  // speculative cells so items can be placed into them meanwhile; writing
  // one creates the coordinate.
  let definedCount = $derived(grid.cells.filter((c) => c.exists).length);
  let displayCells = $derived.by((): InventoryCellVM[] => {
    const byCoord = new Map(grid.cells.filter((c) => c.exists).map((c) => [key(c.x, c.y), c]));
    const total = definedCount + Math.max(0, extraSlots);
    const out: InventoryCellVM[] = [];
    for (let i = 0; i < total; i++) {
      const x = i % grid.width;
      const y = Math.floor(i / grid.width);
      const found = byCoord.get(key(x, y));
      out.push(
        found ?? {
          x,
          y,
          exists: true,
          entity: -1,
          quantity: 0,
          instanceId: 0,
          hasInstanceId: false,
          level: 0,
        },
      );
    }
    return out;
  });

  let pickerHasPending = $derived(pickerCell ? key(pickerCell.x, pickerCell.y) in invPending : false);

  // Slot levels are staged separately from item edits: they are produced by
  // rewriting the engraving list wholesale, not by writing the slot.
  export const maxSlotLevel = 9;

  function effectiveLevel(cell: InventoryCellVM): number {
    return levelPending[key(cell.x, cell.y)] ?? cell.level;
  }

  function setLevel(cell: InventoryCellVM, next: number) {
    const n = Math.max(0, Math.min(maxSlotLevel, next));
    if (n === cell.level) {
      delete levelPending[key(cell.x, cell.y)];
    } else {
      levelPending[key(cell.x, cell.y)] = n;
    }
  }

  // Drag across slots to paint a selection, then level the whole set at
  // once. A press that never moves is a click and opens the picker, so the
  // two interactions share the grid without needing a modifier key.
  let selection = $state<Record<string, true>>({});
  let dragging = $state(false);
  let dragMoved = false;
  let dragStart: InventoryCellVM | null = null;

  let selectedCells = $derived(displayCells.filter((c) => selection[key(c.x, c.y)]));
  let bulkDraft = $state(1);

  function startDrag(cell: InventoryCellVM, additive: boolean) {
    if (!cell.exists) return;
    dragging = true;
    // An additive press is selection intent, never a click, so it must not
    // fall through to opening the picker on release.
    dragMoved = additive;
    dragStart = cell;
    if (!additive) selection = {};
    selection[key(cell.x, cell.y)] = true;
  }

  function extendDrag(cell: InventoryCellVM) {
    if (!dragging || !cell.exists) return;
    const k = key(cell.x, cell.y);
    if (!selection[k]) dragMoved = true;
    selection[k] = true;
  }

  function endDrag() {
    if (!dragging) return;
    const start = dragStart;
    const moved = dragMoved;
    dragging = false;
    dragStart = null;
    if (!moved && start) {
      selection = {};
      openPicker(start);
    }
  }

  function bulkSet(n: number) {
    for (const c of selectedCells) setLevel(c, n);
  }

  function bulkNudge(delta: number) {
    for (const c of selectedCells) setLevel(c, effectiveLevel(c) + delta);
  }

  function selectAll() {
    const next: Record<string, true> = {};
    for (const c of displayCells) next[key(c.x, c.y)] = true;
    selection = next;
  }
</script>

<svelte:window onpointerup={endDrag} />

<div class="banner warn">
  <Icon name="alert" size={15} />
  <div class="banner-body">
    <strong>Experimental.</strong> This edits the live inventory grid directly. Like every other change
    on this page, your current state is snapshotted first, so anything that looks wrong is undoable
    from the timeline.
  </div>
</div>

<div class="toggle-row card">
  <div class="toggle-text">
    <span class="row-label">Register new items in IssuedItemInstanceID</span>
    <span class="t-meta">
      Off by default: items already held in real saves exist with ids missing from that registry, so
      the game appears to tolerate unregistered ids. Turn this on to also append newly placed items'
      ids there and see whether that behaves differently, without a rebuild.
    </span>
  </div>
  <button
    class="switch"
    class:on={registryToggle}
    role="switch"
    aria-checked={registryToggle}
    aria-label="Register new items in IssuedItemInstanceID"
    onclick={() => (registryToggle = !registryToggle)}
  >
    <span class="knob"></span>
  </button>
</div>

{#if selectedCells.length > 0}
  <div class="bulk card">
    <span class="t-body bulk-count">
      <strong class="tnum">{selectedCells.length}</strong> selected
    </span>
    <div class="bulk-actions">
      <button class="btn btn-ghost" onclick={selectAll}>Select all</button>
      <button class="btn btn-ghost" onclick={() => bulkNudge(-1)}>&minus;1</button>
      <button class="btn btn-ghost" onclick={() => bulkNudge(1)}>+1</button>
      <label class="bulk-set">
        <span class="t-label">Set to</span>
        <input class="field bulk-input" type="number" min="0" max={maxSlotLevel} bind:value={bulkDraft} />
      </label>
      <button class="btn btn-secondary" onclick={() => bulkSet(bulkDraft)}>Apply</button>
      <button class="btn btn-ghost" onclick={() => (selection = {})}>Clear</button>
    </div>
  </div>
{:else}
  <p class="t-meta bulk-hint">
    Drag across slots to select several, then level them together. Shift or ctrl adds to a selection.
    <button class="linkish" onclick={selectAll}>Select all</button>
  </p>
{/if}

<div class="grid-scroll">
  <div class="grid" style="--w:{grid.width}">
    {#each displayCells as cell (cell.x + "," + cell.y)}
      {@const eff = effective(cell)}
      {@const isPending = key(cell.x, cell.y) in invPending}
      {@const lvl = effectiveLevel(cell)}
      {#if !cell.exists}
        <span class="slot phantom" aria-hidden="true"></span>
      {:else}
        <button
          class="slot"
          class:filled={eff.entity !== -1}
          class:pending={isPending}
          class:selected={selection[key(cell.x, cell.y)]}
          onpointerdown={(e) => startDrag(cell, e.shiftKey || e.ctrlKey)}
          onpointerenter={() => extendDrag(cell)}
          title={eff.entity !== -1 ? `${itemName(eff.entity)}${eff.quantity > 1 ? ` ×${eff.quantity}` : ''}` : 'Empty slot'}
        >
          {#if eff.entity !== -1}
            {#if catalog[String(eff.entity)]?.icon && !failedIcons[eff.entity]}
              <img
                class="slot-img"
                src="/assets/items/{eff.entity}.png"
                alt={itemName(eff.entity)}
                onerror={() => (failedIcons[eff.entity] = true)}
              />
            {:else}
              <span class="t-mono slot-id">{eff.entity}</span>
            {/if}
            {#if eff.quantity > 1}<span class="slot-qty t-mono">×{eff.quantity}</span>{/if}
          {/if}
          {#if lvl > 0}<span class="slot-lvl t-mono">+{lvl}</span>{/if}
          {#if isPending}<span class="pending-dot"></span>{/if}
        </button>
      {/if}
    {/each}
  </div>
  <p class="t-meta grid-note">
    Blank, unbordered cells are coordinates this save does not define at all, not empty slots, just
    not real ones. Row {grid.height - 1} may be one of those partial rows.
  </p>
</div>

{#if pickerCell}
  {@const pc = pickerCell}
  {@const eff = effective(pickerCell)}
  <div class="scrim" role="presentation" onclick={closePicker}>
    <div
      class="picker card"
      role="dialog"
      aria-modal="true"
      aria-label="Choose an item"
      tabindex="-1"
      onclick={(e) => e.stopPropagation()}
      onkeydown={(e) => {
        if (e.key === 'Escape') closePicker();
        e.stopPropagation();
      }}
    >
      <div class="picker-head">
        <h3 class="t-headline">Slot ({pickerCell.x}, {pickerCell.y})</h3>
        <button class="icon-btn" onclick={closePicker} aria-label="Close"><Icon name="x" size={16} /></button>
      </div>

      <div class="current-row t-meta">
        Currently
        <span class="t-body current-val">
          {itemName(eff.entity)}{#if eff.entity !== -1 && eff.quantity > 1}&nbsp;×{eff.quantity}{/if}
        </span>
      </div>

      <label class="qty-row">
        <span class="t-label">Quantity</span>
        <input class="field qty-input" type="number" min="1" bind:value={quantityDraft} />
      </label>

      <div class="qty-row">
        <span class="t-label">Slot level</span>
        <div class="stepper">
          <button
            class="icon-btn"
            aria-label="Lower slot level"
            disabled={effectiveLevel(pc) <= 0}
            onclick={() => setLevel(pc, effectiveLevel(pc) - 1)}>&minus;</button
          >
          <input
            class="field level-input"
            type="number"
            min="0"
            max={maxSlotLevel}
            value={effectiveLevel(pc)}
            oninput={(e) => setLevel(pc, Number((e.currentTarget as HTMLInputElement).value))}
          />
          <button
            class="icon-btn"
            aria-label="Raise slot level"
            disabled={effectiveLevel(pc) >= maxSlotLevel}
            onclick={() => setLevel(pc, effectiveLevel(pc) + 1)}>+</button
          >
        </div>
      </div>
      <p class="t-meta level-note">
        The level a slot shows is the sum of every engraving targeting it. Changing it here
        rewrites the engraving list, so which tablets appear in the save is not preserved.
      </p>

      <div class="search-row">
        <Icon name="search" size={14} />
        <!-- svelte-ignore a11y_autofocus -->
        <input class="field" placeholder="Search {filtered.length} items by name, category or flavour..." bind:value={search} oninput={() => (visibleCount = pageSize)} autofocus />
      </div>

      <div class="picker-list" onscroll={onListScroll}>
        {#each matches as item (item.id)}
          <button class="picker-row" onclick={() => pick(item.id)}>
            {#if item.icon && !failedIcons[item.id]}
              <img
                class="picker-icon"
                src="/assets/items/{item.id}.png"
                alt={item.name}
                onerror={() => (failedIcons[item.id] = true)}
              />
            {:else}
              <span class="picker-icon placeholder"><Icon name="grid" size={14} /></span>
            {/if}
            <span class="picker-name">
              {item.name}
              {#if item.categories?.length}
                <span class="picker-cats t-meta">{item.categories.join(' / ').toLowerCase()}</span>
              {/if}
            </span>
            <span class="chip {rarityChipClass[item.rarity] ?? 'chip-neutral'}">
              {rarityLabels[item.rarity] ?? `R${item.rarity}`}
            </span>
          </button>
        {/each}
        {#if catalogEntries.length === 0}
          <p class="t-meta no-match">
            No items imported yet. Import them from Settings to search by name here. You can
            still clear slots and set quantities.
          </p>
        {:else if matches.length === 0}
          <p class="t-meta no-match">No item matches "{search}".</p>
        {/if}
      </div>

      <div class="picker-actions">
        {#if pickerHasPending}
          <button class="btn btn-ghost" onclick={revertSlot}>Revert to current</button>
        {/if}
        <span class="spacer"></span>
        <button class="btn btn-danger" onclick={clearSlot} disabled={eff.entity === -1}>
          <Icon name="trash" size={14} />
          Clear slot
        </button>
      </div>
    </div>
  </div>
{/if}

<style>
  .banner {
    display: flex;
    align-items: flex-start;
    gap: 9px;
    padding: 10px 14px;
    border-radius: 10px;
    margin-bottom: 12px;
    font-size: 13px;
  }

  .banner.warn {
    background: var(--warn-wash);
    color: var(--warn);
    border: 1px solid color-mix(in srgb, var(--warn), transparent 60%);
  }

  .banner-body {
    color: var(--ink);
    line-height: 1.55;
  }

  .banner-body strong {
    color: var(--warn);
  }

  .toggle-row {
    display: flex;
    align-items: center;
    gap: 16px;
    padding: 13px 16px;
    margin-bottom: 16px;
  }

  .toggle-text {
    display: flex;
    flex-direction: column;
    gap: 3px;
    flex: 1;
  }

  .row-label {
    font-weight: 550;
    font-size: 13.5px;
  }

  .switch {
    position: relative;
    width: 40px;
    height: 22px;
    border-radius: 99px;
    background: var(--line-strong);
    flex-shrink: 0;
    transition: background-color var(--dur-fast) var(--ease-out);
  }

  .switch.on {
    background: var(--accent-fill);
  }

  .knob {
    position: absolute;
    top: 3px;
    left: 3px;
    width: 16px;
    height: 16px;
    border-radius: 99px;
    background: var(--card);
    transition: transform var(--dur-fast) var(--ease-out);
  }

  .switch.on .knob {
    transform: translateX(18px);
  }

  .grid-scroll {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .grid {
    display: grid;
    grid-template-columns: repeat(var(--w), 44px);
    gap: 6px;
  }

  .slot {
    position: relative;
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: 9px;
    border: 1px dashed var(--line);
    background: color-mix(in srgb, var(--card), var(--ink) 2%);
    transition: border-color var(--dur-fast) var(--ease-out), transform var(--dur-fast) var(--ease-out);
  }

  .slot:hover {
    border-color: var(--accent);
    transform: translateY(-1px);
  }

  .slot.filled {
    border: 1px solid color-mix(in srgb, var(--accent), transparent 55%);
    background: var(--accent-wash);
  }

  .slot.pending {
    border-color: var(--good);
    box-shadow: 0 0 0 2px color-mix(in srgb, var(--good), transparent 70%);
  }

  .slot.phantom {
    border: 1px solid transparent;
    background: transparent;
    pointer-events: none;
  }

  .slot-id {
    font-size: 10px;
    color: var(--accent);
  }

  .slot-img {
    max-width: 34px;
    max-height: 34px;
    image-rendering: pixelated;
  }

  .slot-lvl {
    position: absolute;
    top: 2px;
    left: 3px;
    font-size: 10px;
    line-height: 1;
    color: var(--good);
    text-shadow: 0 1px 2px var(--page);
  }

  .slot-qty {
    position: absolute;
    right: 1px;
    bottom: 0;
    font-size: 9px;
    line-height: 1;
    padding: 1px 3px;
    border-radius: 5px;
    background: var(--card);
    color: var(--ink-soft);
    border: 1px solid var(--line);
  }

  .pending-dot {
    position: absolute;
    top: -3px;
    right: -3px;
    width: 9px;
    height: 9px;
    border-radius: 99px;
    background: var(--good);
    border: 2px solid var(--page);
  }

  .grid-note {
    max-width: 520px;
    line-height: 1.6;
  }

  .scrim {
    position: fixed;
    inset: 0;
    z-index: 60;
    display: grid;
    place-items: center;
    background: var(--scrim);
  }

  .picker {
    width: min(440px, calc(100vw - 48px));
    max-height: min(80vh, 620px);
    padding: 18px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    box-shadow: var(--shadow-2);
  }

  .picker-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }

  .icon-btn {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 8px;
    color: var(--ink-faint);
    transition: background-color var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out);
  }

  .icon-btn:hover {
    background: color-mix(in srgb, var(--card), var(--ink) 6%);
    color: var(--ink);
  }

  .current-row {
    display: flex;
    align-items: baseline;
    gap: 6px;
  }

  .current-val {
    color: var(--ink);
    font-weight: 550;
  }

  .qty-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  .qty-input {
    width: 90px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }

  .search-row {
    display: flex;
    align-items: center;
    gap: 10px;
    color: var(--ink-faint);
  }

  .picker-list {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 2px;
    border: 1px solid var(--line);
    border-radius: 10px;
    padding: 4px;
  }

  .picker-row {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 7px 8px;
    border-radius: 8px;
    text-align: left;
    transition: background-color var(--dur-fast) var(--ease-out);
  }

  .picker-row:hover {
    background: var(--accent-wash);
  }

  .picker-icon {
    width: 26px;
    height: 26px;
    flex-shrink: 0;
    object-fit: contain;
    image-rendering: pixelated;
  }

  .picker-icon.placeholder {
    display: grid;
    place-items: center;
    color: var(--ink-faint);
    background: color-mix(in srgb, var(--card), var(--ink) 5%);
    border-radius: 6px;
  }

  .picker-name {
    flex: 1;
    min-width: 0;
    font-size: 13px;
    display: flex;
    align-items: baseline;
    gap: 8px;
    overflow: hidden;
    white-space: nowrap;
  }

  .stepper {
    display: flex;
    align-items: center;
    gap: 10px;
  }

  .level-val {
    min-width: 18px;
    text-align: center;
    font-size: 14px;
  }

  .level-note {
    margin: -4px 0 0;
    padding: 0 2px;
  }

  .bulk {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 8px 14px;
    margin-bottom: 10px;
  }

  .bulk-count {
    white-space: nowrap;
  }

  .bulk-actions {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }

  .bulk-set {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .bulk-input,
  .level-input {
    width: 62px;
    text-align: center;
  }

  .bulk-hint {
    margin: 0 0 10px;
  }

  .linkish {
    background: none;
    border: 0;
    padding: 0 0 0 4px;
    color: var(--accent);
    cursor: pointer;
    font: inherit;
    text-decoration: underline;
  }

  .slot.selected {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }

  .no-match {
    padding: 14px;
    text-align: center;
  }

  .picker-actions {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .spacer {
    flex: 1;
  }
</style>
