<script lang="ts">
  import { S, cancelBulkDelete, confirmBulkDelete } from '../lib/stores.svelte';
  import { formatBytes } from '../lib/format';
  import Icon from '../lib/Icon.svelte';

  let p = $derived(S.pendingBulkDelete);
  let count = $derived(p?.preview.count ?? 0);
  let noun = $derived(count === 1 ? 'snapshot' : 'snapshots');
</script>

<svelte:window
  onkeydown={(e) => {
    if (e.key === 'Escape') cancelBulkDelete();
  }}
/>

<div class="scrim" role="presentation" onclick={cancelBulkDelete}>
  <div
    class="modal card"
    role="dialog"
    aria-modal="true"
    aria-label="Delete snapshots"
    tabindex="-1"
    onclick={(e) => e.stopPropagation()}
    onkeydown={(e) => {
      if (e.key === 'Escape') cancelBulkDelete();
      e.stopPropagation();
    }}
  >
    <div class="head">
      <span class="head-icon danger"><Icon name="trash" size={18} /></span>
      <h2 class="t-headline">Delete {count} {noun}?</h2>
    </div>

    <div class="target card">
      <div class="stat">
        <span class="t-label">Deleting</span>
        <span class="t-figure tnum">{count}</span>
      </div>
      <div class="stat">
        <span class="t-label">Frees</span>
        <span class="t-figure tnum">{formatBytes(p?.preview.bytes ?? 0)}</span>
      </div>
      <div class="stat">
        <span class="t-label">Left after</span>
        <span class="t-figure tnum">{p?.preview.remaining ?? 0}</span>
      </div>
    </div>

    <p class="scope t-body">
      Every snapshot {p?.scope} goes, and this cannot be undone. The save files in your game
      folder are not touched.
    </p>

    {#if (p?.preview.keptPinned ?? 0) > 0}
      <p class="kept t-meta">
        <Icon name="pin" size={13} />
        {p?.preview.keptPinned} pinned {p?.preview.keptPinned === 1 ? 'snapshot is' : 'snapshots are'} being
        kept.
      </p>
    {/if}

    <div class="row">
      <button class="btn btn-ghost" onclick={cancelBulkDelete}>Cancel</button>
      <button class="btn btn-danger" onclick={confirmBulkDelete}>
        <Icon name="trash" size={15} />
        Delete {count}
      </button>
    </div>
  </div>
</div>

<style>
  .scrim {
    position: fixed;
    inset: 0;
    z-index: 60;
    display: grid;
    place-items: center;
    background: var(--scrim);
    animation: fade var(--dur-fast) var(--ease-out);
  }

  @keyframes fade {
    from {
      opacity: 0;
    }
  }

  .modal {
    width: min(460px, calc(100vw - 48px));
    padding: 22px;
    display: flex;
    flex-direction: column;
    gap: 14px;
    box-shadow: var(--shadow-2);
    animation: rise var(--dur) var(--ease-out);
  }

  @keyframes rise {
    from {
      opacity: 0;
      transform: translateY(10px) scale(0.98);
    }
  }

  .head {
    display: flex;
    align-items: center;
    gap: 12px;
  }

  .head-icon {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 12px;
  }

  .head-icon.danger {
    background: var(--danger-wash);
    color: var(--danger);
  }

  .target {
    display: flex;
    justify-content: space-between;
    gap: 10px;
    padding: 14px 16px;
  }

  .stat {
    display: flex;
    flex-direction: column;
    gap: 3px;
  }

  .stat .t-figure {
    font-size: 17px;
  }

  .scope {
    color: var(--ink-soft);
    line-height: 1.6;
  }

  .kept {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 9px 12px;
    border-radius: 10px;
    background: var(--accent-wash);
    color: var(--accent);
  }

  .kept :global(svg) {
    flex-shrink: 0;
  }

  .row {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 4px;
  }
</style>
