// Thin typed layer over the Wails bindings. In a plain browser (vite dev
// without the Go host) it falls back to the mock backend so the whole UI
// can be exercised and styled without registering hotkeys or touching
// saves.
import * as bound from '../../wailsjs/go/main/App';
import { EventsOn } from '../../wailsjs/runtime/runtime';
import type { main } from '../../wailsjs/go/models';
import { mockApi, mockEvents } from './mock';

export type AppState = main.AppState;
export type TimelineVM = main.TimelineVM;
export type RunGroupVM = main.RunGroupVM;
export type SnapshotVM = main.SnapshotVM;
export type LiveVM = main.LiveVM;
export type DetailVM = main.DetailVM;
export type ActionResult = main.ActionResult;
export type EditorVM = main.EditorVM;
export type EditorFieldVM = main.EditorFieldVM;
export type RawFieldVM = main.RawFieldVM;
export type ChangeVM = main.ChangeVM;
export type HotkeyVM = main.HotkeyVM;
export type InventoryGridVM = main.InventoryGridVM;
export type InventoryCellVM = main.InventoryCellVM;
export type AssetsVM = main.AssetsVM;
export type CatalogEntryVM = main.CatalogEntryVM;
export type StatGrantVM = main.StatGrantVM;
export type BulkDeleteRequest = main.BulkDeleteRequest;
export type BulkDeleteVM = main.BulkDeleteVM;
export type DetectResultVM = main.DetectResultVM;
export type ValidateGameFolderVM = main.ValidateGameFolderVM;

// Not a Go binding parameter/return type (it is only ever the payload
// of the "import-progress" event, which wails' generator does not scan
// for), so there is no main.ImportProgressVM to import -- this mirrors
// its JSON shape by hand.
export interface ImportProgressVM {
  stage: string;
  done: number;
  total: number;
}

export const hasBackend = typeof (window as any).go !== 'undefined';

type Api = typeof bound;

export const api: Api = hasBackend ? bound : (mockApi as unknown as Api);

// Returns an unsubscribe function. Most listeners live for the app's
// whole session and never call it (see stores.svelte.ts's boot()); a
// component that can mount and unmount repeatedly (e.g. AssetImportFlow)
// should call it on teardown so listeners do not accumulate.
export function onEvent(name: string, cb: (...data: any[]) => void): () => void {
  if (hasBackend) {
    return EventsOn(name, cb);
  }
  return mockEvents.on(name, cb);
}
