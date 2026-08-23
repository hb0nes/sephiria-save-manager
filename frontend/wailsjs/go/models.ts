export namespace main {
	
	export class SnapshotVM {
	    id: string;
	    slot: string;
	    takenAt: string;
	    takenUnix: number;
	    trigger: string;
	    label: string;
	    pinned: boolean;
	    inRun: boolean;
	    stage: string;
	    floor: number;
	    level: number;
	    hp: number;
	    mp: number;
	    gold: number;
	    playTime: string;
	    playTimeSec: number;
	    seed: number;
	    ordinal: number;
	    playerName: string;
	    gameVersion: string;
	    saveVersion: number;
	    multiplayer: boolean;
	    sizeBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new SnapshotVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.slot = source["slot"];
	        this.takenAt = source["takenAt"];
	        this.takenUnix = source["takenUnix"];
	        this.trigger = source["trigger"];
	        this.label = source["label"];
	        this.pinned = source["pinned"];
	        this.inRun = source["inRun"];
	        this.stage = source["stage"];
	        this.floor = source["floor"];
	        this.level = source["level"];
	        this.hp = source["hp"];
	        this.mp = source["mp"];
	        this.gold = source["gold"];
	        this.playTime = source["playTime"];
	        this.playTimeSec = source["playTimeSec"];
	        this.seed = source["seed"];
	        this.ordinal = source["ordinal"];
	        this.playerName = source["playerName"];
	        this.gameVersion = source["gameVersion"];
	        this.saveVersion = source["saveVersion"];
	        this.multiplayer = source["multiplayer"];
	        this.sizeBytes = source["sizeBytes"];
	    }
	}
	export class ActionResult {
	    status: string;
	    message: string;
	    snapshot?: SnapshotVM;
	
	    static createFrom(source: any = {}) {
	        return new ActionResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.message = source["message"];
	        this.snapshot = this.convertValues(source["snapshot"], SnapshotVM);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HotkeyVM {
	    action: string;
	    label: string;
	    binding: string;
	
	    static createFrom(source: any = {}) {
	        return new HotkeyVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.label = source["label"];
	        this.binding = source["binding"];
	    }
	}
	export class SlotVM {
	    name: string;
	    profileExists: boolean;
	    runExists: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SlotVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.profileExists = source["profileExists"];
	        this.runExists = source["runExists"];
	    }
	}
	export class AppState {
	    saveDir: string;
	    saveDirValid: boolean;
	    saveDirError: string;
	    slots: SlotVM[];
	    activeSlot: string;
	    gameRunning: boolean;
	    theme: string;
	    hotkeys: HotkeyVM[];
	    version: string;
	    maxSnapshots: number;
	    confirmOnRestore: boolean;
	    allowRestoreWhileGameRunning: boolean;
	    soundEnabled: boolean;
	    undoAvailable: boolean;
	    incompleteRestore: string;
	    wizardSkipped: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AppState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.saveDir = source["saveDir"];
	        this.saveDirValid = source["saveDirValid"];
	        this.saveDirError = source["saveDirError"];
	        this.slots = this.convertValues(source["slots"], SlotVM);
	        this.activeSlot = source["activeSlot"];
	        this.gameRunning = source["gameRunning"];
	        this.theme = source["theme"];
	        this.hotkeys = this.convertValues(source["hotkeys"], HotkeyVM);
	        this.version = source["version"];
	        this.maxSnapshots = source["maxSnapshots"];
	        this.confirmOnRestore = source["confirmOnRestore"];
	        this.allowRestoreWhileGameRunning = source["allowRestoreWhileGameRunning"];
	        this.soundEnabled = source["soundEnabled"];
	        this.undoAvailable = source["undoAvailable"];
	        this.incompleteRestore = source["incompleteRestore"];
	        this.wizardSkipped = source["wizardSkipped"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AssetsMeta {
	    gamePath: string;
	    gameVersion: string;
	    importedAt: string;
	    itemCount: number;
	
	    static createFrom(source: any = {}) {
	        return new AssetsMeta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.gamePath = source["gamePath"];
	        this.gameVersion = source["gameVersion"];
	        this.importedAt = source["importedAt"];
	        this.itemCount = source["itemCount"];
	    }
	}
	export class CatalogEntryVM {
	    name: string;
	    symbol: string;
	    rarity: number;
	    categories: string[];
	    flavor?: string;
	    icon: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CatalogEntryVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.symbol = source["symbol"];
	        this.rarity = source["rarity"];
	        this.categories = source["categories"];
	        this.flavor = source["flavor"];
	        this.icon = source["icon"];
	    }
	}
	export class AssetsVM {
	    imported: boolean;
	    items: Record<string, CatalogEntryVM>;
	    weapons: Record<string, string>;
	    meta: AssetsMeta;
	
	    static createFrom(source: any = {}) {
	        return new AssetsVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.imported = source["imported"];
	        this.items = this.convertValues(source["items"], CatalogEntryVM, true);
	        this.weapons = source["weapons"];
	        this.meta = this.convertValues(source["meta"], AssetsMeta);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BulkDeleteRequest {
	    ids: string[];
	    olderThanHours: number;
	    keepPinned: boolean;
	    all: boolean;
	
	    static createFrom(source: any = {}) {
	        return new BulkDeleteRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ids = source["ids"];
	        this.olderThanHours = source["olderThanHours"];
	        this.keepPinned = source["keepPinned"];
	        this.all = source["all"];
	    }
	}
	export class BulkDeleteVM {
	    count: number;
	    bytes: number;
	    keptPinned: number;
	    remaining: number;
	
	    static createFrom(source: any = {}) {
	        return new BulkDeleteVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.count = source["count"];
	        this.bytes = source["bytes"];
	        this.keptPinned = source["keptPinned"];
	        this.remaining = source["remaining"];
	    }
	}
	
	export class ChangeVM {
	    file: string;
	    key: string;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new ChangeVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file = source["file"];
	        this.key = source["key"];
	        this.value = source["value"];
	    }
	}
	export class InventoryCellVM {
	    x: number;
	    y: number;
	    exists: boolean;
	    entity: number;
	    quantity: number;
	    instanceId: number;
	    hasInstanceId: boolean;
	    level: number;
	
	    static createFrom(source: any = {}) {
	        return new InventoryCellVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x = source["x"];
	        this.y = source["y"];
	        this.exists = source["exists"];
	        this.entity = source["entity"];
	        this.quantity = source["quantity"];
	        this.instanceId = source["instanceId"];
	        this.hasInstanceId = source["hasInstanceId"];
	        this.level = source["level"];
	    }
	}
	export class InventoryGridVM {
	    width: number;
	    height: number;
	    cells: InventoryCellVM[];
	    items: number;
	    slots: number;
	
	    static createFrom(source: any = {}) {
	        return new InventoryGridVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.width = source["width"];
	        this.height = source["height"];
	        this.cells = this.convertValues(source["cells"], InventoryCellVM);
	        this.items = source["items"];
	        this.slots = source["slots"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DetailVM {
	    id: string;
	    slot: string;
	    seedHex: string;
	    exp: number;
	    rerollDice: number;
	    miracles: number;
	    sapphireInRun: number;
	    costume: string;
	    weaponId: number;
	    hasInventory: boolean;
	    inventory: InventoryGridVM;
	    itemCount: number;
	    stages: string[];
	    floorCount: number;
	    saveDate: string;
	    profileFieldCount: number;
	    runFieldCount: number;
	    sapphire: number;
	    deathCount: number;
	
	    static createFrom(source: any = {}) {
	        return new DetailVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.slot = source["slot"];
	        this.seedHex = source["seedHex"];
	        this.exp = source["exp"];
	        this.rerollDice = source["rerollDice"];
	        this.miracles = source["miracles"];
	        this.sapphireInRun = source["sapphireInRun"];
	        this.costume = source["costume"];
	        this.weaponId = source["weaponId"];
	        this.hasInventory = source["hasInventory"];
	        this.inventory = this.convertValues(source["inventory"], InventoryGridVM);
	        this.itemCount = source["itemCount"];
	        this.stages = source["stages"];
	        this.floorCount = source["floorCount"];
	        this.saveDate = source["saveDate"];
	        this.profileFieldCount = source["profileFieldCount"];
	        this.runFieldCount = source["runFieldCount"];
	        this.sapphire = source["sapphire"];
	        this.deathCount = source["deathCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DetectResultVM {
	    found: string;
	    candidates: string[];
	
	    static createFrom(source: any = {}) {
	        return new DetectResultVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.found = source["found"];
	        this.candidates = source["candidates"];
	    }
	}
	export class EditorFieldVM {
	    key: string;
	    label: string;
	    group: string;
	    control: string;
	    help: string;
	    min?: number;
	    max?: number;
	    enum: string[];
	    danger: boolean;
	    value: string;
	    type: string;
	    file: string;
	    present: boolean;
	
	    static createFrom(source: any = {}) {
	        return new EditorFieldVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.label = source["label"];
	        this.group = source["group"];
	        this.control = source["control"];
	        this.help = source["help"];
	        this.min = source["min"];
	        this.max = source["max"];
	        this.enum = source["enum"];
	        this.danger = source["danger"];
	        this.value = source["value"];
	        this.type = source["type"];
	        this.file = source["file"];
	        this.present = source["present"];
	    }
	}
	export class EditorGroupVM {
	    name: string;
	    fields: EditorFieldVM[];
	
	    static createFrom(source: any = {}) {
	        return new EditorGroupVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.fields = this.convertValues(source["fields"], EditorFieldVM);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class EditorVM {
	    slot: string;
	    inRun: boolean;
	    gameRunning: boolean;
	    saveVersionWarning: string;
	    multiplayer: boolean;
	    groups: EditorGroupVM[];
	    hasInventory: boolean;
	    inventory: InventoryGridVM;
	    issuedItemInstanceIdCount: number;
	
	    static createFrom(source: any = {}) {
	        return new EditorVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.slot = source["slot"];
	        this.inRun = source["inRun"];
	        this.gameRunning = source["gameRunning"];
	        this.saveVersionWarning = source["saveVersionWarning"];
	        this.multiplayer = source["multiplayer"];
	        this.groups = this.convertValues(source["groups"], EditorGroupVM);
	        this.hasInventory = source["hasInventory"];
	        this.inventory = this.convertValues(source["inventory"], InventoryGridVM);
	        this.issuedItemInstanceIdCount = source["issuedItemInstanceIdCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	
	export class LiveVM {
	    slot: string;
	    available: boolean;
	    problem: string;
	    inRun: boolean;
	    stage: string;
	    stages: string[];
	    floor: number;
	    level: number;
	    hp: number;
	    mp: number;
	    gold: number;
	    playTime: string;
	    seed: number;
	    ordinal: number;
	    playerName: string;
	    sapphire: number;
	    deathCount: number;
	    gameVersion: string;
	    saveVersion: number;
	    multiplayer: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LiveVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.slot = source["slot"];
	        this.available = source["available"];
	        this.problem = source["problem"];
	        this.inRun = source["inRun"];
	        this.stage = source["stage"];
	        this.stages = source["stages"];
	        this.floor = source["floor"];
	        this.level = source["level"];
	        this.hp = source["hp"];
	        this.mp = source["mp"];
	        this.gold = source["gold"];
	        this.playTime = source["playTime"];
	        this.seed = source["seed"];
	        this.ordinal = source["ordinal"];
	        this.playerName = source["playerName"];
	        this.sapphire = source["sapphire"];
	        this.deathCount = source["deathCount"];
	        this.gameVersion = source["gameVersion"];
	        this.saveVersion = source["saveVersion"];
	        this.multiplayer = source["multiplayer"];
	    }
	}
	export class RawFieldVM {
	    file: string;
	    key: string;
	    type: string;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new RawFieldVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file = source["file"];
	        this.key = source["key"];
	        this.type = source["type"];
	        this.value = source["value"];
	    }
	}
	export class RunGroupVM {
	    kind: string;
	    seed: number;
	    ordinal: number;
	    stages: string[];
	    snapshots: SnapshotVM[];
	
	    static createFrom(source: any = {}) {
	        return new RunGroupVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.seed = source["seed"];
	        this.ordinal = source["ordinal"];
	        this.stages = source["stages"];
	        this.snapshots = this.convertValues(source["snapshots"], SnapshotVM);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SlotLevelVM {
	    x: number;
	    y: number;
	    level: number;
	
	    static createFrom(source: any = {}) {
	        return new SlotLevelVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x = source["x"];
	        this.y = source["y"];
	        this.level = source["level"];
	    }
	}
	
	
	export class StatGrantRequest {
	    name: string;
	    value: number;
	
	    static createFrom(source: any = {}) {
	        return new StatGrantRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.value = source["value"];
	    }
	}
	export class StatGrantVM {
	    name: string;
	    label: string;
	    hint: string;
	
	    static createFrom(source: any = {}) {
	        return new StatGrantVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.label = source["label"];
	        this.hint = source["hint"];
	    }
	}
	export class TimelineVM {
	    slot: string;
	    runs: RunGroupVM[];
	    totalCount: number;
	    totalBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new TimelineVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.slot = source["slot"];
	        this.runs = this.convertValues(source["runs"], RunGroupVM);
	        this.totalCount = source["totalCount"];
	        this.totalBytes = source["totalBytes"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ValidateGameFolderVM {
	    valid: boolean;
	    gameVersion: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new ValidateGameFolderVM(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.valid = source["valid"];
	        this.gameVersion = source["gameVersion"];
	        this.error = source["error"];
	    }
	}

}

