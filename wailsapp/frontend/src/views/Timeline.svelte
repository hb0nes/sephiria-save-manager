<script lang="ts">
  import { S, requestRecover } from '../lib/stores.svelte';
  import { formatBytes, prettyStage, seedHexOf } from '../lib/format';
  import Icon from '../lib/Icon.svelte';
  import NowPanel from './NowPanel.svelte';
  import SnapshotCard from './SnapshotCard.svelte';

  type Filter = 'all' | 'pinned' | 'auto';
  let filter = $state<Filter>('all');

  const filters: Array<{ id: Filter; label: string }> = [
    { id: 'all', label: 'All' },
    { id: 'pinned', label: 'Pinned' },
    { id: 'auto', label: 'Auto' },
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

  let isEmpty = $derived((S.timeline?.totalCount ?? 0) === 0);
  let snapshotKey = $derived(S.state?.hotkeys.find((h) => h.action === 'snapshot')?.binding ?? 'Ctrl+F5');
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
      {/if}
    </div>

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
