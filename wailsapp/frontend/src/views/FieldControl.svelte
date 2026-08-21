<script lang="ts">
  import type { EditorFieldVM } from '../lib/api';

  let {
    field,
    value,
    onchange,
  }: {
    field: EditorFieldVM;
    value: string;
    onchange: (v: string) => void;
  } = $props();

  let listId = $derived(`enum-${field.key}`);
</script>

{#if field.control === 'toggle'}
  <button
    class="switch"
    class:on={value === 'true'}
    role="switch"
    aria-checked={value === 'true'}
    aria-label={field.label}
    onclick={() => onchange(value === 'true' ? 'false' : 'true')}
  >
    <span class="knob"></span>
  </button>
{:else if field.control === 'slider'}
  <div class="slider-wrap">
    <input
      type="range"
      min={field.min ?? 0}
      max={field.max ?? 100}
      step="1"
      value={Number(value) || 0}
      oninput={(e) => onchange((e.target as HTMLInputElement).value)}
      aria-label={field.label}
    />
    <input
      class="field num"
      type="text"
      inputmode="numeric"
      {value}
      oninput={(e) => onchange((e.target as HTMLInputElement).value)}
      aria-label="{field.label} value"
    />
  </div>
{:else if field.control === 'enum'}
  <input
    class="field"
    list={listId}
    {value}
    oninput={(e) => onchange((e.target as HTMLInputElement).value)}
    aria-label={field.label}
  />
  <datalist id={listId}>
    {#each field.enum ?? [] as opt (opt)}
      <option value={opt}></option>
    {/each}
  </datalist>
{:else}
  <input
    class="field"
    class:num={field.control === 'number'}
    type="text"
    inputmode={field.control === 'number' ? 'decimal' : undefined}
    {value}
    oninput={(e) => onchange((e.target as HTMLInputElement).value)}
    aria-label={field.label}
  />
{/if}

<style>
  .switch {
    position: relative;
    width: 40px;
    height: 22px;
    border-radius: 99px;
    background: var(--line-strong);
    transition: background-color var(--dur-fast) var(--ease-out);
    flex-shrink: 0;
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

  .slider-wrap {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
  }

  input[type='range'] {
    flex: 1;
    accent-color: var(--accent-fill);
  }

  .num {
    width: 110px;
    font-variant-numeric: tabular-nums;
    text-align: right;
  }

  .field:not(.num) {
    width: 100%;
  }
</style>
