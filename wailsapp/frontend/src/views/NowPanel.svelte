<script lang="ts">
  import { S, takeSnapshot, requestRestoreLatest, requestUndo } from '../lib/stores.svelte';
  import { formatGold, formatHP, prettyStage } from '../lib/format';
  import Icon from '../lib/Icon.svelte';

  let flash = $state(false);
  let lastFlash = 0;
  $effect(() => {
    if (S.restoredFlash !== lastFlash) {
      lastFlash = S.restoredFlash;
      flash = true;
      setTimeout(() => (flash = false), 900);
    }
  });

  let hk = $derived(
    Object.fromEntries((S.state?.hotkeys ?? []).map((h) => [h.action, h.binding])),
  );
  let live = $derived(S.live);

  let labelOpen = $state(false);
  let labelText = $state('');

  async function snapWithLabel() {
    await takeSnapshot(labelText.trim());
    labelOpen = false;
    labelText = '';
  }
</script>

<aside aria-label="Current state">
  <div class="pad">
    <span class="t-label">Right now</span>

    {#if !live}
      <div class="state-card card"></div>
    {:else if !live.available}
      <div class="state-card card unavailable">
        <Icon name="clock" size={18} />
        <p class="t-meta">{live.problem}</p>
      </div>
    {:else}
      <div class="state-card card" class:flash>
        <div class="state-head">
          {#if live.inRun}
            <span class="chip chip-good"><span class="live-dot"></span>In a run</span>
            <span class="t-meta tnum">Run {live.ordinal}</span>
          {:else}
            <span class="chip chip-neutral">In town</span>
          {/if}
        </div>

        {#if live.inRun}
          <h1 class="t-display">{prettyStage(live.stage)}</h1>
          <p class="floor-line t-meta">
            Floor <span class="t-figure floor-num">{live.floor}</span>
            {#if live.playTime}
              <span class="dot-sep">·</span>{live.playTime} played
            {/if}
          </p>

          <div class="stats">
            <div class="stat">
              <span class="stat-icon lv"><Icon name="star" size={13} /></span>
              <span class="t-figure stat-val">{live.level}</span>
              <span class="t-label">Level</span>
            </div>
            <div class="stat">
              <span class="stat-icon hp"><Icon name="heart" size={13} /></span>
              <span class="t-figure stat-val">{formatHP(live.hp)}</span>
              <span class="t-label">HP</span>
            </div>
            <div class="stat">
              <span class="stat-icon mp"><Icon name="droplet" size={13} /></span>
              <span class="t-figure stat-val">{live.mp}</span>
              <span class="t-label">MP</span>
            </div>
            <div class="stat">
              <span class="stat-icon gold"><Icon name="coins" size={13} /></span>
              <span class="t-figure stat-val">{formatGold(live.gold)}</span>
              <span class="t-label">Gold</span>
            </div>
          </div>
        {:else}
          <h1 class="t-display town-title">Resting in town</h1>
          <p class="t-meta">Nothing at stake. A good moment to snapshot the profile.</p>
        {/if}

        {#if live.multiplayer}
          <span class="chip chip-warn mp-warn" title="This summary only reflects player 1.">
            <Icon name="alert" size={12} />Multiplayer save
          </span>
        {/if}

        <div class="profile-line t-meta">
          <span class="pname">{live.playerName || 'Unknown'}</span>
          <span class="dot-sep">·</span><Icon name="gem" size={12} />
          <span class="tnum">{live.sapphire}</span>
          <span class="dot-sep">·</span><Icon name="skull" size={12} />
          <span class="tnum">{live.deathCount}</span>
        </div>
      </div>
    {/if}

    <div class="actions">
      <button class="btn btn-primary btn-lg snap-btn" onclick={() => takeSnapshot('')}>
        <Icon name="camera" size={17} />
        Snapshot now
        {#if hk['snapshot']}<kbd class="on-fill">{hk['snapshot']}</kbd>{/if}
      </button>
      {#if labelOpen}
        <form
          class="label-form"
          onsubmit={(e) => {
            e.preventDefault();
            void snapWithLabel();
          }}
        >
          <!-- svelte-ignore a11y_autofocus -->
          <input
            class="field"
            placeholder="Note, e.g. before boss"
            bind:value={labelText}
            maxlength="60"
            autofocus
            onkeydown={(e) => {
              if (e.key === 'Escape') labelOpen = false;
            }}
          />
          <button class="btn btn-secondary" type="submit">Capture</button>
        </form>
      {:else}
        <button class="with-note" onclick={() => (labelOpen = true)}>Snapshot with a note...</button>
      {/if}
      <p class="honesty t-meta">
        Captures the game's last autosave from disk, not this exact frame.
      </p>

      <div class="restore-row">
        <button
          class="btn btn-secondary"
          onclick={requestRestoreLatest}
          disabled={(S.timeline?.totalCount ?? 0) === 0}
          title={S.state?.gameRunning ? 'Sephiria is running. Quit to the main menu, then load the restored save.' : ''}
        >
          <Icon name="restore" size={15} />
          Restore latest
          {#if hk['restore_latest']}<kbd>{hk['restore_latest']}</kbd>{/if}
        </button>
        {#if S.state?.undoAvailable}
          <button class="btn btn-ghost" onclick={requestUndo}>
            <Icon name="undo" size={15} />
            Undo
            {#if hk['undo']}<kbd>{hk['undo']}</kbd>{/if}
          </button>
        {/if}
      </div>

      {#if S.state?.gameRunning}
        <div class="running-note t-meta">
          <Icon name="info" size={14} />
          Sephiria is running. Quit to the main menu first, restore, then load the save from there.
        </div>
      {/if}
    </div>
  </div>
</aside>

<style>
  aside {
    min-height: 0;
    overflow-y: auto;
    background: var(--page);
  }

  .pad {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 18px 20px 26px 22px;
  }

  .state-card {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 16px;
    min-height: 120px;
    transition: box-shadow var(--dur-slow) var(--ease-out);
  }

  .state-card.flash {
    animation: land var(--dur-slow) var(--ease-out);
  }

  @keyframes land {
    0% {
      box-shadow: 0 0 0 3px color-mix(in srgb, var(--good), transparent 20%);
    }
    100% {
      box-shadow: 0 0 0 3px transparent;
    }
  }

  .state-card.unavailable {
    align-items: flex-start;
    color: var(--ink-faint);
  }

  .state-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }

  .live-dot {
    width: 7px;
    height: 7px;
    border-radius: 99px;
    background: currentColor;
    animation: breathe 2.4s var(--ease-in-out) infinite;
  }

  @keyframes breathe {
    0%,
    100% {
      opacity: 1;
    }
    50% {
      opacity: 0.35;
    }
  }

  .floor-line {
    display: flex;
    align-items: baseline;
    gap: 5px;
  }

  .floor-num {
    font-size: 17px;
    color: var(--ink);
  }

  .town-title {
    font-size: 22px;
  }

  .stats {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 6px;
    margin-top: 2px;
  }

  .stat {
    display: grid;
    grid-template-columns: auto 1fr;
    grid-template-rows: auto auto;
    align-items: center;
    column-gap: 8px;
    padding: 8px 10px;
    border-radius: 9px;
    background: color-mix(in srgb, var(--card), var(--ink) 3%);
    border: 1px solid var(--line);
    min-width: 0;
  }

  .stat-icon {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 7px;
    grid-row: 1 / 3;
  }

  .stat-icon.lv {
    color: var(--accent);
    background: var(--accent-wash);
  }

  .stat-icon.hp {
    color: var(--danger);
    background: var(--danger-wash);
  }

  .stat-icon.mp {
    color: var(--ink-soft);
    background: color-mix(in srgb, var(--card), var(--ink) 7%);
  }

  .stat-icon.gold {
    color: var(--warn);
    background: var(--warn-wash);
  }

  .stat-val {
    font-size: 15px;
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .mp-warn {
    align-self: flex-start;
  }

  .profile-line {
    display: flex;
    align-items: center;
    gap: 5px;
    padding-top: 8px;
    border-top: 1px solid var(--line);
  }

  .pname {
    color: var(--ink);
    font-weight: 550;
  }

  .dot-sep {
    color: var(--ink-faint);
    margin: 0 1px;
  }

  .actions {
    display: flex;
    flex-direction: column;
    gap: 9px;
    margin-top: 6px;
  }

  .snap-btn {
    justify-content: center;
    gap: 10px;
  }

  .snap-btn kbd.on-fill {
    background: color-mix(in srgb, var(--accent-fill), var(--accent-on) 14%);
    border-color: color-mix(in srgb, var(--accent-on), transparent 55%);
    color: var(--accent-on);
  }

  .with-note {
    align-self: center;
    font-size: 12px;
    color: var(--ink-faint);
    transition: color var(--dur-fast) var(--ease-out);
  }

  .with-note:hover {
    color: var(--accent);
  }

  .label-form {
    display: flex;
    gap: 6px;
  }

  .honesty {
    text-align: center;
    font-size: 11.5px;
    color: var(--ink-faint);
  }

  .restore-row {
    display: flex;
    flex-direction: column;
    gap: 8px;
    margin-top: 6px;
  }

  .running-note {
    display: flex;
    gap: 8px;
    padding: 10px 12px;
    border-radius: 10px;
    background: color-mix(in srgb, var(--card), var(--ink) 3%);
    border: 1px solid var(--line);
    color: var(--ink-soft);
    line-height: 1.55;
  }

  .running-note :global(svg) {
    flex-shrink: 0;
    color: var(--ink-faint);
  }
</style>
