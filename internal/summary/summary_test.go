package summary

import (
	"path/filepath"
	"testing"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
)

// loadFixture loads and decrypts a real fixture from
// internal/savefile/testdata/, failing the test on error.
func loadFixture(t *testing.T, name string) *savefile.Document {
	t.Helper()
	path := filepath.Join("..", "savefile", "testdata", name)
	doc, err := savefile.Load(path, savefile.DefaultKey())
	if err != nil {
		t.Fatalf("savefile.Load(%s): %v", path, err)
	}
	return doc
}

func almostEqual(a, b, epsilon float64) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d <= epsilon
}

// TestExtractTownStubNoPanic is the town-stub half of Phase C's "Done
// when": run_town_stub.sav has only 3 fields (Version, SaveVersion,
// SaveDate) and no RunStarted field at all. Extract must not panic despite
// every run-specific field being absent, and InRun must be false --
// per the save format notes, "no run in progress" is encoded as a valid stub
// file, never inferred from file existence.
func TestExtractTownStubNoPanic(t *testing.T) {
	run := loadFixture(t, "run_town_stub.sav")

	var s Summary
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("Extract panicked on the 3-field town stub: %v", r)
			}
		}()
		s = Extract(nil, run)
	}()

	if s.Run.InRun {
		t.Fatalf("Run.InRun = true, want false for run_town_stub.sav")
	}
	if s.Run.Seed != 0 || s.Run.CurrentGame != 0 || s.Run.FloorCount != 0 {
		t.Errorf("Run = %+v, want all-zero numeric fields (none present in the stub)", s.Run)
	}
	if s.Run.Stages != nil {
		t.Errorf("Run.Stages = %v, want nil (StagesCount absent)", s.Run.Stages)
	}
	if s.Run.PlayTimeSec != 0 {
		t.Errorf("Run.PlayTimeSec = %v, want 0", s.Run.PlayTimeSec)
	}
	if s.Run.Player != (PlayerSummary{}) {
		t.Errorf("Run.Player = %+v, want zero value", s.Run.Player)
	}
	if s.Run.MultiplayerWarning {
		t.Errorf("Run.MultiplayerWarning = true, want false")
	}
	if s.StateLabel() != "town" {
		t.Errorf("StateLabel() = %q, want %q", s.StateLabel(), "town")
	}
}

// TestExtractMidRun504 checks every value the Phase C spec pins down for
// run_midrun_504.sav.
func TestExtractMidRun504(t *testing.T) {
	run := loadFixture(t, "run_midrun_504.sav")
	s := Extract(nil, run)

	if !s.Run.InRun {
		t.Fatalf("Run.InRun = false, want true")
	}
	if s.Run.Seed != -211524131 {
		t.Errorf("Run.Seed = %d, want -211524131", s.Run.Seed)
	}
	if s.Run.CurrentGame != 30 {
		t.Errorf("Run.CurrentGame = %d, want 30", s.Run.CurrentGame)
	}
	if s.Run.FloorCount != 46 {
		t.Errorf("Run.FloorCount = %d, want 46", s.Run.FloorCount)
	}

	wantStages := []string{"Rabbittown_Chapter3", "Moleland", "Grassland"}
	if len(s.Run.Stages) != len(wantStages) {
		t.Fatalf("Run.Stages = %v, want %v", s.Run.Stages, wantStages)
	}
	for i, want := range wantStages {
		if s.Run.Stages[i] != want {
			t.Errorf("Run.Stages[%d] = %q, want %q", i, s.Run.Stages[i], want)
		}
	}

	if !almostEqual(s.Run.PlayTimeSec, 1542.7373, 1e-4) {
		t.Errorf("Run.PlayTimeSec = %v, want ~1542.7373", s.Run.PlayTimeSec)
	}
	if s.Run.Player.Level != 11 {
		t.Errorf("Run.Player.Level = %d, want 11", s.Run.Player.Level)
	}
	if s.Run.Player.Money != 97642 {
		t.Errorf("Run.Player.Money = %d, want 97642", s.Run.Player.Money)
	}
	if s.Run.Player.MP != 75 {
		t.Errorf("Run.Player.MP = %d, want 75", s.Run.Player.MP)
	}
	if !almostEqual(s.Run.Player.HP, 21.7510757, 1e-6) {
		t.Errorf("Run.Player.HP = %v, want ~21.7510757", s.Run.Player.HP)
	}
	if s.StateLabel() != "run" {
		t.Errorf("StateLabel() = %q, want %q", s.StateLabel(), "run")
	}

	// 1542.7373s = 25 whole minutes.
	if got := s.PlayTimeLabel(); got != "25m" {
		t.Errorf("PlayTimeLabel() = %q, want %q", got, "25m")
	}
}

// TestExtractEarly426 checks the second mid-run fixture: same run, earlier
// snapshot, same FloorCount.
func TestExtractEarly426(t *testing.T) {
	run := loadFixture(t, "run_early_426.sav")
	s := Extract(nil, run)

	if !s.Run.InRun {
		t.Fatalf("Run.InRun = false, want true")
	}
	if s.Run.FloorCount != 46 {
		t.Errorf("Run.FloorCount = %d, want 46", s.Run.FloorCount)
	}
}

// TestExtractProfile2220 checks the profile-side extraction against the
// real profile fixture.
func TestExtractProfile2220(t *testing.T) {
	profile := loadFixture(t, "profile_2220.sav")
	s := Extract(profile, nil)

	if s.Profile.PlayerName != "Kuthoer" {
		t.Errorf("Profile.PlayerName = %q, want %q", s.Profile.PlayerName, "Kuthoer")
	}
	if s.Profile.DeathCount != 35 {
		t.Errorf("Profile.DeathCount = %d, want 35", s.Profile.DeathCount)
	}
	if s.Profile.Sapphire != 235 {
		t.Errorf("Profile.Sapphire = %d, want 235", s.Profile.Sapphire)
	}
	if s.Profile.SaveVersion != 2 {
		t.Errorf("Profile.SaveVersion = %d, want 2", s.Profile.SaveVersion)
	}
	if s.Profile.GameVersion != "1.0.29" {
		t.Errorf("Profile.GameVersion = %q, want %q", s.Profile.GameVersion, "1.0.29")
	}

	// A profile-only Summary (no run document) must still report town
	// state and a zero Run, never panic.
	if s.Run.InRun {
		t.Errorf("Run.InRun = true with a nil run document, want false")
	}
	if s.StateLabel() != "town" {
		t.Errorf("StateLabel() = %q, want %q", s.StateLabel(), "town")
	}
}

// TestExtractMultiplayerWarning checks the SavedPlayerCount > 1 rule using
// a small synthetic document, since no fixture is multiplayer.
func TestExtractMultiplayerWarning(t *testing.T) {
	single := mustDoc(t, []rawField{
		{"RunStarted", "xsd:boolean", "true"},
		{"SavedPlayerCount", "xsd:int", "1"},
	})
	if Extract(nil, single).Run.MultiplayerWarning {
		t.Errorf("MultiplayerWarning = true for SavedPlayerCount=1, want false")
	}

	multi := mustDoc(t, []rawField{
		{"RunStarted", "xsd:boolean", "true"},
		{"SavedPlayerCount", "xsd:int", "2"},
	})
	if !Extract(nil, multi).Run.MultiplayerWarning {
		t.Errorf("MultiplayerWarning = false for SavedPlayerCount=2, want true")
	}
}

// TestExtractInRunRequiresLiteralTrue checks that InRun is driven strictly
// by RunStarted's value, not merely its presence.
func TestExtractInRunRequiresLiteralTrue(t *testing.T) {
	falseStarted := mustDoc(t, []rawField{{"RunStarted", "xsd:boolean", "false"}})
	if Extract(nil, falseStarted).Run.InRun {
		t.Errorf("InRun = true for RunStarted=false, want false")
	}

	noField := mustDoc(t, []rawField{{"Unrelated", "xsd:int", "1"}})
	if Extract(nil, noField).Run.InRun {
		t.Errorf("InRun = true with no RunStarted field at all, want false")
	}

	trueStarted := mustDoc(t, []rawField{{"RunStarted", "xsd:boolean", "true"}})
	if !Extract(nil, trueStarted).Run.InRun {
		t.Errorf("InRun = false for RunStarted=true, want true")
	}
}

// TestExtractNilDocumentsDoNotPanic covers the fully-nil case: Extract
// must never panic when either or both documents are nil.
func TestExtractNilDocumentsDoNotPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Extract(nil, nil) panicked: %v", r)
		}
	}()
	s := Extract(nil, nil)
	if s.Run.InRun || s.StateLabel() != "town" {
		t.Errorf("Extract(nil, nil) = %+v, want zero Run and StateLabel()==town", s)
	}
}

// TestFormatPlayTime checks the compact duration formatting rules: minutes
// alone under an hour, hours + zero-padded minutes at or above an hour.
func TestFormatPlayTime(t *testing.T) {
	tests := []struct {
		seconds float64
		want    string
	}{
		{0, "0m"},
		{59, "0m"},
		{60, "1m"},
		{1500, "25m"},
		{3600, "1h 00m"},
		{3600 + 4*60, "1h 04m"},
		{-5, "0m"},
	}
	for _, tc := range tests {
		if got := FormatPlayTime(tc.seconds); got != tc.want {
			t.Errorf("FormatPlayTime(%v) = %q, want %q", tc.seconds, got, tc.want)
		}
	}
}

// --- synthetic-document helpers, mirroring internal/savefile's own test
// helpers, for cases no real fixture covers (multiplayer, RunStarted
// edge cases). ---

type rawField struct {
	key, xsdType, value string
}

func mustDoc(t *testing.T, fields []rawField) *savefile.Document {
	t.Helper()
	var b []byte
	b = append(b, `<?xml version="1.0" encoding="utf-16"?>`+"\r\n"...)
	b = append(b, `<DataContainer xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">`+"\r\n"...)
	b = append(b, `  <fields>`+"\r\n"...)
	for _, f := range fields {
		b = append(b, `    <Field>`+"\r\n"...)
		b = append(b, `      <key>`+f.key+`</key>`+"\r\n"...)
		if f.value == "" && f.xsdType == "xsd:string" {
			b = append(b, `      <value xsi:type="`+f.xsdType+`" />`+"\r\n"...)
		} else {
			b = append(b, `      <value xsi:type="`+f.xsdType+`">`+f.value+`</value>`+"\r\n"...)
		}
		b = append(b, `    </Field>`+"\r\n"...)
	}
	b = append(b, `  </fields>`+"\r\n"...)
	b = append(b, `  <serializedTypes>`+"\r\n"...)
	b = append(b, `    <string>System.String, mscorlib, Version=4.0.0.0, Culture=neutral, PublicKeyToken=b77a5c561934e089</string>`+"\r\n"...)
	b = append(b, `  </serializedTypes>`+"\r\n"...)
	b = append(b, `</DataContainer>`...)

	doc, err := savefile.Parse(b)
	if err != nil {
		t.Fatalf("Parse(synthetic doc): %v", err)
	}
	return doc
}
