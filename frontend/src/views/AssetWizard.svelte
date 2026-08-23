<script lang="ts">
  // First-run wizard: welcome -> game folder + import (AssetImportFlow) ->
  // done. Skippable at every step; skipping is recorded so it never
  // reappears automatically (see stores.svelte.ts's boot()).
  import { api } from '../lib/api';
  import { dismissWizard } from '../lib/stores.svelte';
  import Icon from '../lib/Icon.svelte';
  import AssetImportFlow from './AssetImportFlow.svelte';

  let step = $state<'welcome' | 'import' | 'done'>('welcome');
  let result = $state<{ itemCount: number; gameVersion: string } | null>(null);

  async function skip() {
    try {
      await api.SkipAssetsWizard();
    } finally {
      dismissWizard();
    }
  }

  function onImported(itemCount: number, gameVersion: string) {
    result = { itemCount, gameVersion };
    step = 'done';
  }
</script>

<div class="wrap">
  <div class="panel card">
    {#if step === 'welcome'}
      <div class="mark"><Icon name="sparkles" size={30} strokeWidth={1.4} /></div>
      <h1 class="t-display">Import item names and icons</h1>
      <p class="t-body copy">
        Reads your installed copy of Sephiria once, read only, so the inventory editor can show
        real item names and icons instead of raw ids. Takes a few seconds and never touches the
        game itself.
      </p>
      <div class="row">
        <button class="btn btn-primary btn-lg" onclick={() => (step = 'import')}>
          <Icon name="folder" size={16} />
          Get started
        </button>
        <button class="btn btn-ghost" onclick={skip}>Skip for now</button>
      </div>
    {:else if step === 'import'}
      <div class="import-step">
        <h1 class="t-headline step-title">Where is Sephiria installed?</h1>
        <AssetImportFlow {onImported} />
        <button class="btn btn-ghost skip-link" onclick={skip}>Skip for now</button>
      </div>
    {:else if step === 'done' && result}
      <div class="mark good"><Icon name="check" size={30} strokeWidth={1.8} /></div>
      <h1 class="t-display">All set</h1>
      <p class="t-body copy">
        Imported {result.itemCount} items{result.gameVersion ? ` from game version ${result.gameVersion}` : ''}.
        Icons and names will show up wherever items appear.
      </p>
      <button class="btn btn-primary btn-lg" onclick={dismissWizard}>
        Continue to the app
      </button>
    {/if}
  </div>
</div>

<style>
  .wrap {
    flex: 1;
    display: grid;
    place-items: center;
    background: var(--page);
    padding: 24px;
  }

  .panel {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 14px;
    width: min(480px, 100%);
    padding: 40px 36px;
    text-align: center;
    box-shadow: var(--shadow-2);
  }

  .mark {
    display: grid;
    place-items: center;
    width: 68px;
    height: 68px;
    border-radius: 22px;
    background: var(--accent-wash);
    color: var(--accent);
  }

  .mark.good {
    background: var(--good-wash);
    color: var(--good);
  }

  .copy {
    color: var(--ink-soft);
    line-height: 1.7;
  }

  .row {
    display: flex;
    gap: 10px;
    margin-top: 8px;
  }

  .import-step {
    display: flex;
    flex-direction: column;
    gap: 14px;
    width: 100%;
    text-align: left;
  }

  .step-title {
    text-align: center;
  }

  .skip-link {
    align-self: center;
    margin-top: 2px;
  }
</style>
