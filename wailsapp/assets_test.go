package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAssetsVMEmptyDir(t *testing.T) {
	vm := loadAssetsVM(t.TempDir())
	if vm.Imported {
		t.Fatalf("Imported = true for an empty directory")
	}
	if len(vm.Items) != 0 || len(vm.Weapons) != 0 {
		t.Fatalf("expected empty maps, got items=%v weapons=%v", vm.Items, vm.Weapons)
	}
}

func TestLoadAssetsVMMissingDir(t *testing.T) {
	vm := loadAssetsVM(filepath.Join(t.TempDir(), "does-not-exist"))
	if vm.Imported {
		t.Fatalf("Imported = true for a nonexistent directory")
	}
}

func TestLoadAssetsVMBlankDirArg(t *testing.T) {
	vm := loadAssetsVM("")
	if vm.Imported || vm.Items == nil || vm.Weapons == nil {
		t.Fatalf("loadAssetsVM(\"\") = %+v, want a safe empty VM", vm)
	}
}

// TestLoadAssetsVMHandPopulated mirrors the gate for phase 0: a
// directory populated the way the old Python extractor's output would
// be copied in by hand -- just catalog.json and weapons.json, no
// meta.json -- must load cleanly with Meta left at its zero value.
func TestLoadAssetsVMHandPopulated(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "catalog.json", `{"1112":{"name":"Absolute Ring","symbol":"SweepRange_Enhanced","rarity":3,"categories":["STURDY"],"icon":true}}`)
	writeFile(t, dir, "weapons.json", `{"1123":"Red Snake Crush"}`)

	vm := loadAssetsVM(dir)
	if !vm.Imported {
		t.Fatalf("Imported = false for a populated directory")
	}
	entry, ok := vm.Items["1112"]
	if !ok || entry.Name != "Absolute Ring" || !entry.Icon {
		t.Errorf("Items[1112] = %+v, ok=%v", entry, ok)
	}
	if vm.Weapons["1123"] != "Red Snake Crush" {
		t.Errorf("Weapons[1123] = %q", vm.Weapons["1123"])
	}
	if vm.Meta != (AssetsMeta{}) {
		t.Errorf("Meta = %+v, want the zero value (no meta.json was written)", vm.Meta)
	}
}

func TestLoadAssetsVMFullImport(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "catalog.json", `{"0":{"name":"Restorative Potion","symbol":"Potion","rarity":0,"categories":[],"icon":false}}`)
	writeFile(t, dir, "weapons.json", `{}`)
	writeFile(t, dir, "meta.json", `{"gamePath":"C:\\Games\\Sephiria","gameVersion":"6000.3.21f1","importedAt":"2026-08-22T00:00:00Z","itemCount":477}`)

	vm := loadAssetsVM(dir)
	if !vm.Imported {
		t.Fatalf("Imported = false")
	}
	if vm.Meta.GameVersion != "6000.3.21f1" || vm.Meta.ItemCount != 477 {
		t.Errorf("Meta = %+v", vm.Meta)
	}
}

// TestLoadAssetsVMCorruptCatalog covers a half-written or hand-edited
// catalog.json: it must not crash and must report not-imported, exactly
// like the missing-file case.
func TestLoadAssetsVMCorruptCatalog(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "catalog.json", `{not valid json`)

	vm := loadAssetsVM(dir)
	if vm.Imported {
		t.Fatalf("Imported = true for corrupt JSON")
	}
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("writing %s: %v", name, err)
	}
}
