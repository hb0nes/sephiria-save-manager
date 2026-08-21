<script lang="ts">
  import type { DetailVM, SnapshotVM } from '../lib/api';
  import { api } from '../lib/api';
  import { S, requestRestore, refreshData, toast } from '../lib/stores.svelte';
  import { formatBytes } from '../lib/format';
  import Icon from '../lib/Icon.svelte';
  import weaponNames from '../lib/generated/weapons.json';
  import itemCatalog from '../lib/generated/items.json';

  interface CatalogEntry {
    name: string;
    symbol: string;
    rarity: number;
    categories: string[];
    icon: boolean;
  }
  const catalog = itemCatalog as Record<string, CatalogEntry>;
  const failedIcons = $state<Record<number, boolean>>({});

  function cellTitle(entity: number, quantity: number): string {
    const name = catalog[String(entity)]?.name ?? `Entity ${entity}`;
    return quantity > 1 ? `${name} ×${quantity}` : name;
  }

  let { snapshot }: { snapshot: SnapshotVM } = $props();

  let detail = $state<DetailVM | null>(null);
  let error = $state('');
  let labelDraft = $state('');
  let editingLabel = $state(false);
  let confirmingDelete = $state(false);

  $effect(() => {
    detail = null;
    error = '';
    api
      .Detail(snapshot.id)
      .then((d) => (detail = d))
      .catch((e) => (error = String(e)));
  });

  async function saveLabel() {
    try {
      await api.SetLabel(snapshot.id, labelDraft.trim());
      editingLabel = false;
      await refreshData();
    } catch (e) {
      toast('error', String(e));
    }
  }

  async function doDelete() {
    try {
      await api.DeleteSnapshot(snapshot.id);
      S.expandedId = '';
      toast('info', 'Snapshot deleted.');
      await refreshData();
    } catch (e) {
      toast('error', String(e));
    }
  }
</script>

<div class="detail">
  {#if error}
    <p class="t-meta err">{error}</p>
  {:else if !detail}
    <div class="loading"></div>
  {:else}
    <div class="cols">
      <div class="facts">
        {#if snapshot.inRun}
          <div class="fact">
            <span class="t-label">Seed</span>
            <span class="t-mono">{detail.seedHex}</span>
          </div>
          <div class="fact">
            <span class="t-label">Experience</span>
            <span class="t-figure tnum">{detail.exp.toLocaleString('en-US')}</span>
          </div>
          <div class="fact">
            <span class="t-label"><Icon name="dice" size={11} /> Reroll dice</span>
            <span class="t-figure tnum">{detail.rerollDice.toLocaleString('en-US')}</span>
          </div>
          <div class="fact">
            <span class="t-label"><Icon name="sparkles" size={11} /> Miracles</span>
            <span class="t-figure tnum">{detail.miracles}</span>
          </div>
          <div class="fact">
            <span class="t-label"><Icon name="gem" size={11} /> Sapphire in run</span>
            <span class="t-figure tnum">{detail.sapphireInRun}</span>
          </div>
          <div class="fact">
            <span class="t-label"><Icon name="shirt" size={11} /> Costume</span>
            <span>{detail.costume || 'Unknown'}</span>
          </div>
          <div class="fact">
            <span class="t-label"><Icon name="sword" size={11} /> Weapon</span>
            {#if (weaponNames as Record<string, string>)[String(detail.weaponId)]}
              <span>{(weaponNames as Record<string, string>)[String(detail.weaponId)]}</span>
            {:else}
              <span class="t-mono">#{detail.weaponId}</span>
            {/if}
          </div>
        {/if}
        <div class="fact">
          <span class="t-label"><Icon name="gem" size={11} /> Sapphire</span>
          <span class="t-figure tnum">{detail.sapphire}</span>
        </div>
        <div class="fact">
          <span class="t-label"><Icon name="skull" size={11} /> Deaths</span>
          <span class="t-figure tnum">{detail.deathCount}</span>
        </div>
        <div class="fact">
          <span class="t-label">Saved</span>
          <span class="t-meta">{detail.saveDate}</span>
        </div>
        <div class="fact">
          <span class="t-label">Pair</span>
          <span class="t-meta tnum">
            {detail.profileFieldCount + detail.runFieldCount} fields · {formatBytes(snapshot.sizeBytes)}
          </span>
        </div>
      </div>

      {#if detail.hasInventory}
        <div class="inv">
          <span class="t-label inv-title"><Icon name="grid" size={11} /> Inventory · {detail.itemCount} items</span>
          <div class="inv-grid" style="--n:{detail.inventory.width}">
            {#each detail.inventory.cells as cell (cell.x + ',' + cell.y)}
              {#if !cell.exists}
                <span class="cell phantom" title="The save defines no slot here"></span>
              {:else if cell.entity !== -1}
                <span class="cell filled" title={cellTitle(cell.entity, cell.quantity)}>
                  {#if catalog[String(cell.entity)]?.icon && !failedIcons[cell.entity]}
                    <img
                      class="cell-img"
                      src="/items/{cell.entity}.png"
                      alt={catalog[String(cell.entity)]?.name ?? String(cell.entity)}
                      onerror={() => (failedIcons[cell.entity] = true)}
                    />
                  {:else}
                    <span class="t-mono cell-id">{cell.entity}</span>
                  {/if}
                  {#if cell.quantity > 1}
                    <span class="cell-qty t-mono">×{cell.quantity}</span>
                  {/if}
                </span>
              {:else}
                <span class="cell"></span>
              {/if}
            {/each}
          </div>
          <span class="t-meta inv-note">Icons read from the installed game's assets.</span>
        </div>
      {/if}

      <div class="ops">
        <button class="btn btn-primary" onclick={() => requestRestore(snapshot)}>
          <Icon name="restore" size={15} />
          Restore this moment
        </button>

        {#if editingLabel}
          <form
            class="label-edit"
            onsubmit={(e) => {
              e.preventDefault();
              void saveLabel();
            }}
          >
            <!-- svelte-ignore a11y_autofocus -->
            <input
              class="field"
              bind:value={labelDraft}
              maxlength="60"
              placeholder="Note"
              autofocus
              onkeydown={(e) => {
                if (e.key === 'Escape') editingLabel = false;
              }}
            />
            <button class="btn btn-secondary" type="submit">Save</button>
          </form>
        {:else}
          <button
            class="btn btn-ghost"
            onclick={() => {
              labelDraft = snapshot.label;
              editingLabel = true;
            }}
          >
            <Icon name="pencil" size={14} />
            {snapshot.label ? 'Edit note' : 'Add note'}
          </button>
        {/if}

        {#if confirmingDelete}
          <div class="del-confirm">
            <span class="t-meta">Delete forever?</span>
            <button class="btn btn-danger" onclick={doDelete}>Delete</button>
            <button class="btn btn-ghost" onclick={() => (confirmingDelete = false)}>Keep</button>
          </div>
        {:else}
          <button class="btn btn-ghost del" onclick={() => (confirmingDelete = true)} disabled={snapshot.pinned}
            title={snapshot.pinned ? 'Pinned snapshots cannot be deleted; unpin first.' : ''}>
            <Icon name="trash" size={14} />
            Delete
          </button>
        {/if}
      </div>
    </div>
  {/if}
</div>

<style>
  .detail {
    border-top: 1px solid var(--line);
    padding: 14px 16px 16px;
    animation: unfold var(--dur) var(--ease-out);
  }

  @keyframes unfold {
    from {
      opacity: 0;
      transform: translateY(-4px);
    }
  }

  .loading {
    height: 120px;
  }

  .err {
    color: var(--danger);
  }

  .cols {
    display: grid;
    grid-template-columns: minmax(180px, 1fr) auto minmax(170px, auto);
    gap: 22px;
    align-items: start;
  }

  .facts {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 9px 16px;
  }

  .fact {
    display: flex;
    flex-direction: column;
    gap: 1px;
    min-width: 0;
  }

  .fact .t-label {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }

  .inv {
    display: flex;
    flex-direction: column;
    gap: 7px;
  }

  .inv-title {
    display: inline-flex;
    align-items: center;
    gap: 5px;
  }

  .inv-grid {
    display: grid;
    grid-template-columns: repeat(var(--n), 34px);
    gap: 4px;
  }

  .cell {
    position: relative;
    display: grid;
    place-items: center;
    width: 34px;
    height: 34px;
    border-radius: 7px;
    border: 1px dashed var(--line);
    background: color-mix(in srgb, var(--card), var(--ink) 2%);
  }

  .cell.filled {
    border: 1px solid color-mix(in srgb, var(--accent), transparent 55%);
    background: var(--accent-wash);
  }

  .cell.phantom {
    border: 1px solid transparent;
    background: transparent;
  }

  .cell-id {
    font-size: 9px;
    color: var(--accent);
  }

  .cell-img {
    max-width: 28px;
    max-height: 28px;
    image-rendering: pixelated;
  }

  .cell-qty {
    position: absolute;
    right: 1px;
    bottom: 0;
    font-size: 8.5px;
    line-height: 1;
    padding: 1px 3px;
    border-radius: 5px;
    background: var(--card);
    color: var(--ink-soft);
    border: 1px solid var(--line);
  }

  .inv-note {
    font-size: 11px;
  }

  .ops {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .ops .btn {
    justify-content: flex-start;
  }

  .del:hover {
    color: var(--danger);
    background: var(--danger-wash);
  }

  .del-confirm {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .label-edit {
    display: flex;
    gap: 6px;
  }
</style>
