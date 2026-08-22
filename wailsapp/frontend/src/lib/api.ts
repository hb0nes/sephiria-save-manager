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

export function onEvent(name: string, cb: (...data: any[]) => void): void {
  if (hasBackend) {
    EventsOn(name, cb);
  } else {
    mockEvents.on(name, cb);
  }
}
