package schema

import (
	"testing"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
)

func TestCatalogNoDuplicateKeys(t *testing.T) {
	seen := make(map[string]bool)
	for _, f := range Catalog() {
		if seen[f.Key] {
			t.Errorf("duplicate catalog key %q", f.Key)
		}
		seen[f.Key] = true
	}
	if len(seen) == 0 {
		t.Fatal("Catalog() is empty")
	}
}

func TestCatalogGroupsAreInGroupsList(t *testing.T) {
	valid := make(map[string]bool)
	for _, g := range Groups() {
		valid[g] = true
	}
	if len(valid) == 0 {
		t.Fatal("Groups() is empty")
	}
	for _, f := range Catalog() {
		if !valid[f.Group] {
			t.Errorf("field %q has group %q, which is not in Groups() %v", f.Key, f.Group, Groups())
		}
	}
}

func TestCatalogEveryEntryHasLabelAndHelp(t *testing.T) {
	for _, f := range Catalog() {
		if f.Label == "" {
			t.Errorf("field %q has empty Label", f.Key)
		}
		if f.Help == "" {
			t.Errorf("field %q has empty Help", f.Key)
		}
		if f.Key == "" {
			t.Errorf("catalog contains an entry with an empty Key (Label %q)", f.Label)
		}
	}
}

func TestCatalogStableOrder(t *testing.T) {
	a := Catalog()
	b := Catalog()
	if len(a) != len(b) {
		t.Fatalf("Catalog() returned different lengths: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i].Key != b[i].Key {
			t.Fatalf("Catalog() order not stable at index %d: %q vs %q", i, a[i].Key, b[i].Key)
		}
	}
}

func TestCatalogGroupedContiguously(t *testing.T) {
	// "grouped": every field in the same Group should
	// appear together, in Groups() order, not interleaved with another
	// group -- otherwise the curated tab would have to re-sort rather than
	// simply iterate Catalog() once per group.
	order := Groups()
	rank := make(map[string]int, len(order))
	for i, g := range order {
		rank[g] = i
	}
	lastRank := -1
	lastGroup := ""
	for _, f := range Catalog() {
		r, ok := rank[f.Group]
		if !ok {
			t.Fatalf("field %q has unknown group %q", f.Key, f.Group)
		}
		if r < lastRank {
			t.Fatalf("group %q (field %q) appears after group %q -- Catalog() is not grouped in Groups() order", f.Group, f.Key, lastGroup)
		}
		lastRank = r
		lastGroup = f.Group
	}
}

func TestLookup(t *testing.T) {
	f, ok := Lookup("Player0Money")
	if !ok {
		t.Fatal("Lookup(\"Player0Money\") not found")
	}
	if f.Label != "Gold" {
		t.Errorf("Player0Money label = %q, want %q", f.Label, "Gold")
	}

	if _, ok := Lookup("NotARealKey"); ok {
		t.Error("Lookup(\"NotARealKey\") reported found, want not found")
	}
}

// TestCatalogKeysExistInFixtures is the test that catches a hallucinated
// field name: every key in Catalog() must actually occur in one of the two
// real fixtures. If FieldSpec construction ever introduces a key that was
// guessed rather than taken from the save format notes or the fixture itself, this
// fails loudly instead of silently shipping a field that can never appear
// in the curated tab (or worse, one that appears to exist but Document.Set
// rejects at save time).
func TestCatalogKeysExistInFixtures(t *testing.T) {
	profileDoc, err := savefile.Load("../savefile/testdata/profile_2220.sav", savefile.DefaultKey())
	if err != nil {
		t.Fatalf("loading profile fixture: %v", err)
	}
	runDoc, err := savefile.Load("../savefile/testdata/run_midrun_504.sav", savefile.DefaultKey())
	if err != nil {
		t.Fatalf("loading run fixture: %v", err)
	}

	var missing []string
	for _, f := range Catalog() {
		if profileDoc.Has(f.Key) || runDoc.Has(f.Key) {
			continue
		}
		missing = append(missing, f.Key)
	}
	if len(missing) > 0 {
		t.Fatalf("catalog contains %d key(s) not present in either fixture (profile_2220.sav or run_midrun_504.sav) -- these were invented, not taken from real data: %v", len(missing), missing)
	}
}

// TestHardModeShardsMatchFixture independently re-derives the
// HardModeShard_*_Level key list from the real fixture and requires it to
// match this package's hardcoded list exactly -- catching both a missed
// shard and an invented one.
func TestHardModeShardsMatchFixture(t *testing.T) {
	profileDoc, err := savefile.Load("../savefile/testdata/profile_2220.sav", savefile.DefaultKey())
	if err != nil {
		t.Fatalf("loading profile fixture: %v", err)
	}

	fromFixture := make(map[string]bool)
	const prefix, suffix = "HardModeShard_", "_Level"
	for _, k := range profileDoc.Keys() {
		if len(k) > len(prefix)+len(suffix) && k[:len(prefix)] == prefix && k[len(k)-len(suffix):] == suffix {
			fromFixture[k] = true
		}
	}

	fromCatalog := make(map[string]bool)
	for _, f := range Catalog() {
		if f.Group == groupDifficulty {
			fromCatalog[f.Key] = true
		}
	}

	for k := range fromFixture {
		if !fromCatalog[k] {
			t.Errorf("fixture has %q but catalog does not", k)
		}
	}
	for k := range fromCatalog {
		if !fromFixture[k] {
			t.Errorf("catalog has %q but the fixture does not -- invented key", k)
		}
	}
	if len(fromFixture) == 0 {
		t.Fatal("fixture has no HardModeShard_*_Level keys at all -- test is not exercising anything")
	}
}

func mustLookup(t *testing.T, key string) FieldSpec {
	t.Helper()
	f, ok := Lookup(key)
	if !ok {
		t.Fatalf("Lookup(%q) not found", key)
	}
	return f
}

func TestValidateToggle(t *testing.T) {
	f := mustLookup(t, "RunStarted")
	if err := f.Validate("true"); err != nil {
		t.Errorf("Validate(\"true\") = %v, want nil", err)
	}
	if err := f.Validate("false"); err != nil {
		t.Errorf("Validate(\"false\") = %v, want nil", err)
	}
	if err := f.Validate("yes"); err == nil {
		t.Error("Validate(\"yes\") = nil, want error")
	}
	if err := f.Validate(""); err == nil {
		t.Error("Validate(\"\") = nil, want error")
	}
}

func TestValidateNumberInt(t *testing.T) {
	f := mustLookup(t, "Player0MP") // int, Min 0, unbounded above
	if err := f.Validate("0"); err != nil {
		t.Errorf("Validate(\"0\") = %v, want nil", err)
	}
	if err := f.Validate("75"); err != nil {
		t.Errorf("Validate(\"75\") = %v, want nil", err)
	}
	if err := f.Validate("-1"); err == nil {
		t.Error("Validate(\"-1\") = nil, want error (below Min 0)")
	}
	if err := f.Validate("not a number"); err == nil {
		t.Error("Validate(\"not a number\") = nil, want error")
	}
	if err := f.Validate("1.5"); err == nil {
		t.Error("Validate(\"1.5\") = nil, want error (int field, decimal given)")
	}
}

func TestValidateNumberFloat(t *testing.T) {
	f := mustLookup(t, "Player0HP") // float, Min 0
	if err := f.Validate("21.7510757"); err != nil {
		t.Errorf("Validate(\"21.7510757\") = %v, want nil", err)
	}
	if err := f.Validate("0"); err != nil {
		t.Errorf("Validate(\"0\") = %v, want nil", err)
	}
	if err := f.Validate("-0.1"); err == nil {
		t.Error("Validate(\"-0.1\") = nil, want error (below Min 0)")
	}
	if err := f.Validate("abc"); err == nil {
		t.Error("Validate(\"abc\") = nil, want error")
	}
}

func TestValidateSliderBothBounds(t *testing.T) {
	f := mustLookup(t, "Player0Level") // slider, 1-99
	if err := f.Validate("1"); err != nil {
		t.Errorf("Validate(\"1\") = %v, want nil", err)
	}
	if err := f.Validate("99"); err != nil {
		t.Errorf("Validate(\"99\") = %v, want nil", err)
	}
	if err := f.Validate("0"); err == nil {
		t.Error("Validate(\"0\") = nil, want error (below Min 1)")
	}
	if err := f.Validate("100"); err == nil {
		t.Error("Validate(\"100\") = nil, want error (above Max 99)")
	}

	shard := mustLookup(t, "HardModeShard_TENACIOUSBODY_Level") // slider, 0-10
	if err := shard.Validate("10"); err != nil {
		t.Errorf("Validate(\"10\") = %v, want nil", err)
	}
	if err := shard.Validate("11"); err == nil {
		t.Error("Validate(\"11\") = nil, want error (above Max 10)")
	}
}

func TestValidateNumberUnbounded(t *testing.T) {
	f := mustLookup(t, "Seed") // signed, unbounded
	if err := f.Validate("-211524131"); err != nil {
		t.Errorf("Validate(\"-211524131\") = %v, want nil (Seed is unbounded and signed)", err)
	}
	if err := f.Validate("211524131"); err != nil {
		t.Errorf("Validate(positive) = %v, want nil", err)
	}
}

func TestValidateEnumAcceptsFreeText(t *testing.T) {
	f := mustLookup(t, "Player0Costume")
	if len(f.Enum) == 0 {
		t.Fatal("Player0Costume has no Enum suggestions")
	}
	if err := f.Validate("Fox"); err != nil {
		t.Errorf("Validate(%q) (a known costume) = %v, want nil", "Fox", err)
	}
	// Free text MUST still be accepted -- the observed list is incomplete.
	if err := f.Validate("SomeNewCostumeNotInTheList"); err != nil {
		t.Errorf("Validate of unlisted costume = %v, want nil (enum is suggestions only)", err)
	}
}

func TestValidateTextRejectsLineBreaks(t *testing.T) {
	f := mustLookup(t, "PlayerName")
	if err := f.Validate("Kuthoer"); err != nil {
		t.Errorf("Validate(\"Kuthoer\") = %v, want nil", err)
	}
	if err := f.Validate("Kuthoer\nEvil"); err == nil {
		t.Error("Validate with embedded \\n = nil, want error (would corrupt the line-oriented format)")
	}
	if err := f.Validate("Kuthoer\r\nEvil"); err == nil {
		t.Error("Validate with embedded \\r\\n = nil, want error")
	}
}

func TestValidateTextAllowsEmpty(t *testing.T) {
	f := mustLookup(t, "PlayerName")
	if err := f.Validate(""); err != nil {
		t.Errorf("Validate(\"\") = %v, want nil (empty xsd:string is valid -- see the save format notes)", err)
	}
}

func TestDangerFlags(t *testing.T) {
	for _, key := range []string{"Seed", "Player0Guid", "FloorCount"} {
		f := mustLookup(t, key)
		if !f.Danger {
			t.Errorf("%s: Danger = false, want true", key)
		}
	}
	// Spot check a non-danger field.
	if f := mustLookup(t, "Player0Money"); f.Danger {
		t.Error("Player0Money: Danger = true, want false")
	}
}

func TestControlKindString(t *testing.T) {
	cases := map[ControlKind]string{
		ControlNumber: "number",
		ControlText:   "text",
		ControlToggle: "toggle",
		ControlEnum:   "enum",
		ControlSlider: "slider",
	}
	for k, want := range cases {
		if got := k.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", int(k), got, want)
		}
	}
}
