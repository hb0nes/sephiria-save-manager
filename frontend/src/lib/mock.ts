// Browser-only mock backend: realistic fixture data so `npm run dev`
// shows the full interface with no Go host. Never bundled into behavior
// when the real bindings exist (see api.ts).

const now = Date.now();
const min = 60_000;

let idCounter = 100;
const snap = (over: Record<string, unknown>) => ({
  id: `2026-08-20T21-0${idCounter--}`,
  slot: 'SLOT1',
  takenAt: new Date(now).toISOString(),
  takenUnix: now,
  trigger: 'hotkey',
  label: '',
  pinned: false,
  inRun: true,
  stage: 'Moleland',
  floor: 46,
  level: 11,
  hp: 21.8,
  mp: 75,
  gold: 97642,
  playTime: '25m',
  playTimeSec: 1542,
  seed: -211524131,
  ordinal: 30,
  playerName: 'Kuthoer',
  gameVersion: '1.0.29',
  saveVersion: 2,
  multiplayer: false,
  sizeBytes: 104200,
  ...over,
});

const state = {
  saveDir: 'C:\\Users\\you\\Documents\\Saved Games\\Sephiria',
  saveDirValid: true,
  saveDirError: '',
  slots: [
    { name: 'SLOT1', profileExists: true, runExists: true },
    { name: 'SLOT2', profileExists: true, runExists: false },
  ],
  activeSlot: 'SLOT1',
  gameRunning: false,
  theme: document.documentElement.dataset.theme ?? 'forest',
  hotkeys: [
    { action: 'snapshot', label: 'Snapshot', binding: 'Ctrl+F5' },
    { action: 'restore_latest', label: 'Restore latest', binding: 'Ctrl+F9' },
    { action: 'undo', label: 'Undo restore', binding: 'Ctrl+F10' },
    { action: 'show', label: 'Show window', binding: 'Ctrl+F11' },
  ],
  version: '2.0.0',
  maxSnapshots: 50,
  confirmOnRestore: true,
  allowRestoreWhileGameRunning: true,
  soundEnabled: true,
  undoAvailable: true,
  incompleteRestore: '',
  wizardSkipped: false,
};

const timeline = {
  slot: 'SLOT1',
  totalCount: 9,
  totalBytes: 940_000,
  runs: [
    {
      kind: 'run',
      seed: -211524131,
      ordinal: 30,
      stages: ['Rabbittown_Chapter3', 'TrainingSchool', 'Moleland'],
      snapshots: [
        snap({ takenUnix: now - 3 * min, takenAt: new Date(now - 3 * min).toISOString(), label: 'before boss' }),
        snap({ takenUnix: now - 9 * min, takenAt: new Date(now - 9 * min).toISOString(), floor: 42, hp: 30.5, playTime: '21m' }),
        snap({ takenUnix: now - 18 * min, takenAt: new Date(now - 18 * min).toISOString(), floor: 35, level: 9, hp: 41, gold: 61230, playTime: '14m', trigger: 'manual', pinned: true }),
      ],
    },
    {
      kind: 'town',
      seed: 0,
      ordinal: 0,
      stages: [],
      snapshots: [
        snap({ takenUnix: now - 50 * min, takenAt: new Date(now - 50 * min).toISOString(), inRun: false, stage: '', floor: 0, level: 0, hp: 0, mp: 0, gold: 0, playTime: '', trigger: 'manual' }),
      ],
    },
    {
      kind: 'run',
      seed: 987654321,
      ordinal: 29,
      stages: ['Rabbittown_Chapter3', 'Cavern'],
      snapshots: [
        snap({ takenUnix: now - 26 * 60 * min, takenAt: new Date(now - 26 * 60 * min).toISOString(), stage: 'Cavern', floor: 21, level: 7, hp: 12.2, gold: 20110, playTime: '11m', seed: 987654321, ordinal: 29, trigger: 'pre-restore' }),
        snap({ takenUnix: now - 27 * 60 * min, takenAt: new Date(now - 27 * 60 * min).toISOString(), stage: 'Cavern', floor: 19, level: 6, hp: 33.0, gold: 18000, playTime: '9m', seed: 987654321, ordinal: 29 }),
      ],
    },
  ],
};

const live = {
  slot: 'SLOT1',
  available: true,
  problem: '',
  inRun: true,
  stage: 'Moleland',
  stages: ['Rabbittown_Chapter3', 'TrainingSchool', 'Moleland'],
  floor: 46,
  level: 11,
  hp: 21.8,
  mp: 75,
  gold: 97642,
  playTime: '25m',
  seed: -211524131,
  ordinal: 30,
  playerName: 'Kuthoer',
  sapphire: 235,
  deathCount: 35,
  gameVersion: '1.0.29',
  saveVersion: 2,
  multiplayer: false,
};

// Mirrors main.InventoryGridVM: bounds derived from whichever cells are
// defined, `null` for a real empty slot, undefined (past a row's own
// length) for a coordinate the save never defines at all, the same
// partial-row shape the save format notes documents for the real fixture's y=6.
type MockCellDef = { entity: number; quantity?: number } | null;

function buildMockGrid(rows: MockCellDef[][]) {
  const height = rows.length;
  const width = Math.max(...rows.map((r) => r.length));
  const cells: Array<{
    x: number;
    y: number;
    exists: boolean;
    entity: number;
    quantity: number;
    instanceId: number;
    hasInstanceId: boolean;
  }> = [];
  let items = 0;
  let instanceSeq = 500_000_000;
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const def = rows[y][x];
      if (def === undefined) {
        cells.push({ x, y, exists: false, entity: -1, quantity: 0, instanceId: 0, hasInstanceId: false });
      } else if (def === null) {
        cells.push({ x, y, exists: true, entity: -1, quantity: 0, instanceId: 0, hasInstanceId: false });
      } else {
        items++;
        cells.push({
          x,
          y,
          exists: true,
          entity: def.entity,
          quantity: def.quantity ?? 1,
          instanceId: instanceSeq++,
          hasInstanceId: true,
        });
      }
    }
  }
  return { width, height, items, cells };
}

const inventoryGrid = buildMockGrid([
  [{ entity: 2058 }, { entity: 1032 }, { entity: 1151 }, null, null, null],
  [{ entity: 1009 }, { entity: 2053 }, null, null, null, null],
  [{ entity: 1304 }, null, null, { entity: 1289 }, null, null],
  [null, null, { entity: 2027 }, null, null, null],
  [{ entity: 1067 }, { entity: 1185 }, null, null, { entity: 1213 }, null],
  [null, null, null, null, null, { entity: 3002, quantity: 3 }],
  [null, null], // row y=6: only two real slots, matching the verified fixture shape
]);

const detail = {
  id: '',
  slot: 'SLOT1',
  seedHex: 'F36465DD',
  exp: 18786,
  rerollDice: 9986,
  miracles: 1,
  sapphireInRun: 1,
  costume: 'Fox',
  weaponId: 1123,
  hasInventory: true,
  inventory: inventoryGrid,
  itemCount: inventoryGrid.items,
  stages: ['Rabbittown_Chapter3', 'TrainingSchool', 'Moleland'],
  floorCount: 46,
  saveDate: '2026-08-20 21:23:26',
  profileFieldCount: 2220,
  runFieldCount: 504,
  sapphire: 235,
  deathCount: 35,
};

const editor = {
  slot: 'SLOT1',
  inRun: true,
  gameRunning: false,
  saveVersionWarning: '',
  multiplayer: false,
  hasInventory: true,
  inventory: inventoryGrid,
  issuedItemInstanceIdCount: 136,
  groups: [
    {
      name: 'Current run',
      fields: [
        { key: 'Player0Money', label: 'Gold', group: 'Current run', control: 'number', help: 'Carried gold for the active run.', min: 0, max: null, enum: [], danger: false, value: '97642', type: 'int', file: 'run', present: true },
        { key: 'Player0HP', label: 'Health', group: 'Current run', control: 'number', help: 'Current hit points.', min: 0, max: null, enum: [], danger: false, value: '21.7510757', type: 'float', file: 'run', present: true },
        { key: 'Player0Level', label: 'Level', group: 'Current run', control: 'number', help: '', min: 1, max: null, enum: [], danger: false, value: '11', type: 'int', file: 'run', present: true },
        { key: 'Player0RerollDice', label: 'Reroll dice', group: 'Current run', control: 'number', help: '', min: 0, max: null, enum: [], danger: false, value: '9986', type: 'int', file: 'run', present: true },
        { key: 'Seed', label: 'Run seed', group: 'Current run', control: 'number', help: 'Changing the seed mid-run can desynchronise floors.', min: null, max: null, enum: [], danger: true, value: '-211524131', type: 'int', file: 'run', present: true },
      ],
    },
    {
      name: 'Profile',
      fields: [
        { key: 'Sapphire', label: 'Sapphire', group: 'Profile', control: 'number', help: 'Meta currency.', min: 0, max: null, enum: [], danger: false, value: '235', type: 'int', file: 'profile', present: true },
        { key: 'PlayerCostume', label: 'Costume', group: 'Profile', control: 'enum', help: '', min: null, max: null, enum: ['Seren', 'Fox', 'Turtle'], danger: false, value: 'Seren', type: 'string', file: 'profile', present: true },
      ],
    },
  ],
};

// A small hand-written catalog covering the entity/weapon ids the mock
// fixtures above reference, standing in for a real runtime import.
const assets = {
  imported: true,
  items: {
    '2058': { name: 'Restorative Potion', symbol: 'Potion_Heal', rarity: 0, categories: ['CONSUMABLE'], icon: false },
    '1032': { name: 'Faded Shield Crest', symbol: 'ShieldCrest_Faded', rarity: 1, categories: ['STURDY'], icon: false },
    '1151': { name: "Nebbiolo's Stubbornness", symbol: 'Wine_Nebbiolo', rarity: 2, categories: [], icon: false },
    '1009': { name: 'Apple Juice', symbol: 'Juice_Apple', rarity: 0, categories: ['CONSUMABLE'], icon: false },
    '2053': { name: 'Large Blue Potion', symbol: 'Potion_Blue_Large', rarity: 1, categories: ['CONSUMABLE'], icon: false },
    '1304': { name: 'Rusty Tsuba', symbol: 'Tsuba_Rusty', rarity: 1, categories: [], icon: false },
    '1289': { name: "Master's Tsuba", symbol: 'Tsuba_Master', rarity: 3, categories: [], icon: false },
    '2027': { name: 'Small Blue Potion', symbol: 'Potion_Blue_Small', rarity: 0, categories: ['CONSUMABLE'], icon: false },
    '1067': { name: 'Focus Potion', symbol: 'Potion_Focus', rarity: 1, categories: ['CONSUMABLE'], icon: false },
    '1185': { name: "Duelist's Epaulette", symbol: 'Epaulette_Duelist', rarity: 2, categories: [], icon: false },
    '1213': { name: 'Dull Resonance Stone', symbol: 'ResonanceStone_Dull', rarity: 1, categories: [], icon: false },
    '3002': { name: 'Absolute Ring', symbol: 'SweepRange_Enhanced', rarity: 3, categories: ['STURDY'], icon: false },
    '3018': { name: 'Oath of the Vampire Lord', symbol: 'Oath_VampireLord', rarity: 4, categories: [], icon: false },
    '1088': { name: 'BlankCheck', symbol: 'BlankCheck', rarity: 2, categories: [], icon: false },
  } as Record<string, { name: string; symbol: string; rarity: number; categories: string[]; icon: boolean }>,
  weapons: { '1123': 'Red Snake Crush' } as Record<string, string>,
  meta: { gamePath: 'C:\\...\\Sephiria', gameVersion: '6000.3.21f1', importedAt: new Date(now).toISOString(), itemCount: 477 },
};

const listeners = new Map<string, Array<(...data: any[]) => void>>();

export const mockEvents = {
  on(name: string, cb: (...data: any[]) => void): () => void {
    const arr = listeners.get(name) ?? [];
    arr.push(cb);
    listeners.set(name, arr);
    return () => {
      const cur = listeners.get(name);
      if (!cur) return;
      const i = cur.indexOf(cb);
      if (i >= 0) cur.splice(i, 1);
    };
  },
  emit(name: string, ...data: any[]) {
    for (const cb of listeners.get(name) ?? []) cb(...data);
  },
};

const ok = (message: string, snapshot?: unknown) =>
  Promise.resolve({ status: 'ok', message, snapshot });

const mockGamePath = 'C:\\Program Files (x86)\\Steam\\steamapps\\common\\Sephiria';

// mockMatch mirrors internal/snapshot's DeleteSelection so the browser-only
// build previews and deletes the same set the Go store would.
function mockMatch(req: any) {
  const ids: string[] = [];
  let bytes = 0;
  let keptPinned = 0;
  const cutoff = req.olderThanHours > 0 ? Date.now() - req.olderThanHours * 3_600_000 : 0;
  for (const g of timeline.runs) {
    for (const s of g.snapshots as any[]) {
      if (req.ids?.length > 0 && !req.ids.includes(s.id)) continue;
      if (cutoff > 0 && s.takenUnix >= cutoff) continue;
      if (s.pinned && req.keepPinned) {
        keptPinned++;
        continue;
      }
      ids.push(s.id);
      bytes += s.sizeBytes ?? 0;
    }
  }
  return { ids, bytes, keptPinned };
}

export const mockApi = {
  State: () => Promise.resolve(structuredClone(state)),
  AssetsCatalog: () => Promise.resolve(structuredClone(assets)),
  DetectGameFolder: () => Promise.resolve({ found: mockGamePath, candidates: [mockGamePath] }),
  ValidateGameFolder: (path: string) =>
    Promise.resolve(
      /sephiria/i.test(path)
        ? { valid: true, gameVersion: '6000.3.21f1', error: '' }
        : { valid: false, gameVersion: '', error: `"${path}" does not look like a Sephiria install.` },
    ),
  ImportAssets: async (path: string) => {
    const steps: Array<{ stage: string; done: number; total: number }> = [
      { stage: 'scanning', done: 0, total: 0 },
      { stage: 'parsing catalog', done: 477, total: 477 },
      { stage: 'decoding icons', done: 160, total: 477 },
      { stage: 'decoding icons', done: 477, total: 477 },
      { stage: 'finishing', done: 0, total: 0 },
    ];
    for (const s of steps) {
      await new Promise((r) => setTimeout(r, 150));
      mockEvents.emit('import-progress', s);
    }
    assets.imported = true;
    assets.meta = { gamePath: path, gameVersion: '6000.3.21f1', importedAt: new Date().toISOString(), itemCount: 477 };
    return Promise.resolve();
  },
  BrowseGameFolder: () => Promise.resolve(mockGamePath),
  SkipAssetsWizard: () => {
    state.wizardSkipped = true;
    return Promise.resolve();
  },
  Timeline: () => Promise.resolve(structuredClone(timeline)),
  Live: () => Promise.resolve(structuredClone(live)),
  Detail: (id: string) => Promise.resolve({ ...structuredClone(detail), id }),
  GameRunning: () => Promise.resolve(state.gameRunning),
  Take: (label: string) => {
    const s = snap({ label, trigger: 'manual', takenUnix: Date.now(), takenAt: new Date().toISOString() });
    (timeline.runs[0].snapshots as unknown[]).unshift(s);
    timeline.totalCount++;
    mockEvents.emit('changed', 'SLOT1');
    return ok(`Snapshot ${timeline.totalCount} - Moleland, floor 46, 21:47:04`, s);
  },
  Restore: (id: string) => {
    state.undoAvailable = true;
    mockEvents.emit('changed', 'SLOT1');
    return ok('Restored 21:38:12 - Moleland, floor 42, level 11. Undo available.');
  },
  RestoreLatest: () => ok('Restored 21:44:01 - Moleland, floor 46, level 11. Undo available.'),
  Undo: () => ok('Restore undone - back to Moleland, floor 46, level 11.'),
  RecoverIncomplete: () => ok('Restored.'),
  PreviewBulkDelete: (req: any) => {
    const hit = mockMatch(req);
    return Promise.resolve({
      count: hit.ids.length,
      bytes: hit.bytes,
      keptPinned: hit.keptPinned,
      remaining: timeline.totalCount - hit.ids.length,
    });
  },
  BulkDelete: (req: any) => {
    const hit = mockMatch(req);
    for (const g of timeline.runs) {
      for (let i = g.snapshots.length - 1; i >= 0; i--) {
        if (hit.ids.includes((g.snapshots[i] as any).id)) g.snapshots.splice(i, 1);
      }
    }
    timeline.runs = timeline.runs.filter((g) => g.snapshots.length > 0) as typeof timeline.runs;
    timeline.totalCount -= hit.ids.length;
    timeline.totalBytes = Math.max(0, timeline.totalBytes - hit.bytes);
    mockEvents.emit('changed', 'SLOT1');
    return Promise.resolve({
      count: hit.ids.length,
      bytes: hit.bytes,
      keptPinned: hit.keptPinned,
      remaining: timeline.totalCount,
    });
  },
  DeleteSnapshot: (id: string) => {
    for (const g of timeline.runs) {
      const idx = g.snapshots.findIndex((s: any) => s.id === id);
      if (idx >= 0) g.snapshots.splice(idx, 1);
    }
    timeline.runs = timeline.runs.filter((g) => g.snapshots.length > 0) as typeof timeline.runs;
    timeline.totalCount--;
    mockEvents.emit('changed', 'SLOT1');
    return Promise.resolve();
  },
  SetPinned: (id: string, pinned: boolean) => {
    for (const g of timeline.runs)
      for (const s of g.snapshots as any[]) if (s.id === id) s.pinned = pinned;
    mockEvents.emit('changed', 'SLOT1');
    return Promise.resolve();
  },
  SetLabel: (id: string, label: string) => {
    for (const g of timeline.runs)
      for (const s of g.snapshots as any[]) if (s.id === id) s.label = label;
    mockEvents.emit('changed', 'SLOT1');
    return Promise.resolve();
  },
  SetActiveSlot: (slot: string) => {
    state.activeSlot = slot;
    return Promise.resolve(structuredClone(state));
  },
  SetTheme: (t: string) => {
    state.theme = t;
    return Promise.resolve();
  },
  SetSound: () => Promise.resolve(),
  SetMaxSnapshots: () => Promise.resolve(),
  SetConfirmOnRestore: (v: boolean) => {
    state.confirmOnRestore = v;
    return Promise.resolve();
  },
  SetAllowForce: (v: boolean) => {
    state.allowRestoreWhileGameRunning = v;
    return Promise.resolve();
  },
  Rebind: (action: string, binding: string) => {
    const h = state.hotkeys.find((x) => x.action === action);
    if (h) h.binding = binding;
    return Promise.resolve({ action, label: h?.label ?? '', binding });
  },
  ChooseSaveDir: () => Promise.resolve(structuredClone(state)),
  ResetSaveDir: () => Promise.resolve(structuredClone(state)),
  SnapshotUsage: () => Promise.resolve({ count: timeline.totalCount, bytes: timeline.totalBytes }),
  EditorLoad: () => Promise.resolve(structuredClone(editor)),
  EditorRaw: () =>
    Promise.resolve([
      { file: 'run', key: 'RunStarted', type: 'bool', value: 'true' },
      { file: 'run', key: 'Seed', type: 'int', value: '-211524131' },
      { file: 'run', key: 'Player0Money', type: 'int', value: '97642' },
      { file: 'profile', key: 'PlayerName', type: 'string', value: 'Kuthoer' },
      { file: 'profile', key: 'Sapphire', type: 'int', value: '235' },
    ]),
  EditorSave: (changes: unknown[]) =>
    ok(`${(changes as []).length} changes saved. The previous state was snapshotted first.`),
  OpenSnapshotsFolder: () => Promise.resolve(),
  OpenLogFolder: () => Promise.resolve(),
  HideWindow: () => Promise.resolve(),
  MinimiseWindow: () => Promise.resolve(),
  ToggleMaximise: () => Promise.resolve(),
  Quit: () => Promise.resolve(),
};
