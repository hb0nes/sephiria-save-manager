package gameassets

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// gameFiles are the eight serialized files item definitions and icon
// sprites live in, scanned in this fixed order (mirrors
// tools/itemextract/extract.py).
var gameFiles = []string{
	"globalgamemanagers.assets", "sharedassets0.assets", "sharedassets1.assets",
	"sharedassets2.assets", "resources.assets", "level0", "level1", "level2",
}

// CatalogEntry is one item's display data, the runtime analogue of a row
// in the old build-time items.json.
type CatalogEntry struct {
	Name       string   `json:"name"`
	Symbol     string   `json:"symbol"`
	Rarity     int      `json:"rarity"`
	Categories []string `json:"categories"`
	Icon       bool     `json:"icon"`
}

// Catalog is everything an import produces: item display data and
// weapon display names, keyed by their string entity id.
type Catalog struct {
	Items   map[string]CatalogEntry `json:"items"`
	Weapons map[string]string       `json:"weapons"`
}

// scannedItem is one resolved item definition together with the file it
// was found in, so icon resolution can follow its PPtr without
// re-scanning for MonoBehaviours.
type scannedItem struct {
	def      itemDef
	fileName string
}

// loadGameFiles reads and parses every file in gameFiles from gameDataDir
// (Sephiria_Data). A missing or unparseable file fails the whole scan --
// unlike a single bad item definition, a missing container file means the
// import cannot be trusted at all.
func loadGameFiles(gameDataDir string) (map[string]*SerializedFile, error) {
	out := make(map[string]*SerializedFile, len(gameFiles))
	for _, name := range gameFiles {
		raw, err := os.ReadFile(filepath.Join(gameDataDir, name))
		if err != nil {
			return nil, fmt.Errorf("gameassets: reading %s: %w", name, err)
		}
		sf, err := ParseSerializedFile(raw)
		if err != nil {
			return nil, fmt.Errorf("gameassets: parsing %s: %w", name, err)
		}
		out[name] = sf
	}
	return out, nil
}

// scanItemDefs walks every MonoBehaviour in every file (in gameFiles
// order, then ascending path id within a file for determinism -- Go map
// iteration order is randomized, unlike Python's insertion-ordered
// dicts) and keeps the first definition seen for each item id.
func scanItemDefs(files map[string]*SerializedFile) []scannedItem {
	var out []scannedItem
	seen := make(map[int32]bool)
	for _, name := range gameFiles {
		sf := files[name]
		ids := make([]int64, 0, len(sf.Objects))
		for id, obj := range sf.Objects {
			if obj.ClassID == classMonoBehaviour {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			def, ok := parseItemDef(sf.ObjectData(sf.Objects[id]), sf.Endian)
			if !ok || seen[def.ID] {
				continue
			}
			seen[def.ID] = true
			out = append(out, scannedItem{def: def, fileName: name})
		}
	}
	return out
}

// BuildCatalog scans gameDataDir (a Sephiria_Data folder) for item
// definitions and weapon names. Icon decoding is not performed here; see
// ResolveIcons, which fills in each entry's Icon flag and writes PNGs.
func BuildCatalog(gameDataDir string) (*Catalog, error) {
	files, err := loadGameFiles(gameDataDir)
	if err != nil {
		return nil, err
	}
	loc, err := loadLocalization(gameDataDir)
	if err != nil {
		return nil, fmt.Errorf("gameassets: reading localization: %w", err)
	}

	items := scanItemDefs(files)
	entries := make(map[string]CatalogEntry, len(items))
	for _, si := range items {
		name := loc[si.def.NameKey]
		if name == "" {
			name = strings.ReplaceAll(si.def.Symbol, "_", " ")
		}
		entries[strconv.Itoa(int(si.def.ID))] = CatalogEntry{
			Name:       name,
			Symbol:     si.def.Symbol,
			Rarity:     int(si.def.Rarity),
			Categories: si.def.Categories,
		}
	}

	return &Catalog{Items: entries, Weapons: loadWeaponNames(loc)}, nil
}
