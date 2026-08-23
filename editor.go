// Editor bindings: the curated catalog over the live save pair, the raw
// field list, and the guarded save path (interlock, pre-edit snapshot,
// atomic pair write, verify).
package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
	"github.com/b0nes/sephiria-save-manager/internal/schema"
	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
)

// EditorFieldVM is one curated field with its current live value.
type EditorFieldVM struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Group   string   `json:"group"`
	Control string   `json:"control"` // "number"|"text"|"toggle"|"enum"|"slider"
	Help    string   `json:"help"`
	Min     *float64 `json:"min"`
	Max     *float64 `json:"max"`
	Enum    []string `json:"enum"`
	Danger  bool     `json:"danger"`
	Value   string   `json:"value"`
	Type    string   `json:"type"` // declared xsi type, e.g. "int"
	File    string   `json:"file"` // "profile" | "run"
	Present bool     `json:"present"`
}

// EditorGroupVM is one curated section.
type EditorGroupVM struct {
	Name   string          `json:"name"`
	Fields []EditorFieldVM `json:"fields"`
}

// EditorVM is the whole editor state for the active slot's live pair.
type EditorVM struct {
	Slot               string          `json:"slot"`
	InRun              bool            `json:"inRun"`
	GameRunning        bool            `json:"gameRunning"`
	SaveVersionWarning string          `json:"saveVersionWarning"`
	Multiplayer        bool            `json:"multiplayer"`
	Groups             []EditorGroupVM `json:"groups"`

	// Inventory backs the experimental inventory editor.
	HasInventory              bool            `json:"hasInventory"`
	Inventory                 InventoryGridVM `json:"inventory"`
	IssuedItemInstanceIDCount int             `json:"issuedItemInstanceIdCount"`
}

// RawFieldVM is one row of the raw (uncurated) field list.
type RawFieldVM struct {
	File  string `json:"file"`
	Key   string `json:"key"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

// ChangeVM is one pending edit the frontend submits.
type ChangeVM struct {
	File  string `json:"file"`
	Key   string `json:"key"`
	Value string `json:"value"`
}

// EditorLoad reads the active slot's live pair and builds the curated view.
func (a *App) EditorLoad() (EditorVM, error) {
	saveDir, slot := a.target()
	if saveDir == "" || slot == "" {
		return EditorVM{}, fmt.Errorf("no save folder selected")
	}
	profileDoc, runDoc, err := a.loadLivePair(saveDir, slot)
	if err != nil {
		return EditorVM{}, err
	}

	vm := EditorVM{Slot: slot}
	vm.InRun = hasTrueField(runDoc, "RunStarted")
	vm.GameRunning = a.GameRunning()
	if sv := intField(profileDoc, "SaveVersion"); sv != builtForSaveVersion {
		vm.SaveVersionWarning = copyWrongSaveVersion(sv)
	}
	vm.Multiplayer = intField(runDoc, "SavedPlayerCount") > 1
	if grid, ok := buildInventoryGrid(runDoc); ok {
		vm.Inventory = grid
		vm.HasInventory = true
	}
	vm.IssuedItemInstanceIDCount = intField(runDoc, "IssuedItemInstanceIDCount")

	byGroup := map[string][]EditorFieldVM{}
	for _, spec := range schema.Catalog() {
		f := EditorFieldVM{
			Key:     spec.Key,
			Label:   spec.Label,
			Group:   spec.Group,
			Control: spec.Control.String(),
			Help:    spec.Help,
			Min:     spec.Min,
			Max:     spec.Max,
			Enum:    spec.Enum,
			Danger:  spec.Danger,
		}
		if fld, ok := runDoc.Get(spec.Key); ok {
			f.File, f.Value, f.Type, f.Present = "run", fld.Value, fld.Type.String(), true
		} else if fld, ok := profileDoc.Get(spec.Key); ok {
			f.File, f.Value, f.Type, f.Present = "profile", fld.Value, fld.Type.String(), true
		} else {
			f.File = "profile"
			if spec.Group == "Current run" {
				f.File = "run"
			}
		}
		byGroup[spec.Group] = append(byGroup[spec.Group], f)
	}
	for _, g := range schema.Groups() {
		if fields := byGroup[g]; len(fields) > 0 {
			vm.Groups = append(vm.Groups, EditorGroupVM{Name: g, Fields: fields})
		}
	}
	return vm, nil
}

// EditorRaw returns every field of both live files for the raw list.
func (a *App) EditorRaw() ([]RawFieldVM, error) {
	saveDir, slot := a.target()
	if saveDir == "" || slot == "" {
		return nil, fmt.Errorf("no save folder selected")
	}
	profileDoc, runDoc, err := a.loadLivePair(saveDir, slot)
	if err != nil {
		return nil, err
	}
	out := make([]RawFieldVM, 0, len(profileDoc.Fields)+len(runDoc.Fields))
	for _, f := range runDoc.Fields {
		out = append(out, RawFieldVM{File: "run", Key: f.Key, Type: f.Type.String(), Value: f.Value})
	}
	for _, f := range profileDoc.Fields {
		out = append(out, RawFieldVM{File: "profile", Key: f.Key, Type: f.Type.String(), Value: f.Value})
	}
	return out, nil
}

// EditorSave validates and applies changes to the live pair: interlock,
// pre-edit snapshot, atomic pair write, then read-back verification.
// Editing while the game runs is refused outright; the game would
// overwrite the result at its next autosave.
func (a *App) EditorSave(changes []ChangeVM) ActionResult {
	saveDir, slot := a.target()
	if saveDir == "" || slot == "" {
		return ActionResult{Status: "error", Message: "No save folder selected."}
	}
	if len(changes) == 0 {
		return ActionResult{Status: "unchanged", Message: "No changes to save."}
	}

	// Editing while the game runs is allowed on purpose: the workflow is
	// quit to the main menu, edit, then load the save from the menu, which
	// avoids the autosave overwrite. The UI cautions rather than refusing.

	profileDoc, runDoc, err := a.loadLivePair(saveDir, slot)
	if err != nil {
		return ActionResult{Status: "error", Message: friendlyError(err)}
	}

	for _, ch := range changes {
		if spec, ok := schema.Lookup(ch.Key); ok {
			if err := spec.Validate(ch.Value); err != nil {
				return ActionResult{Status: "error", Message: err.Error()}
			}
		}
		doc := profileDoc
		if ch.File == "run" {
			doc = runDoc
		}
		if err := setField(doc, ch.Key, ch.Value); err != nil {
			return ActionResult{Status: "error", Message: err.Error()}
		}
	}

	preEditMeta, err := a.store.Take(saveDir, slot, snapshot.TriggerPreEdit, "")
	if err != nil && !errors.Is(err, snapshot.ErrNoChange) {
		return ActionResult{Status: "error", Message: fmt.Sprintf("could not preserve the current state first: %v", err)}
	}

	key := a.cfg.Key()
	profileRaw, err := savefile.Encrypt(profileDoc.Render(), key)
	if err != nil {
		return ActionResult{Status: "error", Message: fmt.Sprintf("encoding %s.sav: %v", slot, err)}
	}
	runRaw, err := savefile.Encrypt(runDoc.Render(), key)
	if err != nil {
		return ActionResult{Status: "error", Message: fmt.Sprintf("encoding %sTMP.sav: %v", slot, err)}
	}

	if err := a.store.WritePair(saveDir, slot, profileRaw, runRaw, preEditMeta); err != nil {
		a.logger.Log("edit-save", slot, metaID(preEditMeta), "failed", err)
		return ActionResult{Status: "error", Message: fmt.Sprintf("saving %s: %v", slot, err)}
	}

	if err := verifyApplied(saveDir, slot, key, changes); err != nil {
		a.logger.Log("edit-save", slot, metaID(preEditMeta), "failed", err)
		return ActionResult{Status: "error", Message: fmt.Sprintf("save verification failed: %v", err)}
	}

	a.logger.Log("edit-save", slot, metaID(preEditMeta), "ok", nil)
	a.emitChanged(slot)
	n := len(changes)
	noun := "changes"
	if n == 1 {
		noun = "change"
	}
	return ActionResult{Status: "ok", Message: fmt.Sprintf("%d %s saved. The previous state was snapshotted first.", n, noun)}
}

func (a *App) loadLivePair(saveDir, slot string) (profileDoc, runDoc *savefile.Document, err error) {
	key := a.cfg.Key()
	profileDoc, err = savefile.Load(filepath.Join(saveDir, slot+".sav"), key)
	if err != nil {
		return nil, nil, fmt.Errorf("reading %s.sav: %w", slot, err)
	}
	runDoc, err = savefile.Load(filepath.Join(saveDir, slot+"TMP.sav"), key)
	if err != nil {
		return nil, nil, fmt.Errorf("reading %sTMP.sav: %w", slot, err)
	}
	return profileDoc, runDoc, nil
}

// verifyApplied re-reads the pair and confirms every change landed.
func verifyApplied(saveDir, slot string, key []byte, changes []ChangeVM) error {
	profileDoc, err := savefile.Load(filepath.Join(saveDir, slot+".sav"), key)
	if err != nil {
		return fmt.Errorf("re-reading %s.sav: %w", slot, err)
	}
	runDoc, err := savefile.Load(filepath.Join(saveDir, slot+"TMP.sav"), key)
	if err != nil {
		return fmt.Errorf("re-reading %sTMP.sav: %w", slot, err)
	}
	for _, ch := range changes {
		doc := profileDoc
		if ch.File == "run" {
			doc = runDoc
		}
		f, ok := doc.Get(ch.Key)
		if !ok {
			return fmt.Errorf("%s: not present after save", ch.Key)
		}
		if f.Value != ch.Value {
			return fmt.Errorf("%s: wrote %q, read back %q", ch.Key, ch.Value, f.Value)
		}
	}
	return nil
}

func hasTrueField(d *savefile.Document, key string) bool {
	f, ok := d.Get(key)
	return ok && f.Value == "true"
}

// creatableFieldKeyRe matches the only keys setField may create when
// missing: an inventory slot's _InstanceID/_Quantity companions (a slot
// that has never held an item has no such fields yet, the save format notes) and
// new IssuedItemInstanceID registry entries. Deliberately excludes
// _Entity (every grid coordinate the editor can target already has one)
// and everything the raw "All fields" editor exposes, so a typo there
// still fails loudly instead of quietly minting a new field.
var creatableFieldKeyRe = regexp.MustCompile(
	`^(Player0Inventory\d+,\d+_(Entity|InstanceID|Quantity)` +
		`|IssuedItemInstanceID\d+` +
		`|Player0Inventory_FixedEngraving\d+_(Entity|Instance|EffectCount)` +
		`|Player0Inventory_FixedEngraving\d+_Effect\d+_(Type|Param|X|Y)` +
		`|Player0AddedStatsInSession\d+)$`)

// creatableStringKeyRe is the subset of creatable keys whose fields are
// xsd:string rather than xsd:int, such as the NAME/VALUE added-stats rows.
var creatableStringKeyRe = regexp.MustCompile(`^Player0AddedStatsInSession\d+$`)

// setField sets an existing field. For the narrow key set creatableFieldKeyRe
// allows, and only when doc has no such field yet, it appends a new int field
// instead: Document.Set (internal/savefile, frozen) never creates fields, and
// a never-touched slot has none. Checking Has first stops a real validation
// failure being misread as "missing" and appended as a duplicate. Appending to
// doc.Fields is safe because Render walks Fields, not the index.
func setField(doc *savefile.Document, key, value string) error {
	if doc.Has(key) {
		return doc.Set(key, value)
	}
	if !creatableFieldKeyRe.MatchString(key) {
		return fmt.Errorf("savefile: Set: unknown key %q", key)
	}
	// Most creatable keys are ints; the added-stats entries are strings of
	// the form NAME/VALUE, so the new field has to carry the right type or
	// the game reads a malformed document.
	if creatableStringKeyRe.MatchString(key) {
		doc.Fields = append(doc.Fields, savefile.Field{Key: key, Type: savefile.TypeString, Value: value})
		return nil
	}
	if _, err := strconv.ParseInt(value, 10, 32); err != nil {
		return fmt.Errorf("savefile: Set(%q): value %q is not a valid xsd:int: %w", key, value, err)
	}
	doc.Fields = append(doc.Fields, savefile.Field{Key: key, Type: savefile.TypeInt, Value: value})
	return nil
}
