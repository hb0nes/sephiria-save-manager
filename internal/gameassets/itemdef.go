package gameassets

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

// entityNameRe matches a MonoBehaviour GameObject name of the form
// "{entityID}_{Symbol}", e.g. "1112_SweepRange_Enhanced".
var entityNameRe = regexp.MustCompile(`^(\d+)_(\S+)$`)

// nameKeyRe matches the localization key an item definition's aName
// field must hold. Tablets carry a StoneTablet_ prefix and magic charms
// point at Skill_{nnnn}_Name; both already match this pattern.
var nameKeyRe = regexp.MustCompile(`^(Item|Skill)_[A-Za-z0-9_]+_Name$`)

// itemDef is one parsed item definition MonoBehaviour: enough to build a
// catalog entry and resolve its icon sprite.
type itemDef struct {
	ID         int32
	Symbol     string
	NameKey    string
	Categories []string
	Rarity     int32
	IconFile   int32
	IconPath   int64
}

// parseItemDef ports tools/itemextract/extract.py's parse_item_def
// verbatim in behaviour. Layout (verified against the installed game):
// GameObject PPtr (12), m_Enabled (4), m_Script PPtr (12), m_Name,
// activeType (4), id (4), aName key, aFlavorText key, categories (count
// + strings), cost (4), customCost (4), rarity (4), icon PPtr (4 + 8).
// A surprise anywhere returns ok=false rather than a wrong row.
func parseItemDef(data []byte, endian binary.ByteOrder) (itemDef, bool) {
	r := newReader(data, endian)
	r.pos = 28

	name, err := r.alignedString(10_000)
	if err != nil {
		return itemDef{}, false
	}
	m := entityNameRe.FindStringSubmatch(name)
	if m == nil {
		return itemDef{}, false
	}
	if err := r.skip(4); err != nil { // activeType
		return itemDef{}, false
	}
	id, err := r.i32()
	if err != nil {
		return itemDef{}, false
	}
	wantID, err := strconv.Atoi(m[1])
	if err != nil || int32(wantID) != id {
		return itemDef{}, false
	}
	nameKey, err := r.alignedString(10_000)
	if err != nil {
		return itemDef{}, false
	}
	if !nameKeyRe.MatchString(nameKey) {
		return itemDef{}, false
	}
	if _, err := r.alignedString(10_000); err != nil { // flavor text key
		return itemDef{}, false
	}
	ncat, err := r.i32()
	if err != nil || ncat < 0 || ncat > 32 {
		return itemDef{}, false
	}
	cats := make([]string, ncat)
	for i := range cats {
		c, err := r.alignedString(10_000)
		if err != nil {
			return itemDef{}, false
		}
		cats[i] = c
	}
	if err := r.skip(8); err != nil { // cost, customCost
		return itemDef{}, false
	}
	rarity, err := r.i32()
	if err != nil {
		return itemDef{}, false
	}
	iconFile, err := r.i32()
	if err != nil {
		return itemDef{}, false
	}
	iconPath, err := r.i64()
	if err != nil {
		return itemDef{}, false
	}

	return itemDef{
		ID:         id,
		Symbol:     m[2],
		NameKey:    nameKey,
		Categories: cats,
		Rarity:     rarity,
		IconFile:   iconFile,
		IconPath:   iconPath,
	}, true
}

// loadLocalization reads Sephiria_Data/StreamingAssets/Localization/en-US.json,
// a flat string->string map.
func loadLocalization(gameDataDir string) (map[string]string, error) {
	path := filepath.Join(gameDataDir, "StreamingAssets", "Localization", "en-US.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// weaponNameRe matches the localization keys weapon display names are
// stored under.
var weaponNameRe = regexp.MustCompile(`^Weapon_(\d+)_Name$`)

// loadWeaponNames extracts weapon id -> display name from the same
// localization file, replacing extract-weapons.mjs.
func loadWeaponNames(loc map[string]string) map[string]string {
	out := make(map[string]string)
	for k, v := range loc {
		if m := weaponNameRe.FindStringSubmatch(k); m != nil {
			out[m[1]] = v
		}
	}
	return out
}
