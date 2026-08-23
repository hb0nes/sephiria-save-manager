<script lang="ts">
  import { S, applyTheme, type View } from '../lib/stores.svelte';
  import { api } from '../lib/api';
  import Icon from '../lib/Icon.svelte';

  const themes = ['forest', 'sand', 'walnut', 'sapphire', 'porcelain'];

  let themeOpen = $state(false);

  const navItems: Array<{ id: View; label: string; icon: string }> = [
    { id: 'timeline', label: 'Timeline', icon: 'history' },
    { id: 'inventory', label: 'Inventory', icon: 'grid' },
    { id: 'editor', label: 'Editor', icon: 'sliders' },
    { id: 'settings', label: 'Settings', icon: 'keyboard' },
  ];

  async function pickSlot(name: string) {
    if (name === S.state?.activeSlot) return;
    S.state = await api.SetActiveSlot(name);
    const [tl, live] = await Promise.all([api.Timeline(), api.Live()]);
    S.timeline = tl;
    S.live = live;
    S.expandedId = '';
  }

  function pickTheme(t: string) {
    applyTheme(t);
    themeOpen = false;
  }
</script>

<svelte:window
  onclick={(e) => {
    if (themeOpen && !(e.target as HTMLElement).closest('.theme-wrap')) themeOpen = false;
  }}
/>

<header>
  {#if (S.state?.slots.length ?? 0) > 1}
    <div class="seg" role="tablist" aria-label="Save slot">
      {#each S.state?.slots ?? [] as slot (slot.name)}
        <button
          class="seg-btn"
          class:active={slot.name === S.state?.activeSlot}
          role="tab"
          aria-selected={slot.name === S.state?.activeSlot}
          onclick={() => pickSlot(slot.name)}
        >
          {slot.name.replace('SLOT', 'Slot ')}
        </button>
      {/each}
    </div>
  {:else}
    <span class="t-label solo-slot">{S.state?.activeSlot.replace('SLOT', 'Slot ')}</span>
  {/if}

  {#if S.state?.gameRunning}
    <span class="chip chip-warn game-chip" title="Restores are blocked while the game can overwrite them.">
      <span class="dot pulsing"></span>
      Sephiria is running
    </span>
  {:else}
    <span class="chip chip-neutral game-chip">
      <span class="dot"></span>
      Game closed
    </span>
  {/if}

  <div class="spacer"></div>

  <nav aria-label="Views">
    {#each navItems as item (item.id)}
      <button
        class="nav-btn"
        class:active={S.view === item.id}
        aria-current={S.view === item.id ? 'page' : undefined}
        onclick={() => (S.view = item.id)}
      >
        <Icon name={item.icon} size={15} />
        {item.label}
      </button>
    {/each}
  </nav>

  <div class="theme-wrap">
    <button
      class="nav-btn"
      title="Theme"
      aria-label="Theme"
      aria-expanded={themeOpen}
      onclick={() => (themeOpen = !themeOpen)}
    >
      <Icon name="palette" size={15} />
    </button>
    {#if themeOpen}
      <div class="theme-pop card">
        {#each themes as t (t)}
          <button class="theme-row" class:active={S.state?.theme === t} onclick={() => pickTheme(t)}>
            <!-- data-theme scopes that theme's own tokens to the swatch -->
            <span class="swatch" data-theme={t}>
              <span class="sw-page"></span>
              <span class="sw-accent"></span>
            </span>
            <span class="theme-name">{t}</span>
            {#if S.state?.theme === t}
              <span class="theme-check"><Icon name="check" size={13} /></span>
            {/if}
          </button>
        {/each}
      </div>
    {/if}
  </div>
</header>

<style>
  header {
    flex: 0 0 54px;
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 0 18px;
    border-bottom: 1px solid var(--line);
    background: var(--page);
  }

  .seg {
    display: flex;
    padding: 3px;
    gap: 2px;
    background: color-mix(in srgb, var(--card), var(--ink) 4%);
    border: 1px solid var(--line);
    border-radius: 10px;
  }

  .seg-btn {
    padding: 4px 13px;
    border-radius: 7px;
    font-size: 13px;
    font-weight: 550;
    color: var(--ink-soft);
    transition: background-color var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out);
  }

  .seg-btn:hover {
    color: var(--ink);
  }

  .seg-btn.active {
    background: var(--card);
    color: var(--ink);
    box-shadow: var(--shadow-1);
  }

  .solo-slot {
    color: var(--ink-soft);
  }

  .game-chip .dot {
    width: 7px;
    height: 7px;
    border-radius: 99px;
    background: currentColor;
    opacity: 0.75;
  }

  .pulsing {
    animation: pulse 2s var(--ease-in-out) infinite;
  }

  @keyframes pulse {
    0%,
    100% {
      opacity: 0.9;
    }
    50% {
      opacity: 0.3;
    }
  }

  .spacer {
    flex: 1;
  }

  nav {
    display: flex;
    gap: 4px;
  }

  .nav-btn {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    padding: 7px 13px;
    border-radius: 9px;
    font-size: 13px;
    font-weight: 550;
    color: var(--ink-soft);
    transition: background-color var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out);
  }

  .nav-btn:hover {
    background: color-mix(in srgb, var(--page), var(--ink) 6%);
    color: var(--ink);
  }

  .nav-btn.active {
    background: var(--accent-wash);
    color: var(--accent);
  }

  .theme-wrap {
    position: relative;
  }

  .theme-pop {
    position: absolute;
    top: calc(100% + 8px);
    right: 0;
    z-index: 40;
    min-width: 180px;
    padding: 6px;
    box-shadow: var(--shadow-2);
    animation: pop-in var(--dur) var(--ease-out);
  }

  @keyframes pop-in {
    from {
      opacity: 0;
      transform: translateY(-6px) scale(0.98);
    }
  }

  .theme-row {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    padding: 8px 10px;
    border-radius: 8px;
    font-size: 13px;
    text-transform: capitalize;
    color: var(--ink);
    transition: background-color var(--dur-fast) var(--ease-out);
  }

  .theme-row:hover {
    background: color-mix(in srgb, var(--card), var(--ink) 6%);
  }

  .theme-row.active {
    background: var(--accent-wash);
  }

  .swatch {
    display: inline-flex;
    border-radius: 6px;
    overflow: hidden;
    border: 1px solid var(--line-strong);
  }

  .sw-page {
    width: 12px;
    height: 18px;
    background: var(--page);
  }

  .sw-accent {
    width: 12px;
    height: 18px;
    background: var(--accent);
  }

  .theme-name {
    flex: 1;
    text-align: left;
  }

  .theme-check {
    color: var(--accent);
    display: grid;
    place-items: center;
  }
</style>
