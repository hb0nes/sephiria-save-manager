// Turns staged inventory slot edits into EditorSave changes. Shared by the
// Inventory tab and the field editor so both produce an identical batch.
import type { ChangeVM } from './api';
import type { InvPending } from '../views/InventoryEditor.svelte';

// slotChanges writes the whole triplet for an occupied slot. Clearing sets
// only the entity to -1 and leaves the stale companions, which is what the
// game itself does when an item moves away from a slot.
export function slotChanges(p: InvPending): ChangeVM[] {
  const entityKey = `Player0Inventory${p.x},${p.y}_Entity`;
  if (p.entity === -1) {
    return [{ file: 'run', key: entityKey, value: '-1' }];
  }
  return [
    { file: 'run', key: entityKey, value: String(p.entity) },
    { file: 'run', key: `Player0Inventory${p.x},${p.y}_Quantity`, value: String(p.quantity) },
    { file: 'run', key: `Player0Inventory${p.x},${p.y}_InstanceID`, value: String(p.instanceId) },
  ];
}

// registryChanges appends freshly minted ids to IssuedItemInstanceID. Only
// used when the registry toggle is on; the default leaves it untouched,
// since real saves already hold items whose ids are missing from it.
export function registryChanges(
  pendingList: InvPending[],
  registryToggle: boolean,
  issuedCount: number | undefined,
): ChangeVM[] {
  if (!registryToggle || issuedCount === undefined) return [];
  const minted = pendingList.filter((p) => p.entity !== -1 && p.minted);
  if (minted.length === 0) return [];
  const out: ChangeVM[] = minted.map((p, i) => ({
    file: 'run',
    key: `IssuedItemInstanceID${issuedCount + i}`,
    value: String(p.instanceId),
  }));
  out.push({
    file: 'run',
    key: 'IssuedItemInstanceIDCount',
    value: String(issuedCount + minted.length),
  });
  return out;
}
