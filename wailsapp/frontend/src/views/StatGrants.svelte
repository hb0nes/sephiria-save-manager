<script lang="ts">
  // Stat grants use the same mechanism as inventory slots: one
  // NAME/VALUE row appended to the run's added-stats list, exactly as an
  // in-game pickup writes. Values are deltas, not totals, because that is
  // all the save records; the game sums them onto its own base.
  import type { StatGrantVM } from '../lib/api';
  import { api } from '../lib/api';
  import Icon from '../lib/Icon.svelte';

  let { drafts = $bindable({} as Record<string, number>) }: { drafts?: Record<string, number> } =
    $props();

  let stats = $state<StatGrantVM[]>([]);
  let open = $state(false);

  $effect(() => {
    void (async () => {
      try {
        stats = await api.GrantableStats();
      } catch {
        stats = [];
      }
    })();
  });

  let staged = $derived(Object.entries(drafts).filter(([, v]) => v !== 0));

  function set(name: string, raw: string) {
    const n = Number(raw);
    if (!Number.isFinite(n) || n === 0) delete drafts[name];
    else drafts[name] = Math.trunc(n);
  }
</script>

<div class="card stats-card">
  <button class="head" onclick={() => (open = !open)} aria-expanded={open}>
    <Icon name={open ? 'chevron-down' : 'chevron-right'} size={14} />
    <span class="t-headline">Stats</span>
    {#if staged.length > 0}
      <span class="chip chip-accent">{staged.length} staged</span>
    {/if}
    <span class="t-meta head-note">Grant a change to any of the game's common stats</span>
  </button>

  {#if open}
    <div class="grid">
      {#each stats as s (s.name)}
        <label class="row">
          <span class="t-label">
            {s.label}
            {#if s.hint}<span class="t-meta hint">{s.hint}</span>{/if}
          </span>
          <input
            class="field val"
            type="number"
            placeholder="0"
            value={drafts[s.name] ?? ''}
            oninput={(e) => set(s.name, e.currentTarget.value)}
          />
        </label>
      {/each}
    </div>
    <p class="t-meta note">
      Values are changes, not totals: the save only records grants and the game adds them to its
      own base. Negatives work, and the game produces them itself. Like a slot grant, a stat
      change lands as a new row and cannot be taken back except by granting the opposite.
    </p>
  {/if}
</div>

<style>
  .stats-card {
    padding: 10px 14px;
    margin-bottom: 12px;
  }

  .head {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    background: none;
    border: 0;
    padding: 2px 0;
    color: inherit;
    cursor: pointer;
    text-align: left;
    font: inherit;
  }

  .head-note {
    margin-left: auto;
  }

  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
    gap: 8px 18px;
    margin-top: 12px;
  }

  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
  }

  .hint {
    display: block;
  }

  .val {
    width: 84px;
    text-align: center;
    flex: none;
  }

  .note {
    margin: 12px 0 2px;
  }
</style>
