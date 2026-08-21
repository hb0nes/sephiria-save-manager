// Package schema is a curated field catalog for the editor: a human-facing
// description of a subset of Sephiria's save fields, layered on top of
// internal/savefile. It knows nothing about disk I/O or the live save
// directory -- it is a pure, static description of "what a field means to a
// player" (Label, Group, Help, bounds, danger) that ui/screens' editor
// consumes to build the curated tab and to validate an edit before it is
// applied to a *savefile.Document.
//
// Every field listed here was taken verbatim from the save format's "Key
// fields" section, or (for the HardModeShard_* family) enumerated from the
// real fixture internal/savefile/testdata/profile_2220.sav -- see
// schema_test.go's TestCatalogKeysExistInFixtures, which fails loudly if a
// key here doesn't actually occur in a real save. Nothing in this file is
// invented.
package schema

import (
	"fmt"
	"strconv"
	"strings"
)

// ControlKind selects which kind of editor control a field should use.
type ControlKind int

const (
	// ControlNumber is a free-form numeric field (int or float), optionally
	// bounded by Min/Max but not necessarily both.
	ControlNumber ControlKind = iota
	// ControlText is free-form text.
	ControlText
	// ControlToggle is a boolean checkbox ("true"/"false").
	ControlToggle
	// ControlEnum is a text field with suggested values (Enum). Free text
	// must still be accepted -- the observed value lists are incomplete.
	ControlEnum
	// ControlSlider is a numeric field bounded on BOTH ends (Min and Max
	// both set), suited to a slider widget.
	ControlSlider
)

// String returns a short human-readable name for k, used in error messages.
func (k ControlKind) String() string {
	switch k {
	case ControlNumber:
		return "number"
	case ControlText:
		return "text"
	case ControlToggle:
		return "toggle"
	case ControlEnum:
		return "enum"
	case ControlSlider:
		return "slider"
	default:
		return fmt.Sprintf("ControlKind(%d)", int(k))
	}
}

// FieldSpec describes one curated save field: how to label it, where it
// belongs in the curated tab, which control to edit it with, and how to
// validate an edit before it is applied.
type FieldSpec struct {
	Key     string // the savefile.Field key, e.g. "Player0Money"
	Label   string // human: "Gold", never "Player0Money"
	Group   string // "Current run" | "Player" | "Profile" | "Difficulty"
	Control ControlKind
	Min     *float64 // nil = unbounded below
	Max     *float64 // nil = unbounded above
	Enum    []string // suggestions; free text MUST still be allowed
	Help    string
	Danger  bool // confirm before accepting an edit

	// isFloat distinguishes an xsd:float field (decimals allowed) from an
	// xsd:int field (whole numbers only) for ControlNumber/ControlSlider
	// validation. It is unexported: FieldSpec's public shape is exactly the
	// fields documented above, and every entry in Catalog() sets this
	// correctly from the save format's declared type for that key. Callers
	// outside this package never need to set it themselves -- they only
	// ever see FieldSpecs that came from Catalog()/Lookup().
	isFloat bool
}

// Groups returns the curated tab's section names, in display order.
func Groups() []string {
	out := make([]string, len(groupOrder))
	copy(out, groupOrder)
	return out
}

// Catalog returns the full curated field catalog, in a stable order:
// grouped by Groups()'s order, and in a fixed order within each group. The
// returned slice is a fresh copy; callers may not mutate the package's
// internal state through it.
func Catalog() []FieldSpec {
	out := make([]FieldSpec, len(catalog))
	copy(out, catalog)
	return out
}

// Lookup returns the FieldSpec for key, and whether one exists.
func Lookup(key string) (FieldSpec, bool) {
	f, ok := byKey[key]
	return f, ok
}

// Validate reports whether v is an acceptable value for f, given its
// Control kind and Min/Max bounds. It does NOT know a live document's
// declared xsi:type for Key -- that is savefile.Document.Set's job, and is
// the authoritative check applied when a value is actually committed (see
// ui/screens/editor.go's save flow). Validate is the friendlier,
// schema-level pre-check the curated and raw tabs use so a bad edit is
// caught (and its field focused) before the save flow ever touches the
// document.
func (f FieldSpec) Validate(v string) error {
	switch f.Control {
	case ControlToggle:
		if v != "true" && v != "false" {
			return fmt.Errorf("%s: %q is not a valid toggle value (want \"true\" or \"false\")", f.Key, v)
		}
		return nil
	case ControlNumber, ControlSlider:
		return f.validateNumber(v)
	case ControlEnum, ControlText:
		return f.validateLine(v)
	default:
		return fmt.Errorf("%s: unknown control kind %v", f.Key, f.Control)
	}
}

func (f FieldSpec) validateNumber(v string) error {
	var n float64
	if f.isFloat {
		parsed, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return fmt.Errorf("%s: %q is not a valid number", f.Key, v)
		}
		n = parsed
	} else {
		parsed, err := strconv.ParseInt(v, 10, 32)
		if err != nil {
			return fmt.Errorf("%s: %q is not a whole number", f.Key, v)
		}
		n = float64(parsed)
	}
	if f.Min != nil && n < *f.Min {
		return fmt.Errorf("%s: %v is below the minimum of %v", f.Key, n, *f.Min)
	}
	if f.Max != nil && n > *f.Max {
		return fmt.Errorf("%s: %v is above the maximum of %v", f.Key, n, *f.Max)
	}
	return nil
}

// validateLine rejects a value that would break the document's line-oriented
// wire format: Parse (internal/savefile/parse.go) treats the plaintext as
// one <Field> per fixed set of lines, so a literal CR or LF embedded in a
// text value would be misread as extra lines on save/reload. XML character
// escaping (&, <, >) is handled by savefile itself and needs no help here.
func (f FieldSpec) validateLine(v string) error {
	if strings.ContainsAny(v, "\r\n") {
		return fmt.Errorf("%s: value cannot contain a line break", f.Key)
	}
	return nil
}

// --- construction helpers ---

func f64(v float64) *float64 { return &v }

// costumeEnum is the observed (incomplete) set of costume values, shared by
// Player0Costume (run) and PlayerCostume (profile). Free text is always
// still accepted -- see the save format notes: "always allow free text".
var costumeEnum = []string{
	"Seren", "Fox", "Turtle", "FireCat", "PinkRabbit", "ArmoredRabbit",
	"WhiteRabbit", "DarkBrownRabbit", "WizardRabbit", "Deer", "Frog", "Mole",
}

const (
	groupCurrentRun = "Current run"
	groupPlayer     = "Player"
	groupProfile    = "Profile"
	groupDifficulty = "Difficulty"
)

var groupOrder = []string{groupCurrentRun, groupPlayer, groupProfile, groupDifficulty}

// hardModeShards is every HardModeShard_{NAME}_Level key observed in the
// real fixture internal/savefile/testdata/profile_2220.sav (17 keys),
// cross-checked against the save format's HardModeShard_{NAME}_Level entry.
// Enumerated by hand from the fixture rather than guessed -- see this
// package's schema_test.go, which re-derives the same list from the fixture
// independently and fails loudly on any mismatch.
var hardModeShards = []struct {
	name  string // the {NAME} portion of the key
	label string // human label
}{
	{"AGILECLAWS", "Agile Claws"},
	{"BLOODFESTIVAL", "Blood Festival"},
	{"BOSSPATTERN", "Boss Pattern"},
	{"DECLINE", "Decline"},
	{"DIZZINESS", "Dizziness"},
	{"ENHANCEDSUPERARMOR", "Enhanced Super Armor"},
	{"FEROCIOUSCLAWS", "Ferocious Claws"},
	{"HARDMERCHANT", "Hard Merchant"},
	{"HOSTILITY", "Hostility"},
	{"MIBO", "Mibo"},
	{"MINDBURDEN", "Mind Burden"},
	{"PLATEARMOR", "Plate Armor"},
	{"PROLIFERATE", "Proliferate"},
	{"REDUCELVUPHEAL", "Reduced Level-Up Healing"},
	{"TENACIOUSBODY", "Tenacious Body"},
	{"TRAPDAMAGE", "Trap Damage"},
	{"WEAKBOSSTABLET", "Weak Boss Tablet"},
}

// passivePointSlots is PassivePoint_4 .. PassivePoint_11.
var passivePointSlots = []int{4, 5, 6, 7, 8, 9, 10, 11}

var catalog []FieldSpec
var byKey map[string]FieldSpec

func init() {
	catalog = buildCatalog()
	byKey = make(map[string]FieldSpec, len(catalog))
	for _, f := range catalog {
		if _, dup := byKey[f.Key]; dup {
			panic(fmt.Sprintf("schema: duplicate catalog key %q", f.Key))
		}
		byKey[f.Key] = f
	}
}

func buildCatalog() []FieldSpec {
	var c []FieldSpec

	// --- Current run (SLOT{N}TMP.sav): run-level state. ---
	c = append(c,
		FieldSpec{
			Key: "RunStarted", Label: "Run in progress", Group: groupCurrentRun,
			Control: ControlToggle,
			Help:    "Whether a run is currently active. This is how the app itself detects \"in a run\" versus \"in town\" -- presence and truth of this field, never file existence.",
		},
		FieldSpec{
			Key: "Seed", Label: "Run seed", Group: groupCurrentRun,
			Control: ControlNumber, Danger: true,
			Help: "The random seed the current run's floors were generated from. Signed; negative values are normal. Editing this does not regenerate already-visited floors, so it can desync the run from what it appears to be.",
		},
		FieldSpec{
			Key: "CurrentGame", Label: "Run number", Group: groupCurrentRun,
			Control: ControlNumber,
			Help:    "Ordinal of the current run (how many runs this profile has started).",
		},
		FieldSpec{
			Key: "FloorCount", Label: "Floor count", Group: groupCurrentRun,
			Control: ControlNumber, Min: f64(0), Danger: true,
			Help: "Number of Floor* entries in this run file. Changing it without adding or removing matching Floor{i} fields breaks the save -- the two must always agree.",
		},
		FieldSpec{
			Key: "PlayTime", Label: "Play time (seconds)", Group: groupCurrentRun,
			Control: ControlNumber, Min: f64(0), isFloat: true,
			Help: "Total time spent in the current run, in seconds.",
		},
	)

	// --- Player: the run's Player0 state. ---
	c = append(c,
		FieldSpec{
			Key: "Player0HP", Label: "HP", Group: groupPlayer,
			Control: ControlNumber, Min: f64(0), isFloat: true,
			Help: "Current hit points.",
		},
		FieldSpec{
			Key: "Player0MP", Label: "MP", Group: groupPlayer,
			Control: ControlNumber, Min: f64(0),
			Help: "Current mana/skill points.",
		},
		FieldSpec{
			Key: "Player0Money", Label: "Gold", Group: groupPlayer,
			Control: ControlNumber, Min: f64(0),
			Help: "Gold carried in the current run.",
		},
		FieldSpec{
			Key: "Player0Level", Label: "Level", Group: groupPlayer,
			Control: ControlSlider, Min: f64(1), Max: f64(99),
			Help: "Character level for the current run.",
		},
		FieldSpec{
			Key: "Player0EXP", Label: "Experience", Group: groupPlayer,
			Control: ControlNumber, Min: f64(0),
			Help: "Experience points accumulated in the current run.",
		},
		FieldSpec{
			Key: "Player0RerollDice", Label: "Reroll dice", Group: groupPlayer,
			Control: ControlNumber, Min: f64(0),
			Help: "Reroll dice currently held.",
		},
		FieldSpec{
			Key: "Player0SapphireInRun", Label: "Sapphire (this run)", Group: groupPlayer,
			Control: ControlNumber, Min: f64(0),
			Help: "Sapphire picked up during the current run (separate from the profile's banked Sapphire total).",
		},
		FieldSpec{
			Key: "Player0MiracleCount", Label: "Miracle count", Group: groupPlayer,
			Control: ControlNumber, Min: f64(0),
			Help: "Number of miracles used in the current run.",
		},
		FieldSpec{
			Key: "Player0Costume", Label: "Costume", Group: groupPlayer,
			Control: ControlEnum, Enum: costumeEnum,
			Help: "Cosmetic costume worn in the current run. The list is a set of observed values -- any other costume name the game recognizes is also valid.",
		},
		FieldSpec{
			Key: "Player0Weapon", Label: "Weapon (entity ID)", Group: groupPlayer,
			Control: ControlNumber,
			Help:    "Entity ID of the currently equipped weapon. -1 means no weapon equipped.",
		},
		FieldSpec{
			Key: "Player0Guid", Label: "Player GUID", Group: groupPlayer,
			Control: ControlText, Danger: true,
			Help: "Identifies this player instance; the run file's inventory and item-instance entries are keyed against it. Changing it can orphan the run's own items.",
		},
	)

	// --- Profile (SLOT{N}.sav): persistent, cross-run state. ---
	c = append(c,
		FieldSpec{
			Key: "PlayerName", Label: "Player name", Group: groupProfile,
			Control: ControlText,
			Help:    "Display name shown in-game.",
		},
		FieldSpec{
			Key: "Sapphire", Label: "Sapphire", Group: groupProfile,
			Control: ControlNumber, Min: f64(0),
			Help: "Sapphire currency banked on the profile (persists across runs).",
		},
		FieldSpec{
			Key: "DeathCount", Label: "Deaths", Group: groupProfile,
			Control: ControlNumber, Min: f64(0),
			Help: "Total number of deaths recorded on this profile.",
		},
		FieldSpec{
			Key: "StartingWeaponID", Label: "Starting weapon (entity ID)", Group: groupProfile,
			Control: ControlNumber,
			Help:    "Entity ID of the weapon new runs start with.",
		},
		FieldSpec{
			Key: "LastWeapon", Label: "Last weapon (entity ID)", Group: groupProfile,
			Control: ControlNumber,
			Help:    "Entity ID of the most recently equipped weapon.",
		},
		FieldSpec{
			Key: "PlayerCostume", Label: "Costume", Group: groupProfile,
			Control: ControlEnum, Enum: costumeEnum,
			Help: "Cosmetic costume selected on the profile. The list is a set of observed values -- any other costume name the game recognizes is also valid.",
		},
		FieldSpec{
			Key: "Chapter3ClearCount", Label: "Chapter 3 clears", Group: groupProfile,
			Control: ControlNumber, Min: f64(0),
			Help: "Number of times Chapter 3 has been cleared.",
		},
		FieldSpec{
			Key: "Chapter4ClearCount", Label: "Chapter 4 clears", Group: groupProfile,
			Control: ControlNumber, Min: f64(0),
			Help: "Number of times Chapter 4 has been cleared.",
		},
		FieldSpec{
			Key: "DimensionPocketCount", Label: "Dimension Pocket slots used", Group: groupProfile,
			Control: ControlNumber, Min: f64(0),
			Help: "Number of DimensionPocket{i}_* entries in use. Changing it without matching entries can desync the pocket's contents, the same way FloorCount does for runs.",
		},
	)
	for _, slot := range passivePointSlots {
		key := fmt.Sprintf("PassivePoint_%d", slot)
		c = append(c, FieldSpec{
			Key: key, Label: fmt.Sprintf("Passive point slot %d", slot), Group: groupProfile,
			Control: ControlSlider, Min: f64(0), Max: f64(100),
			Help: fmt.Sprintf("Points allocated to passive skill slot %d.", slot),
		})
	}

	// --- Difficulty: every HardModeShard_{NAME}_Level key. ---
	for _, shard := range hardModeShards {
		key := fmt.Sprintf("HardModeShard_%s_Level", shard.name)
		c = append(c, FieldSpec{
			Key: key, Label: shard.label, Group: groupDifficulty,
			Control: ControlSlider, Min: f64(0), Max: f64(10),
			Help: fmt.Sprintf("Hard Mode shard level for %s. 0 is off; higher levels increase difficulty.", shard.label),
		})
	}

	return c
}
