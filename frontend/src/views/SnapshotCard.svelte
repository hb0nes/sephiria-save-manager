<script lang="ts">
  import type { SnapshotVM } from '../lib/api';
  import { api } from '../lib/api';
  import { S, requestRestore, refreshData, toggleSelected, isSelected } from '../lib/stores.svelte';
  import { clockTime, whenLabel, formatGold, formatHP, prettyStage, triggerLabel, isAutoTrigger } from '../lib/format';
  import Icon from '../lib/Icon.svelte';
  import SnapshotDetail from './SnapshotDetail.svelte';

  let { snapshot, isNewest = false }: { snapshot: SnapshotVM; isNewest?: boolean } = $props();

  let selecting = $derived(S.selectMode);
  // Pinned means protected: the detail view refuses to delete a pinned
  // snapshot, so selection mode must not become a way around that.
  let selectable = $derived(S.selectMode && !snapshot.pinned);
  let picked = $derived(selectable && isSelected(snapshot.id));
  let expanded = $derived(!S.selectMode && S.expandedId === snapshot.id);
  let arrived = $derived(S.arrivedId === snapshot.id);
  let pulse = $derived(S.dedupePulseId === snapshot.id);
  let restored = $derived(S.restoredId === snapshot.id);

  // Re-render relative times every 30 s.
  let now = $state(Date.now());
  $effect(() => {
    const t = setInterval(() => (now = Date.now()), 30_000);
    return () => clearInterval(t);
  });

  // In selection mode the whole row is a checkbox; otherwise it expands.
  function toggle() {
    if (S.selectMode) {
      if (selectable) toggleSelected(snapshot.id);
      return;
    }
    S.expandedId = expanded ? '' : snapshot.id;
  }

  async function togglePin(e: MouseEvent) {
    e.stopPropagation();
    await api.SetPinned(snapshot.id, !snapshot.pinned);
    await refreshData();
  }

  function clearFx() {
    if (arrived) S.arrivedId = '';
    if (pulse) S.dedupePulseId = '';
    if (restored) S.restoredId = '';
  }
</script>

<article
  class="snap card"
  class:expanded
  class:arrived
  class:pulse
  class:restored
  class:picked
  class:selecting
  onanimationend={clearFx}
>
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <!-- Both roles are interactive; the analyser cannot see through the ternary. -->
  <div
    class="row"
    role={selecting ? 'checkbox' : 'button'}
    tabindex="0"
    aria-expanded={selecting ? undefined : expanded}
    aria-checked={selecting ? picked : undefined}
    onclick={toggle}
    onkeydown={(e) => {
      if (e.key === 'Enter' || e.key === ' ') {
        e.preventDefault();
        toggle();
      }
    }}
  >
    {#if selecting}
      {#if snapshot.pinned}
        <span class="tick locked" title="Pinned snapshots are kept; unpin to delete">
          <Icon name="pin" size={11} />
        </span>
      {:else}
        <span class="tick" class:on={picked} aria-hidden="true">
          {#if picked}<Icon name="check" size={12} strokeWidth={2.4} />{/if}
        </span>
      {/if}
    {:else}
      <span class="node" class:node-pinned={snapshot.pinned} class:node-auto={isAutoTrigger(snapshot.trigger)}></span>
    {/if}

    <div class="time">
      <span class="t-figure clock">{clockTime(snapshot.takenUnix)}</span>
      <span class="t-meta rel">{whenLabel(snapshot.takenUnix, now)}</span>
    </div>

    <div class="main">
      <div class="line1">
        {#if snapshot.inRun}
          <span class="t-title">{prettyStage(snapshot.stage)}</span>
          <span class="floor tnum">floor {snapshot.floor}</span>
        {:else}
          <span class="t-title town">In town</span>
        {/if}
        {#if snapshot.label}
          <span class="chip chip-accent label-chip" title="Note">{snapshot.label}</span>
        {/if}
        {#if isNewest}
          <span class="chip chip-good">latest</span>
        {/if}
        {#if isAutoTrigger(snapshot.trigger)}
          <span class="chip chip-neutral">{triggerLabel(snapshot.trigger)}</span>
        {/if}
        {#if snapshot.multiplayer}
          <span class="chip chip-warn">multiplayer</span>
        {/if}
      </div>
      {#if snapshot.inRun}
        <div class="line2 t-meta tnum">
          Lv {snapshot.level}
          <span class="sep">·</span><span class="hp-ico"><Icon name="heart" size={11} /></span>{formatHP(snapshot.hp)}
          <span class="sep">·</span><span class="gold-ico"><Icon name="coins" size={11} /></span>{formatGold(snapshot.gold)}
          {#if snapshot.playTime}<span class="sep">·</span>{snapshot.playTime}{/if}
        </div>
      {:else}
        <div class="line2 t-meta">{snapshot.playerName}</div>
      {/if}
    </div>

    <div class="side">
      {#if snapshot.pinned}
        <button class="icon-btn pinned" title="Unpin" aria-label="Unpin" onclick={togglePin}>
          <Icon name="pin" size={14} />
        </button>
      {:else}
        <button class="icon-btn hover-only" title="Pin - never pruned" aria-label="Pin" onclick={togglePin}>
          <Icon name="pin" size={14} />
        </button>
      {/if}
      <button
        class="btn btn-primary restore-btn hover-only"
        onclick={(e) => {
          e.stopPropagation();
          requestRestore(snapshot);
        }}
      >
        <Icon name="restore" size={14} />
        Restore
      </button>
      <span class="expander" class:open={expanded}><Icon name="chevron-down" size={15} /></span>
    </div>
  </div>

  {#if expanded}
    <SnapshotDetail {snapshot} />
  {/if}
</article>

<style>
  .snap {
    position: relative;
    transition:
      border-color var(--dur-fast) var(--ease-out),
      box-shadow var(--dur-fast) var(--ease-out),
      transform var(--dur-fast) var(--ease-out);
  }

  .snap:hover {
    border-color: var(--line-strong);
    box-shadow: var(--shadow-1);
  }

  .snap.expanded {
    border-color: var(--line-strong);
    box-shadow: var(--glow);
  }

  .snap.arrived {
    animation: arrive var(--dur-slow) var(--ease-out);
  }

  @keyframes arrive {
    0% {
      opacity: 0;
      transform: translateY(-10px) scale(0.985);
      box-shadow: 0 0 0 3px color-mix(in srgb, var(--accent), transparent 30%);
    }
    60% {
      opacity: 1;
    }
    100% {
      transform: none;
      box-shadow: 0 0 0 3px transparent;
    }
  }

  .snap.pulse {
    animation: already 700ms var(--ease-in-out);
  }

  @keyframes already {
    0%,
    100% {
      box-shadow: 0 0 0 0 transparent;
    }
    35% {
      box-shadow: 0 0 0 3px color-mix(in srgb, var(--warn), transparent 35%);
    }
  }

  .snap.restored {
    animation: landed 900ms var(--ease-out);
  }

  @keyframes landed {
    0% {
      box-shadow: 0 0 0 4px color-mix(in srgb, var(--good), transparent 15%);
    }
    100% {
      box-shadow: 0 0 0 4px transparent;
    }
  }

  .row {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 11px 14px;
    cursor: pointer;
  }

  .node {
    position: absolute;
    top: 23px;
    left: -19px;
    width: 8px;
    height: 8px;
    border-radius: 99px;
    background: var(--ink-faint);
    outline: 3px solid var(--page);
  }

  .node-pinned {
    background: var(--accent);
  }

  .node-auto {
    background: var(--line-strong);
  }

  .time {
    display: flex;
    flex-direction: column;
    width: 92px;
    flex-shrink: 0;
  }

  .clock {
    font-size: 14.5px;
  }

  .rel {
    font-size: 11px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .main {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .line1 {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    flex-wrap: wrap;
  }

  .floor {
    font-size: 12.5px;
    color: var(--ink-soft);
  }

  .town {
    color: var(--ink-soft);
  }

  .label-chip {
    max-width: 180px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .line2 {
    display: flex;
    align-items: center;
    gap: 5px;
  }

  .sep {
    color: var(--ink-faint);
    opacity: 0.7;
  }

  .hp-ico {
    color: var(--danger);
    display: grid;
    place-items: center;
  }

  .gold-ico {
    color: var(--warn);
    display: grid;
    place-items: center;
  }

  .side {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .hover-only {
    opacity: 0;
    transition: opacity var(--dur-fast) var(--ease-out);
  }

  .snap:hover .hover-only,
  .snap.expanded .hover-only,
  .row:focus-visible .hover-only,
  .side:focus-within .hover-only {
    opacity: 1;
  }

  .icon-btn {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 8px;
    color: var(--ink-faint);
    transition: background-color var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out);
  }

  .icon-btn:hover {
    background: var(--accent-wash);
    color: var(--accent);
  }

  .icon-btn.pinned {
    color: var(--accent);
  }

  .restore-btn {
    min-height: 30px;
    padding: 0 12px;
    font-size: 12.5px;
    border-radius: 8px;
  }

  .expander {
    display: grid;
    place-items: center;
    color: var(--ink-faint);
    transition: transform var(--dur) var(--ease-out);
  }

  .expander.open {
    transform: rotate(180deg);
  }

  /* --- selection mode --- */

  .tick {
    flex-shrink: 0;
    display: grid;
    place-items: center;
    width: 17px;
    height: 17px;
    border: 1.5px solid var(--line-strong, var(--ink-soft));
    border-radius: 5px;
    color: var(--page);
    transition: background-color var(--dur-fast) var(--ease-out), border-color var(--dur-fast) var(--ease-out);
  }

  .tick.on {
    background: var(--accent);
    border-color: var(--accent);
  }

  .tick.locked {
    border-style: dashed;
    border-color: var(--line);
    color: var(--ink-soft);
  }

  .snap.selecting {
    cursor: pointer;
  }

  .snap.picked {
    border-color: color-mix(in srgb, var(--accent), transparent 40%);
    background: var(--accent-wash);
  }

  .snap.selecting .hover-only,
  .snap.selecting .expander {
    display: none;
  }

  .snap.selecting .icon-btn.pinned {
    pointer-events: none;
  }
</style>
