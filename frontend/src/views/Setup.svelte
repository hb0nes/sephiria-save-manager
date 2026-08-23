<script lang="ts">
  import { S, toast } from '../lib/stores.svelte';
  import { api } from '../lib/api';
  import Icon from '../lib/Icon.svelte';

  let busy = $state(false);

  async function choose() {
    busy = true;
    try {
      S.state = await api.ChooseSaveDir();
      if (S.state.saveDirValid) {
        const [tl, live] = await Promise.all([api.Timeline(), api.Live()]);
        S.timeline = tl;
        S.live = live;
      }
    } catch (e) {
      toast('error', String(e));
    } finally {
      busy = false;
    }
  }

  async function retry() {
    busy = true;
    try {
      S.state = await api.ResetSaveDir();
      if (S.state.saveDirValid) {
        const [tl, live] = await Promise.all([api.Timeline(), api.Live()]);
        S.timeline = tl;
        S.live = live;
      }
    } finally {
      busy = false;
    }
  }
</script>

<div class="wrap">
  <div class="panel card">
    <div class="mark"><Icon name="folder" size={30} strokeWidth={1.4} /></div>
    <h1 class="t-display">Where does Sephiria keep its saves?</h1>
    <p class="t-body copy">
      The usual home is <span class="t-mono">Documents\Saved Games\Sephiria</span>, holding
      <span class="t-mono">SLOT1.sav</span> and friends. It was not found automatically.
    </p>
    {#if S.state?.saveDirError}
      <p class="t-meta err">{S.state.saveDirError}</p>
    {/if}
    <div class="row">
      <button class="btn btn-primary btn-lg" onclick={choose} disabled={busy}>
        <Icon name="folder" size={16} />
        Choose the save folder
      </button>
      <button class="btn btn-ghost" onclick={retry} disabled={busy}>Detect again</button>
    </div>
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
    max-width: 480px;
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

  .copy {
    color: var(--ink-soft);
    line-height: 1.7;
  }

  .err {
    color: var(--danger);
  }

  .row {
    display: flex;
    gap: 10px;
    margin-top: 8px;
  }
</style>
