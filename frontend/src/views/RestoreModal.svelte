<script lang="ts">
  import { S, cancelPending, confirmPending } from '../lib/stores.svelte';
  import { clockTime } from '../lib/format';
  import Icon from '../lib/Icon.svelte';

  let p = $derived(S.pendingRestore);

  let title = $derived.by(() => {
    switch (p?.kind) {
      case 'restore':
        return 'Restore this snapshot?';
      case 'restoreLatest':
        return 'Restore the latest snapshot?';
      case 'undo':
        return 'Undo the last restore?';
      case 'recover':
        return 'Recover the interrupted restore?';
      default:
        return '';
    }
  });
</script>

<svelte:window
  onkeydown={(e) => {
    if (e.key === 'Escape') cancelPending();
  }}
/>

<div class="scrim" role="presentation" onclick={cancelPending}>
  <div
    class="modal card"
    role="dialog"
    aria-modal="true"
    aria-label={title}
    tabindex="-1"
    onclick={(e) => e.stopPropagation()}
    onkeydown={(e) => {
      if (e.key === 'Escape') cancelPending();
      e.stopPropagation();
    }}
  >
    <div class="head">
      <span class="head-icon accent"><Icon name="restore" size={18} /></span>
      <h2 class="t-headline">{title}</h2>
    </div>

    {#if p?.snapshot}
      <div class="target card">
        <span class="t-figure clock">{clockTime(p.snapshot.takenUnix)}</span>
        {#if p.snapshot.inRun}
          <span class="t-title">{p.snapshot.stage}</span>
          <span class="t-meta tnum">floor {p.snapshot.floor} · Lv {p.snapshot.level}
            {#if p.snapshot.playTime}&nbsp;· {p.snapshot.playTime}{/if}
          </span>
        {:else}
          <span class="t-title">In town</span>
        {/if}
        {#if p.snapshot.label}
          <span class="chip chip-accent">{p.snapshot.label}</span>
        {/if}
      </div>
    {/if}

    <p class="reassure t-body">
      {#if S.live?.inRun}
        Your current run - {S.live.stage}, floor {S.live.floor} - is saved first so you can undo
        this.
      {:else}
        Your current save is preserved first so you can undo this.
      {/if}
    </p>

    {#if S.state?.gameRunning}
      <p class="running-note t-meta">
        <Icon name="alert" size={13} />
        Sephiria is still running. If you have not already, quit to the main menu, then load the
        restored save from there.
      </p>
    {/if}

    <div class="row">
      <button class="btn btn-ghost" onclick={cancelPending}>Cancel</button>
      <button class="btn btn-primary" onclick={confirmPending}>
        <Icon name="restore" size={15} />
        Restore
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

  .head-icon.accent {
    background: var(--accent-wash);
    color: var(--accent);
  }

  .target {
    display: flex;
    align-items: baseline;
    gap: 10px;
    padding: 12px 14px;
    flex-wrap: wrap;
  }

  .clock {
    font-size: 15px;
    color: var(--accent);
  }

  .reassure {
    color: var(--ink-soft);
    line-height: 1.6;
  }

  .row {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 4px;
  }

  .running-note {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    padding: 10px 12px;
    border-radius: 10px;
    background: var(--warn-wash);
    color: var(--warn);
    line-height: 1.55;
  }

  .running-note :global(svg) {
    flex-shrink: 0;
    margin-top: 1px;
  }
</style>
