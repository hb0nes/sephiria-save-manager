<script lang="ts">
  import {
    S,
    requestRecover,
    requestBulkDelete,
    toggleSelectMode,
    clearSelection,
    selectAllVisible,
  } from '../lib/stores.svelte';
  import { formatBytes, prettyStage, seedHexOf } from '../lib/format';
  import Icon from '../lib/Icon.svelte';
  import NowPanel from './NowPanel.svelte';
  import SnapshotCard from './SnapshotCard.svelte';

  type Filter = 'all' | 'pinned' | 'auto';
  let filter = $state<Filter>('all');
  let cleanupOpen = $state(false);
  // Age sweep defaults to sparing pinned snapshots: a rule the user did
  // not write per snapshot should not silently undo a pin they did.
  let keepPinned = $state(true);

  const filters: Array<{ id: Filter; label: string }> = [
    { id: 'all', label: 'All' },
    { id: 'pinned', label: 'Pinned' },
    { id: 'auto', label: 'Auto' },
  ];

  const ages: Array<{ hours: number; label: string; scope: string }> = [
    { hours: 6, label: '6 hours', scope: 'older than 6 hours' },
    { hours: 24, label: '1 day', scope: 'older than a day' },
    { hours: 72, label: '3 days', scope: 'older than 3 days' },
    { hours: 168, label: '7 days', scope: 'older than 7 days' },
    { hours: 720, label: '30 days', scope: 'older than 30 days' },
  ];

  let newestId = $derived(S.timeline?.runs[0]?.snapshots[0]?.id ?? '');

  let visibleRuns = $derived(
    (S.timeline?.runs ?? [])
      .map((g) => ({
        ...g,
        snapshots: g.snapshots.filter((s) => {
          if (filter === 'pinned') return s.pinned;
          if (filter === 'auto') return s.trigger === 'pre-restore' || s.trigger === 'pre-edit';
          return true;
        }),
      }))
      .filter((g) => g.snapshots.length > 0),
  );

  // Pinned snapshots are never selectable (see SnapshotCard), so they are
  // not part of "select all" either.
  let visibleIds = $derived(
    visibleRuns.flatMap((g) => g.snapshots.filter((s) => !s.pinned).map((s) => s.id)),
  );
  let allVisibleSelected = $derived(
    visibleIds.length > 0 && visibleIds.every((id) => S.selectedIds.includes(id)),
  );

  let isEmpty = $derived((S.timeline?.totalCount ?? 0) === 0);
  let snapshotKey = $derived(S.state?.hotkeys.find((h) => h.action === 'snapshot')?.binding ?? 'Ctrl+F5');

  function sweep(hours: number, scope: string) {
    cleanupOpen = false;
    void requestBulkDelete({ ids: [], olderThanHours: hours, keepPinned, all: false }, scope);
  }

  function deleteSelected() {
    void requestBulkDelete(
      // keepPinned is belt and braces: a pinned snapshot cannot be ticked
      // in the first place, so the ids never contain one.
      { ids: [...S.selectedIds], olderThanHours: 0, keepPinned: true, all: false },
      'you selected',
    );
  }
</script>

<div class="wrap">
  <NowPanel />

  <section class="feed" aria-label="Snapshot timeline">
    {#if S.state?.incompleteRestore}
      <div class="banner">
        <Icon name="alert" size={16} />
        <div class="banner-body">
          <strong>A restore was interrupted.</strong>
          Your save may hold a mixed pair. Restoring the preserved state fixes it.
        </div>
        <button class="btn btn-secondary" onclick={requestRecover}>Recover</button>
      </div>
    {/if}

    <div class="feed-head">
      <h2 class="t-headline">Timeline</h2>
      {#if !isEmpty}
        <span class="t-meta tnum">
          {S.timeline?.totalCount}
          {S.timeline?.totalCount === 1 ? 'snapshot' : 'snapshots'} · {formatBytes(S.timeline?.totalBytes ?? 0)}
        </span>
      {/if}
      <div class="spacer"></div>
      {#if !isEmpty}
        <div class="filters" role="tablist" aria-label="Filter snapshots">
          {#each filters as f (f.id)}
            <button
              class="filter-btn"
              class:active={filter === f.id}
              role="tab"
              aria-selected={filter === f.id}
              onclick={() => (filter = f.id)}
            >
              {f.label}
            </button>
          {/each}
        </div>

        <div class="tools">
          <button
            class="tool-btn"
            class:active={S.selectMode}
            aria-pressed={S.selectMode}
            title="Pick snapshots to delete together"
            onclick={toggleSelectMode}
          >
            <Icon name="check-square" size={14} />
            Select
          </button>

          <div class="cleanup">
            <button
              class="tool-btn"
              class:active={cleanupOpen}
              aria-expanded={cleanupOpen}
              title="Delete everything past a certain age"
              onclick={() => (cleanupOpen = !cleanupOpen)}
            >
              <Icon name="clock" size={14} />
              Clean up
              <Icon name="chevron-down" size={12} />
            </button>

            {#if cleanupOpen}
              <div class="menu card" role="menu" tabindex="-1">
                <p class="menu-title t-label">Delete snapshots older than</p>
                <div class="ages">
                  {#each ages as a (a.hours)}
                    <button class="age-btn" role="menuitem" onclick={() => sweep(a.hours, a.scope)}>
                      {a.label}
                    </button>
                  {/each}
                </div>
                <label class="keep">
                  <input type="checkbox" bind:checked={keepPinned} />
                  <span class="t-meta">Keep pinned snapshots</span>
                </label>
                <p class="menu-note t-meta">You get a count and a size to confirm before anything goes.</p>
              </div>
            {/if}
          </div>
        </div>
      {/if}
    </div>

    {#if S.selectMode && !isEmpty}
      <div class="selbar">
        <span class="t-title tnum">
          {S.selectedIds.length}
          {S.selectedIds.length === 1 ? 'snapshot' : 'snapshots'} selected
        </span>
        <button class="link-btn" onclick={() => selectAllVisible(visibleIds)}>
          {allVisibleSelected ? 'Clear all' : `Select all ${visibleIds.length}`}
        </button>
        <div class="spacer"></div>
        {#if S.selectedIds.length > 0}
          <button class="link-btn" onclick={clearSelection}>Clear</button>
        {/if}
        <button class="btn btn-danger btn-sm" disabled={S.selectedIds.length === 0} onclick={deleteSelected}>
          <Icon name="trash" size={14} />
          Delete
        </button>
        <button class="link-btn" onclick={toggleSelectMode}>Done</button>
      </div>
    {/if}

    <div class="scroll">
      {#if isEmpty}
        <div class="empty">
          <div class="empty-mark"><Icon name="aperture" size={40} strokeWidth={1.2} /></div>
          <h3 class="t-headline">No snapshots yet</h3>
          <p class="t-meta empty-copy">
            Press <kbd>{snapshotKey}</kbd> during a run. It is instant, silent, and never interrupts the
            game; the moment lands here.
          </p>
        </div>
      {:else if visibleRuns.length === 0}
        <div class="empty">
          <p class="t-meta">Nothing matches this filter.</p>
        </div>
      {:else}
        {#each visibleRuns as group, gi (group.kind + group.seed + group.ordinal + gi)}
          <div class="group">
            <div class="group-head">
              {#if group.kind === 'run'}
                <span class="group-glyph run-glyph"><Icon name="zap" size={13} /></span>
                <span class="t-title">Run {group.ordinal}</span>
                <span class="t-mono seed" title="Run seed">{seedHexOf(group.seed)}</span>
                {#if group.stages.length > 0}
                  <span class="stages t-meta">
                    {#each group.stages as st, i (i)}
                      {#if i > 0}<span class="stage-sep"><Icon name="chevron-right" size={11} /></span>{/if}
                      <span class="stage" class:current={i === group.stages.length - 1}>{prettyStage(st)}</span>
                    {/each}
                  </span>
                {/if}
              {:else}
                <span class="group-glyph town-glyph"><Icon name="leaf" size={13} /></span>
                <span class="t-title">In town</span>
              {/if}
              <span class="spacer"></span>
              <span class="t-meta tnum">{group.snapshots.length}</span>
            </div>
            <div class="rail">
              {#each group.snapshots as snap (snap.id)}
                <SnapshotCard snapshot={snap} isNewest={snap.id === newestId} />
              {/each}
            </div>
          </div>
        {/each}
      {/if}
    </div>
  </section>
</div>

<style>
  .wrap {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: 330px minmax(0, 1fr);
    gap: 0;
  }

  .feed {
    min-height: 0;
    display: flex;
    flex-direction: column;
    border-left: 1px solid var(--line);
  }

  .banner {
    display: flex;
    align-items: center;
    gap: 12px;
    margin: 16px 22px 0;
    padding: 12px 16px;
    border: 1px solid color-mix(in srgb, var(--warn), transparent 55%);
    border-radius: var(--radius);
    background: var(--warn-wash);
    color: var(--warn);
    font-size: 13px;
  }

  .banner-body {
    flex: 1;
    color: var(--ink);
  }

  .banner-body strong {
    color: var(--warn);
    margin-right: 4px;
  }

  .feed-head {
    display: flex;
    align-items: baseline;
    gap: 12px;
    padding: 18px 22px 12px;
  }

  .spacer {
    flex: 1;
  }

  .filters {
    display: flex;
    gap: 2px;
    padding: 3px;
    background: color-mix(in srgb, var(--card), var(--ink) 4%);
    border: 1px solid var(--line);
    border-radius: 9px;
  }

  .filter-btn {
    padding: 3px 11px;
    border-radius: 6px;
    font-size: 12px;
    font-weight: 550;
    color: var(--ink-soft);
    transition: background-color var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out);
  }

  .filter-btn:hover {
    color: var(--ink);
  }

  .filter-btn.active {
    background: var(--card);
    color: var(--ink);
    box-shadow: var(--shadow-1);
  }


  .tools {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .tool-btn {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 5px 10px;
    border: 1px solid var(--line);
    border-radius: 9px;
    font-size: 12px;
    font-weight: 550;
    color: var(--ink-soft);
    background: var(--card);
    transition: background-color var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out),
      border-color var(--dur-fast) var(--ease-out);
  }

  .tool-btn:hover {
    color: var(--ink);
    border-color: var(--line-strong, var(--line));
  }

  .tool-btn.active {
    color: var(--accent);
    border-color: color-mix(in srgb, var(--accent), transparent 55%);
    background: var(--accent-wash);
  }

  .cleanup {
    position: relative;
  }

  .menu {
    position: absolute;
    top: calc(100% + 6px);
    right: 0;
    z-index: 30;
    width: 268px;
    padding: 14px;
    display: flex;
    flex-direction: column;
    gap: 10px;
    box-shadow: var(--shadow-2);
    animation: menu-in var(--dur-fast) var(--ease-out);
  }

  @keyframes menu-in {
    from {
      opacity: 0;
      transform: translateY(-4px);
    }
  }

  .menu-title {
    color: var(--ink-soft);
  }

  .ages {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .age-btn {
    padding: 5px 11px;
    border: 1px solid var(--line);
    border-radius: 8px;
    font-size: 12px;
    font-weight: 550;
    color: var(--ink);
    transition: background-color var(--dur-fast) var(--ease-out), border-color var(--dur-fast) var(--ease-out);
  }

  .age-btn:hover {
    background: var(--danger-wash);
    border-color: color-mix(in srgb, var(--danger), transparent 50%);
    color: var(--danger);
  }

  .keep {
    display: flex;
    align-items: center;
    gap: 8px;
    cursor: pointer;
  }

  .keep input {
    accent-color: var(--accent);
  }

  .menu-note {
    color: var(--ink-faint, var(--ink-soft));
    line-height: 1.5;
  }

  .selbar {
    display: flex;
    align-items: center;
    gap: 12px;
    margin: 0 22px 8px;
    padding: 9px 14px;
    border: 1px solid color-mix(in srgb, var(--accent), transparent 60%);
    border-radius: var(--radius);
    background: var(--accent-wash);
    animation: menu-in var(--dur-fast) var(--ease-out);
  }

  .link-btn {
    font-size: 12px;
    font-weight: 550;
    color: var(--accent);
    text-decoration: underline;
    text-underline-offset: 3px;
  }

  .link-btn:hover {
    color: var(--ink);
  }

  .btn-sm {
    padding: 4px 12px;
    font-size: 12px;
  }
  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 0 22px 28px;
  }

  .empty {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 10px;
    padding: 80px 20px;
    text-align: center;
  }

  .empty-mark {
    display: grid;
    place-items: center;
    width: 76px;
    height: 76px;
    border-radius: 24px;
    background: var(--accent-wash);
    color: var(--accent);
    margin-bottom: 6px;
  }

  .empty-copy {
    max-width: 340px;
    line-height: 1.7;
  }

  .group {
    margin-top: 18px;
  }

  .group-head {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 2px;
    min-width: 0;
  }

  .group-glyph {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 8px;
  }

  .run-glyph {
    background: var(--accent-wash);
    color: var(--accent);
  }

  .town-glyph {
    background: var(--good-wash);
    color: var(--good);
  }

  .seed {
    padding: 1px 7px;
    border-radius: 6px;
    background: color-mix(in srgb, var(--card), var(--ink) 5%);
    border: 1px solid var(--line);
    color: var(--ink-faint);
    letter-spacing: 0.04em;
  }

  .stages {
    display: flex;
    align-items: center;
    gap: 2px;
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
  }

  .stage-sep {
    color: var(--ink-faint);
    display: grid;
    place-items: center;
    opacity: 0.7;
  }

  .stage.current {
    color: var(--ink);
    font-weight: 550;
  }

  .rail {
    position: relative;
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding-left: 12px;
    margin-left: 11px;
    border-left: 2px solid var(--line);
  }
</style>
