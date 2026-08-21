<script lang="ts">
  import { fly } from 'svelte/transition';
  import { S } from '../lib/stores.svelte';
  import Icon from '../lib/Icon.svelte';

  const icons: Record<string, string> = {
    success: 'check',
    info: 'info',
    error: 'alert',
  };
</script>

<div class="stack" aria-live="polite">
  {#each S.toasts as t (t.id)}
    <div class="toast card {t.kind}" transition:fly={{ y: 12, duration: 240 }}>
      <span class="toast-icon"><Icon name={icons[t.kind]} size={14} /></span>
      <span class="msg">{t.message}</span>
      <button
        class="dismiss"
        aria-label="Dismiss"
        onclick={() => {
          const i = S.toasts.findIndex((x) => x.id === t.id);
          if (i >= 0) S.toasts.splice(i, 1);
        }}
      >
        <Icon name="x" size={12} />
      </button>
    </div>
  {/each}
</div>

<style>
  .stack {
    position: fixed;
    bottom: 18px;
    left: 50%;
    transform: translateX(-50%);
    z-index: 80;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 8px;
    pointer-events: none;
  }

  .toast {
    display: flex;
    align-items: center;
    gap: 10px;
    max-width: min(560px, calc(100vw - 40px));
    padding: 9px 12px;
    box-shadow: var(--shadow-2);
    pointer-events: auto;
  }

  .toast-icon {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 8px;
    flex-shrink: 0;
  }

  .toast.success .toast-icon {
    background: var(--good-wash);
    color: var(--good);
  }

  .toast.info .toast-icon {
    background: var(--accent-wash);
    color: var(--accent);
  }

  .toast.error .toast-icon {
    background: var(--danger-wash);
    color: var(--danger);
  }

  .msg {
    font-size: 13px;
    line-height: 1.45;
  }

  .dismiss {
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border-radius: 6px;
    color: var(--ink-faint);
    flex-shrink: 0;
  }

  .dismiss:hover {
    background: color-mix(in srgb, var(--card), var(--ink) 7%);
    color: var(--ink);
  }
</style>
