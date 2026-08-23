// Item names and icons are imported at runtime into
// %LOCALAPPDATA%\SephiriaSaveManager\assets\ (see internal/gameassets and
// ImportAssets in import.go) rather than baked into the frontend at
// build time. This file is how the frontend reads what was imported;
// assetsFileHandler in main.go is how it fetches the icon PNGs.
package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"

	"github.com/b0nes/sephiria-save-manager/internal/config"
)

// assetsDir is the runtime-imported assets root, a sibling of
// config.Dir(). Empty if config.Dir() itself cannot be resolved.
func assetsDir() string {
	dir, err := config.Dir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "assets")
}

// assetsFileHandler serves icon PNGs (and, harmlessly, the catalog JSON
// files) from assetsDir() under the /assets/ URL prefix, so the frontend
// can use a plain <img src="/assets/items/1234.png"> instead of base64
// data URIs. It is the AssetServer's fallback Handler: the embedded
// frontend bundle never contains these files, so every /assets/ request
// falls through to here.
func assetsFileHandler() http.Handler {
	dir := assetsDir()
	if dir == "" {
		return http.NotFoundHandler()
	}
	return http.StripPrefix("/assets/", http.FileServer(http.Dir(dir)))
}

// CatalogEntryVM is one item's display data as the frontend consumes it,
// the runtime analogue of the old build-time generated/items.json rows.
type CatalogEntryVM struct {
	Name       string   `json:"name"`
	Symbol     string   `json:"symbol"`
	Rarity     int      `json:"rarity"`
	Categories []string `json:"categories"`
	Flavor     string   `json:"flavor,omitempty"`
	Icon       bool     `json:"icon"`
}

// AssetsMeta records what was last imported: where from, what game
// version, and when, so Settings can display it and later notice a game
// update. Written by ImportAssets alongside catalog.json.
type AssetsMeta struct {
	GamePath    string `json:"gamePath"`
	GameVersion string `json:"gameVersion"`
	ImportedAt  string `json:"importedAt"` // RFC3339
	ItemCount   int    `json:"itemCount"`
}

// AssetsVM is everything the frontend needs about imported assets.
// Imported is false, and Items/Weapons empty, whenever no catalog.json
// exists yet -- the ordinary pre-first-import state, not an error. Every
// view falls back gracefully in that case: entity ids instead of names,
// a placeholder glyph instead of an icon, an empty-catalog message in
// the item picker.
type AssetsVM struct {
	Imported bool                      `json:"imported"`
	Items    map[string]CatalogEntryVM `json:"items"`
	Weapons  map[string]string         `json:"weapons"`
	Meta     AssetsMeta                `json:"meta"`
}

// AssetsCatalog reads the currently-imported catalog, if any.
func (a *App) AssetsCatalog() AssetsVM {
	return loadAssetsVM(assetsDir())
}

// loadAssetsVM is AssetsCatalog's testable core: dir is a plain
// parameter so tests can point it at a t.TempDir() instead of the real
// %LOCALAPPDATA%. A missing or unparseable assets directory is never an
// error -- it is either "nothing imported yet" or a partially-imported
// state that re-import will fix -- so this always returns a usable,
// safe-to-render VM rather than propagating a read error.
func loadAssetsVM(dir string) AssetsVM {
	vm := AssetsVM{Items: map[string]CatalogEntryVM{}, Weapons: map[string]string{}}
	if dir == "" {
		return vm
	}

	catalogData, err := os.ReadFile(filepath.Join(dir, "catalog.json"))
	if err != nil {
		return vm
	}
	if err := json.Unmarshal(catalogData, &vm.Items); err != nil {
		return vm
	}
	vm.Imported = true

	if weaponsData, err := os.ReadFile(filepath.Join(dir, "weapons.json")); err == nil {
		_ = json.Unmarshal(weaponsData, &vm.Weapons)
	}
	if metaData, err := os.ReadFile(filepath.Join(dir, "meta.json")); err == nil {
		_ = json.Unmarshal(metaData, &vm.Meta)
	}
	return vm
}
