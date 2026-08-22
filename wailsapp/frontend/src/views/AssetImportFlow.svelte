<script lang="ts">
  // Shared core of the asset import flow: detect/browse/validate a game
  // folder, then run the import with live progress. Used by both
  // AssetWizard.svelte (first run) and Settings.svelte's Assets section
  // (import/re-import) -- one implementation, not two.
  import { api, onEvent } from '../lib/api';
  import type { ImportProgressVM } from '../lib/api';
  import { refreshAssets } from '../lib/stores.svelte';
  import Icon from '../lib/Icon.svelte';

  let {
    onImported,
  }: {
    onImported?: (itemCount: number, gameVersion: string) => void;
  } = $props();

  let path = $state('');
  let candidates = $state<string[]>([]);
  let detecting = $state(true);
  let validating = $state(false);
  let validation = $state<{ valid: boolean; gameVersion: string; error: string } | null>(null);

  let importing = $state(false);
  let progress = $state<ImportProgressVM | null>(null);
  let importError = $state('');
  let importedCount = $state(0);

  async function validate(candidate: string) {
    if (!candidate) {
      validation = null;
      return;
    }
    validating = true;
    try {
      validation = await api.ValidateGameFolder(candidate);
    } finally {
      validating = false;
    }
  }

  async function detect() {
    detecting = true;
    try {
      const res = await api.DetectGameFolder();
      candidates = res.candidates;
      const pick = res.found || res.candidates[0] || '';
      if (pick) {
        path = pick;
        await validate(pick);
      }
    } finally {
      detecting = false;
    }
  }

  async function browse() {
    const chosen = await api.BrowseGameFolder(path);
    if (!chosen) return; // cancelled
    path = chosen;
    await validate(chosen);
  }

  $effect(() => {
    const off = onEvent('import-progress', (p: ImportProgressVM) => {
      progress = p;
    });
    return off;
  });

  async function runImport() {
    importing = true;
    importError = '';
    progress = { stage: 'scanning', done: 0, total: 0 };
    try {
      await api.ImportAssets(path);
      await refreshAssets();
      importedCount = Object.keys((await api.AssetsCatalog()).items).length;
      onImported?.(importedCount, validation?.gameVersion ?? '');
    } catch (e) {
      importError = String(e).replace(/^Error: /, '');
    } finally {
      importing = false;
    }
  }

  $effect(() => {
    void detect();
  });

  // A rough, monotonic progress fraction across the pipeline's fixed
  // stage order; "decoding icons" additionally tracks the live count
  // within its own share of the bar.
  function fraction(p: ImportProgressVM): number {
    switch (p.stage) {
      case 'scanning':
        return 0.05;
      case 'parsing catalog':
        return 0.2;
      case 'decoding icons':
        return 0.25 + 0.7 * (p.total > 0 ? p.done / p.total : 0);
      case 'finishing':
        return 0.97;
      default:
        return 0;
    }
  }

  function stageLabel(p: ImportProgressVM): string {
    switch (p.stage) {
      case 'scanning':
        return 'Scanning game files…';
      case 'parsing catalog':
        return 'Reading item names…';
      case 'decoding icons':
        return p.total > 0 ? `Decoding icons… ${p.done}/${p.total}` : 'Decoding icons…';
      case 'finishing':
        return 'Finishing up…';
      default:
        return p.stage;
    }
  }
</script>

<div class="flow">
  {#if importing || progress}
    <div class="stage-block">
      <div class="progress-track">
        <div class="progress-fill" style="width:{(progress ? fraction(progress) : 0) * 100}%"></div>
      </div>
      <span class="t-meta">{progress ? stageLabel(progress) : 'Starting…'}</span>
    </div>
  {:else}
    <div class="folder-block">
      <span class="t-label">Game folder</span>
      {#if detecting}
        <p class="t-meta">Looking for an installed copy of Sephiria…</p>
      {:else if path}
        <p class="t-mono path">{path}</p>
        {#if validating}
          <p class="t-meta">Checking…</p>
        {:else if validation?.valid}
          <p class="t-meta ok">
            <Icon name="check" size={12} /> Found Sephiria {validation.gameVersion}
          </p>
        {:else if validation}
          <p class="t-meta err">{validation.error}</p>
        {/if}
      {:else}
        <p class="t-meta err">Could not find an installed copy of Sephiria automatically.</p>
      {/if}
      <div class="row">
        <button class="btn btn-secondary" onclick={browse}>
          <Icon name="folder" size={14} />
          Browse…
        </button>
        <button class="btn btn-ghost" onclick={detect} disabled={detecting}>Detect again</button>
      </div>
      {#if candidates.length > 1}
        <p class="t-meta other-candidates">
          Also found: {candidates.filter((c) => c !== path).join(', ')}
        </p>
      {/if}
    </div>

    {#if importError}
      <p class="t-meta err import-err"><Icon name="alert" size={12} /> {importError}</p>
    {/if}

    <button class="btn btn-primary btn-lg" disabled={!validation?.valid} onclick={runImport}>
      <Icon name="sparkles" size={16} />
      Import item names and icons
    </button>
  {/if}
</div>

<style>
  .flow {
    display: flex;
    flex-direction: column;
    gap: 14px;
    width: 100%;
  }

  .folder-block {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .path {
    font-size: 11.5px;
    color: var(--ink);
    overflow-wrap: break-word;
  }

  .ok {
    color: var(--good);
  }

  .err {
    color: var(--danger);
  }

  .row {
    display: flex;
    gap: 8px;
    margin-top: 4px;
  }

  .other-candidates {
    margin-top: 2px;
  }

  .import-err {
    display: flex;
    align-items: flex-start;
    gap: 6px;
  }

  .stage-block {
    display: flex;
    flex-direction: column;
    gap: 8px;
    align-items: center;
  }

  .progress-track {
    width: 100%;
    height: 8px;
    border-radius: 99px;
    background: color-mix(in srgb, var(--card), var(--ink) 8%);
    overflow: hidden;
  }

  .progress-fill {
    height: 100%;
    border-radius: 99px;
    background: var(--accent-fill);
    transition: width var(--dur) var(--ease-out);
  }
</style>
