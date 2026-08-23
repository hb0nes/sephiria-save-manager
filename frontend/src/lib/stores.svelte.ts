// Central app state (Svelte 5 runes) and the action flows every view
// shares: refresh, snapshot, the restore pipeline with its confirmation
// and game-running interlock, and toasts.
import {
  api,
  hasBackend,
  onEvent,
  type ActionResult,
  type AppState,
  type AssetsVM,
  type LiveVM,
  type SnapshotVM,
  type TimelineVM,
  type BulkDeleteRequest,
  type BulkDeleteVM,
} from './api';
import { formatBytes } from './format';

export type View = 'timeline' | 'inventory' | 'editor' | 'settings';

export interface Toast {
  id: number;
  kind: 'success' | 'info' | 'error';
  message: string;
}

// A pending restore-shaped action awaiting confirmation. Restoring while
// Sephiria is running is the ordinary path (the frontend notes: quit to the
// main menu, restore, load the save from the menu, all while the process
// keeps running), so there is no separate "waiting for the game to close"
// phase any more.
export interface PendingRestore {
  kind: 'restore' | 'restoreLatest' | 'undo' | 'recover';
  snapshot: SnapshotVM | null; // null for latest/undo/recover
}

export const S = $state({
  booted: false,
  saveChangedTick: 0,
  view: 'timeline' as View,
  state: null as AppState | null,
  live: null as LiveVM | null,
  timeline: null as TimelineVM | null,
  assets: null as AssetsVM | null,
  // Decided once at boot (see boot()) and only ever cleared by the user
  // finishing or skipping the wizard -- not re-derived from S.assets on
  // every render, so a completed import does not yank the wizard's own
  // "done" screen out from under the user mid-flow.
  showWizard: false,
  toasts: [] as Toast[],
  pendingRestore: null as PendingRestore | null,
  // Snapshot ids driving one-shot animations.
  arrivedId: '',
  restoredId: '',
  restoredFlash: 0, // increments on every successful restore-type action
  dedupePulseId: '',
  expandedId: '',
  // Bulk delete: selection mode and the ids ticked in it.
  selectMode: false,
  selectedIds: [] as string[],
  pendingBulkDelete: null as PendingBulkDelete | null,
});

let toastSeq = 1;

export function toast(kind: Toast['kind'], message: string, ms = kind === 'error' ? 8000 : 4500) {
  const t: Toast = { id: toastSeq++, kind, message };
  S.toasts.push(t);
  setTimeout(() => {
    const i = S.toasts.findIndex((x) => x.id === t.id);
    if (i >= 0) S.toasts.splice(i, 1);
  }, ms);
}

export async function refreshState() {
  S.state = await api.State();
  applyTheme(S.state.theme, false);
}

export async function refreshData() {
  const [tl, live] = await Promise.all([api.Timeline(), api.Live()]);
  S.timeline = tl;
  S.live = live;
}

// refreshAssets reloads the imported item/weapon catalog, e.g. after a
// wizard or Settings (re)import completes.
export async function refreshAssets() {
  S.assets = await api.AssetsCatalog();
}

// itemName resolves an inventory entity id to a display name, falling
// back to the raw id when no catalog is imported or the id is unknown --
// every view must degrade the same way here.
export function itemName(entity: number): string {
  if (entity === -1) return 'Empty';
  return S.assets?.items[String(entity)]?.name ?? `Entity ${entity}`;
}

// itemHasIcon reports whether entity has an imported icon PNG to show.
export function itemHasIcon(entity: number): boolean {
  return S.assets?.items[String(entity)]?.icon ?? false;
}

// weaponName resolves a weapon id to its display name, falling back to a
// bare id badge when no catalog is imported or the id is unknown.
export function weaponName(weaponId: number): string | null {
  return S.assets?.weapons[String(weaponId)] ?? null;
}

// dismissWizard hides the first-run wizard for the rest of this
// session, whether it finished or was skipped.
export function dismissWizard() {
  S.showWizard = false;
}

export async function boot() {
  await refreshState();
  await refreshData();
  await refreshAssets();
  S.showWizard = !S.assets?.imported && !S.state?.wizardSkipped;
  S.booted = true;

  onEvent("changed", () => {
    void refreshData();
    void refreshState();
    S.saveChangedTick++;
  });
  onEvent('game', (running: boolean) => {
    if (S.state) S.state.gameRunning = running;
  });
  onEvent('hotkey', (payload: { kind: string; result: ActionResult }) => {
    const { kind, result } = payload;
    if (result.status === 'ok') {
      toast('success', result.message);
      if (kind === 'snapshot' && result.snapshot) S.arrivedId = result.snapshot.id;
      if (kind !== 'snapshot') S.restoredFlash++;
    } else if (result.status === 'unchanged') {
      toast('info', result.message);
      if (result.snapshot) S.dedupePulseId = result.snapshot.id;
    } else {
      toast('error', result.message);
    }
  });

  // The Now panel tracks the game's own autosaves while visible.
  setInterval(() => {
    if (!document.hidden && S.view === 'timeline') void refreshData();
  }, 5000);
}

export function applyTheme(theme: string, persist = true) {
  document.documentElement.dataset.theme = theme;
  try {
    localStorage.setItem('ssm-theme', theme);
  } catch {
    // Storage can be unavailable; the backend copy still persists.
  }
  if (persist) void api.SetTheme(theme);
  if (S.state) S.state.theme = theme;
}

export const newestSnapshotId = () => {
  for (const g of S.timeline?.runs ?? []) {
    for (const s of g.snapshots) return s.id;
  }
  return '';
};

// --- snapshot ---

export async function takeSnapshot(label = '') {
  const res = await api.Take(label);
  if (res.status === 'ok') {
    toast('success', res.message);
    if (res.snapshot) S.arrivedId = res.snapshot.id;
  } else if (res.status === 'unchanged') {
    toast('info', res.message);
    if (res.snapshot) S.dedupePulseId = res.snapshot.id;
  } else {
    toast('error', res.message);
  }
}

// --- the restore pipeline ---
// requestX -> (confirm modal if configured) -> execute. Restoring while
// Sephiria runs is the ordinary path: force always follows
// allowRestoreWhileGameRunning (on by default), so there is no modal wait
// and no refusal in the common case.

export function requestRestore(snapshot: SnapshotVM) {
  if (S.state?.confirmOnRestore) {
    S.pendingRestore = { kind: 'restore', snapshot };
  } else {
    void executePending({ kind: 'restore', snapshot });
  }
}

export function requestRestoreLatest() {
  if (S.state?.confirmOnRestore) {
    S.pendingRestore = { kind: 'restoreLatest', snapshot: null };
  } else {
    void executePending({ kind: 'restoreLatest', snapshot: null });
  }
}

export function requestUndo() {
  // Undo is already the safety net; it never asks twice.
  void executePending({ kind: 'undo', snapshot: null });
}

export function requestRecover() {
  void executePending({ kind: 'recover', snapshot: null });
}

export function confirmPending() {
  const p = S.pendingRestore;
  if (!p) return;
  void executePending(p);
}

export function cancelPending() {
  S.pendingRestore = null;
}

export async function executePending(p: PendingRestore) {
  // The game only overwrites files at its next autosave, which cannot
  // happen from the main menu; force follows the persisted setting rather
  // than asking again in the moment.
  const force = S.state?.allowRestoreWhileGameRunning ?? false;
  let res: ActionResult;
  switch (p.kind) {
    case 'restore':
      res = await api.Restore(p.snapshot!.id, force);
      break;
    case 'restoreLatest':
      res = await api.RestoreLatest(force);
      break;
    case 'undo':
      res = await api.Undo(force);
      break;
    case 'recover':
      res = await api.RecoverIncomplete(force);
      break;
  }

  S.pendingRestore = null;
  if (res.status === 'ok') {
    S.restoredFlash++;
    S.restoredId = res.snapshot?.id ?? '';
    toast('success', res.message);
    await refreshData();
    await refreshState();
  } else {
    toast('error', res.message);
  }
}

// --- bulk delete ---

// A bulk delete the user has asked for and been shown a preview of, but
// has not yet confirmed. The request is carried verbatim into the commit
// so what was counted is exactly what gets deleted.
export interface PendingBulkDelete {
  request: BulkDeleteRequest;
  preview: BulkDeleteVM;
  // Plain-language summary of the rule, e.g. "older than 7 days".
  scope: string;
}

export function toggleSelectMode() {
  S.selectMode = !S.selectMode;
  if (!S.selectMode) S.selectedIds = [];
  else S.expandedId = '';
}

export function toggleSelected(id: string) {
  S.selectedIds = S.selectedIds.includes(id)
    ? S.selectedIds.filter((x) => x !== id)
    : [...S.selectedIds, id];
}

export function isSelected(id: string): boolean {
  return S.selectedIds.includes(id);
}

export function clearSelection() {
  S.selectedIds = [];
}

// selectAllVisible selects every snapshot currently on screen, so the
// timeline's own filter doubles as the selector for a bulk delete.
export function selectAllVisible(ids: string[]) {
  const missing = ids.filter((id) => !S.selectedIds.includes(id));
  S.selectedIds = missing.length === 0 ? [] : [...S.selectedIds, ...missing];
}

// requestBulkDelete previews the request and, if it matches anything,
// opens the confirmation. A request that matches nothing says so and
// stops there rather than showing an empty dialog.
export async function requestBulkDelete(request: BulkDeleteRequest, scope: string) {
  try {
    const preview = await api.PreviewBulkDelete(request as any);
    if (preview.count === 0) {
      toast(
        'info',
        preview.keptPinned > 0
          ? `Nothing to delete ${scope}. ${preview.keptPinned} pinned ${preview.keptPinned === 1 ? 'snapshot is' : 'snapshots are'} being kept.`
          : `No snapshots ${scope}.`,
      );
      return;
    }
    S.pendingBulkDelete = { request, preview, scope };
  } catch (e) {
    toast('error', String(e));
  }
}

export function cancelBulkDelete() {
  S.pendingBulkDelete = null;
}

export async function confirmBulkDelete() {
  const p = S.pendingBulkDelete;
  if (!p) return;
  S.pendingBulkDelete = null;
  try {
    const res = await api.BulkDelete(p.request as any);
    S.selectedIds = [];
    S.selectMode = false;
    S.expandedId = '';
    const n = res.count;
    let msg = `Deleted ${n} ${n === 1 ? 'snapshot' : 'snapshots'}, freeing ${formatBytes(res.bytes)}.`;
    if (res.keptPinned > 0) {
      msg += ` ${res.keptPinned} pinned ${res.keptPinned === 1 ? 'snapshot was' : 'snapshots were'} kept.`;
    }
    toast('success', msg);
    await refreshData();
    await refreshState();
  } catch (e) {
    toast('error', String(e));
    await refreshData();
  }
}

export { hasBackend };
