<script lang="ts">
  import { S, applyTheme, toast } from '../lib/stores.svelte';
  import { api } from '../lib/api';
  import { bindingFromEvent, formatBytes } from '../lib/format';
  import Icon from '../lib/Icon.svelte';
  import AssetImportFlow from './AssetImportFlow.svelte';

  let showImportFlow = $state(false);

  function importDate(iso: string): string {
    if (!iso) return '';
    const d = new Date(iso);
    return Number.isNaN(d.getTime()) ? '' : d.toLocaleDateString();
  }

  function onAssetsImported() {
    showImportFlow = false;
    toast('success', 'Item names and icons imported.');
  }

  const themes: Array<{ id: string; blurb: string }> = [
    { id: 'forest', blurb: 'Deep greens and filtered light' },
    { id: 'sand', blurb: 'Warm pale neutrals, sunlit' },
    { id: 'walnut', blurb: 'Dark warm browns, sand text' },
    { id: 'sapphire', blurb: 'Cold night blues, iced accent' },
    { id: 'porcelain', blurb: 'Cool glaze, delft blue' },
  ];

  let capturing = $state(''); // action currently being rebound
  let captureError = $state('');
  let usage = $state<{ count: number; bytes: number } | null>(null);
  let maxSnapshots = $state(50);

  $effect(() => {
    maxSnapshots = S.state?.maxSnapshots ?? 50;
    api
      .SnapshotUsage()
      .then((u) => (usage = u as { count: number; bytes: number }))
      .catch(() => {});
  });

  async function onCaptureKey(e: KeyboardEvent) {
    if (!capturing) return;
    e.preventDefault();
    e.stopPropagation();
    if (e.key === 'Escape') {
      capturing = '';
      captureError = '';
      return;
    }
    const binding = bindingFromEvent(e);
    if (!binding) return; // a bare modifier; keep waiting
    try {
      const updated = await api.Rebind(capturing, binding);
      if (S.state) {
        const h = S.state.hotkeys.find((x) => x.action === updated.action);
        if (h) h.binding = updated.binding;
      }
      capturing = '';
      captureError = '';
    } catch (err) {
      captureError = String(err).replace(/^Error: /, '');
    }
  }

  async function toggleSound(on: boolean) {
    if (S.state) S.state.soundEnabled = on;
    await api.SetSound(on);
  }

  async function toggleConfirm(on: boolean) {
    if (S.state) S.state.confirmOnRestore = on;
    await api.SetConfirmOnRestore(on);
  }

  async function toggleForce(on: boolean) {
    if (S.state) S.state.allowRestoreWhileGameRunning = on;
    await api.SetAllowForce(on);
  }

  async function commitMax() {
    const n = Math.max(1, Math.min(500, Math.round(maxSnapshots)));
    maxSnapshots = n;
    if (S.state) S.state.maxSnapshots = n;
    try {
      await api.SetMaxSnapshots(n);
    } catch (e) {
      toast('error', String(e));
    }
  }

  async function changeDir() {
    try {
      S.state = await api.ChooseSaveDir();
    } catch (e) {
      toast('error', String(e));
    }
  }
</script>

<svelte:window onkeydown={onCaptureKey} />

<div class="scroll">
  <div class="col">
    <section>
      <h2 class="t-headline">Hotkeys</h2>
      <p class="t-meta sect-sub">
        Global: they work while the game is fullscreen and this window is hidden. Click a binding,
        then press the new keys.
      </p>
      <div class="card rows">
        {#each S.state?.hotkeys ?? [] as h (h.action)}
          <div class="row">
            <span class="row-label">{h.label}</span>
            <span class="spacer"></span>
            {#if capturing === h.action}
              <span class="capture-hint t-meta">press keys, Esc cancels</span>
              <button class="bind capturing" onclick={() => (capturing = '')}>
                <span class="cap-dot"></span>listening
              </button>
            {:else}
              <button
                class="bind"
                title="Click to rebind"
                onclick={() => {
                  capturing = h.action;
                  captureError = '';
                }}
              >
                {h.binding || 'not set'}
              </button>
            {/if}
          </div>
        {/each}
        {#if captureError}
          <div class="row err-row">
            <Icon name="alert" size={13} />
            <span class="t-meta err-text">{captureError}</span>
          </div>
        {/if}
      </div>
    </section>

    <section>
      <h2 class="t-headline">Behaviour</h2>
      <div class="card rows">
        <div class="row">
          <div class="row-text">
            <span class="row-label">Confirm before restoring</span>
            <span class="t-meta">Hotkey restores never ask; this covers the window.</span>
          </div>
          <span class="spacer"></span>
          <button
            class="switch"
            class:on={S.state?.confirmOnRestore}
            role="switch"
            aria-checked={S.state?.confirmOnRestore}
            aria-label="Confirm before restoring"
            onclick={() => toggleConfirm(!S.state?.confirmOnRestore)}
          >
            <span class="knob"></span>
          </button>
        </div>
        <div class="row">
          <div class="row-text">
            <span class="row-label">Sound cue on hotkey results</span>
            <span class="t-meta">In fullscreen the sound is the channel you can rely on.</span>
          </div>
          <span class="spacer"></span>
          <button
            class="switch"
            class:on={S.state?.soundEnabled}
            role="switch"
            aria-checked={S.state?.soundEnabled}
            aria-label="Sound cue"
            onclick={() => toggleSound(!S.state?.soundEnabled)}
          >
            <span class="knob"></span>
          </button>
        </div>
        <div class="row">
          <div class="row-text">
            <span class="row-label">Restore while the game is running</span>
            <span class="t-meta">
              On by default: quit to the main menu, restore, then load the save from there, all
              while Sephiria keeps running. Turn this off only if you want restores to refuse
              outright until Sephiria closes completely.
            </span>
          </div>
          <span class="spacer"></span>
          <button
            class="switch"
            class:on={S.state?.allowRestoreWhileGameRunning}
            role="switch"
            aria-checked={S.state?.allowRestoreWhileGameRunning}
            aria-label="Restore while game running"
            onclick={() => toggleForce(!S.state?.allowRestoreWhileGameRunning)}
          >
            <span class="knob"></span>
          </button>
        </div>
      </div>
    </section>

    <section>
      <h2 class="t-headline">Storage</h2>
      <div class="card rows">
        <div class="row">
          <div class="row-text">
            <span class="row-label">Save folder</span>
            <span class="t-mono dir">{S.state?.saveDir}</span>
          </div>
          <span class="spacer"></span>
          <button class="btn btn-secondary" onclick={changeDir}>
            <Icon name="folder" size={14} />Change
          </button>
        </div>
        <div class="row">
          <div class="row-text">
            <span class="row-label">Snapshots kept per slot</span>
            <span class="t-meta">Oldest are pruned beyond this; pinned and pre-restore ones never are.</span>
          </div>
          <span class="spacer"></span>
          <input
            class="field num"
            type="number"
            min="1"
            max="500"
            bind:value={maxSnapshots}
            onchange={commitMax}
            aria-label="Snapshots kept per slot"
          />
        </div>
        <div class="row">
          <div class="row-text">
            <span class="row-label">Snapshot store</span>
            {#if usage}
              <span class="t-meta tnum">
                {usage.count}
                {usage.count === 1 ? 'snapshot' : 'snapshots'} · {formatBytes(usage.bytes)} for {S.state?.activeSlot}
              </span>
            {/if}
          </div>
          <span class="spacer"></span>
          <button class="btn btn-ghost" onclick={() => api.OpenSnapshotsFolder()}>
            <Icon name="folder" size={14} />Open
          </button>
        </div>
      </div>
    </section>

    <section>
      <h2 class="t-headline">Assets</h2>
      <p class="t-meta sect-sub">Item names and icons, imported from your own copy of the game.</p>
      <div class="card rows">
        <div class="row">
          <div class="row-text">
            <span class="row-label">Imported</span>
            {#if S.assets?.imported}
              <span class="t-meta tnum">
                {Object.keys(S.assets.items).length} items
                {#if S.assets.meta.gameVersion}· game {S.assets.meta.gameVersion}{/if}
                {#if S.assets.meta.importedAt}· imported {importDate(S.assets.meta.importedAt)}{/if}
              </span>
            {:else}
              <span class="t-meta">Nothing imported yet. Names show as entity ids, icons as a placeholder.</span>
            {/if}
          </div>
          <span class="spacer"></span>
          <button class="btn btn-secondary" onclick={() => (showImportFlow = !showImportFlow)}>
            <Icon name="folder" size={14} />
            {S.assets?.imported ? 'Re-import' : 'Import'}
          </button>
        </div>
        {#if showImportFlow}
          <div class="row import-row">
            <AssetImportFlow onImported={onAssetsImported} />
          </div>
        {/if}
      </div>
    </section>

    <section>
      <h2 class="t-headline">Theme</h2>
      <div class="themes">
        {#each themes as t (t.id)}
          <!-- data-theme scopes each preview to its own token set -->
          <button
            class="theme-card"
            data-theme={t.id}
            class:active={S.state?.theme === t.id}
            onclick={() => applyTheme(t.id)}
          >
            <span class="preview">
              <span class="p-chrome">
                <span class="p-dot"></span><span class="p-dot p-accent"></span>
              </span>
              <span class="p-card">
                <span class="p-line w60"></span>
                <span class="p-line w40"></span>
                <span class="p-btn"></span>
              </span>
            </span>
            <span class="theme-meta">
              <span class="theme-title">{t.id}</span>
              <span class="theme-blurb">{t.blurb}</span>
            </span>
            {#if S.state?.theme === t.id}
              <span class="theme-on"><Icon name="check" size={13} /></span>
            {/if}
          </button>
        {/each}
      </div>
    </section>

    <section>
      <h2 class="t-headline">About</h2>
      <div class="card rows">
        <div class="row">
          <div class="row-text">
            <span class="row-label">Sephiria Save Manager</span>
            <span class="t-meta">Version {S.state?.version} · closing the window hides it to the tray; hotkeys stay live.</span>
          </div>
          <span class="spacer"></span>
          <button class="btn btn-ghost" onclick={() => api.OpenLogFolder()}>
            <Icon name="folder" size={14} />Logs
          </button>
          <button class="btn btn-danger" onclick={() => api.Quit()}>
            <Icon name="power" size={14} />Quit completely
          </button>
        </div>
      </div>
    </section>
  </div>
</div>

<style>
  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  .col {
    max-width: 720px;
    margin: 0 auto;
    padding: 22px 24px 48px;
    display: flex;
    flex-direction: column;
    gap: 26px;
  }

  section {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .sect-sub {
    margin-top: -4px;
  }

  .rows {
    display: flex;
    flex-direction: column;
  }

  .row {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 13px 16px;
    border-bottom: 1px solid var(--line);
  }

  .row:last-child {
    border-bottom: none;
  }

  .row-text {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
    max-width: 420px;
  }

  .row-label {
    font-weight: 550;
    font-size: 13.5px;
  }

  .spacer {
    flex: 1;
  }

  .bind {
    font-family: var(--font-mono);
    font-size: 12px;
    padding: 5px 12px;
    border: 1px solid var(--line-strong);
    border-bottom-width: 2px;
    border-radius: 8px;
    background: color-mix(in srgb, var(--card), var(--ink) 3%);
    color: var(--ink);
    transition: border-color var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out);
  }

  .bind:hover {
    border-color: var(--accent);
    color: var(--accent);
  }

  .bind.capturing {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    border-color: var(--accent);
    color: var(--accent);
  }

  .cap-dot {
    width: 7px;
    height: 7px;
    border-radius: 99px;
    background: currentColor;
    animation: cap-pulse 1s var(--ease-in-out) infinite;
  }

  @keyframes cap-pulse {
    0%,
    100% {
      opacity: 1;
    }
    50% {
      opacity: 0.25;
    }
  }

  .capture-hint {
    font-size: 11.5px;
  }

  .err-row {
    color: var(--danger);
    gap: 8px;
  }

  .err-text {
    color: var(--danger);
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

  .import-row {
    align-items: stretch;
    display: block;
    padding-top: 4px;
  }

  .dir {
    font-size: 11px;
    color: var(--ink-faint);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .num {
    width: 84px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }

  .themes {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
    gap: 10px;
  }

  /* Each card renders in its own theme's tokens via data-theme. */
  .theme-card {
    position: relative;
    display: flex;
    flex-direction: column;
    gap: 0;
    border-radius: var(--radius);
    border: 1px solid var(--line-strong);
    background: var(--page);
    overflow: hidden;
    text-align: left;
    transition: transform var(--dur-fast) var(--ease-out), box-shadow var(--dur-fast) var(--ease-out);
  }

  .theme-card:hover {
    transform: translateY(-2px);
    box-shadow: var(--shadow-2);
  }

  .theme-card.active {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }

  .preview {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 12px 12px 0;
    height: 74px;
  }

  .p-chrome {
    display: flex;
    gap: 4px;
  }

  .p-dot {
    width: 7px;
    height: 7px;
    border-radius: 99px;
    background: var(--line-strong);
  }

  .p-accent {
    background: var(--accent);
  }

  .p-card {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 5px;
    background: var(--card);
    border: 1px solid var(--line);
    border-bottom: none;
    border-radius: 8px 8px 0 0;
    padding: 8px 9px;
  }

  .p-line {
    height: 4px;
    border-radius: 99px;
    background: var(--ink-soft);
    opacity: 0.55;
  }

  .p-line.w60 {
    width: 60%;
  }

  .p-line.w40 {
    width: 40%;
    background: var(--ink-faint);
  }

  .p-btn {
    width: 34%;
    height: 8px;
    border-radius: 99px;
    background: var(--accent-fill);
    margin-top: 2px;
  }

  .theme-meta {
    display: flex;
    flex-direction: column;
    gap: 1px;
    padding: 9px 12px 11px;
    border-top: 1px solid var(--line);
    background: var(--card);
  }

  .theme-title {
    font-weight: 600;
    font-size: 13px;
    text-transform: capitalize;
    color: var(--ink);
  }

  .theme-blurb {
    font-size: 11.5px;
    color: var(--ink-soft);
  }

  .theme-on {
    position: absolute;
    top: 8px;
    right: 8px;
    display: grid;
    place-items: center;
    width: 20px;
    height: 20px;
    border-radius: 99px;
    background: var(--accent-fill);
    color: var(--accent-on);
  }
</style>
