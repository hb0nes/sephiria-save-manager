// Package summary extracts a compact, UI-ready snapshot (player stats,
// run state, stage chain) out of a parsed profile and run *savefile.Document.
// It never touches disk or crypto itself -- callers load Documents via
// internal/savefile first.
//
// Every accessor here tolerates a missing key by yielding that field's
// zero value: this runs against arbitrary saves, including the 920-byte
// "no run in progress" TMP stub, which has only Version/SaveVersion/
// SaveDate and none of the run-specific fields below.
package summary

import (
	"fmt"
	"strconv"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
)

// PlayerSummary is the player-facing subset of run state.
type PlayerSummary struct {
	Level int
	MP    int
	Money int
	HP    float64
}

// RunSummary is the run (SLOT{N}TMP.sav) side of a Summary.
type RunSummary struct {
	// InRun is true only when the document has a RunStarted field whose
	// value is the literal string "true". It is NEVER inferred from file
	// existence -- a profile with no run in progress still has a valid,
	// parseable 920-byte TMP file with no RunStarted field at all.
	InRun bool

	Seed        int
	CurrentGame int
	FloorCount  int
	Stages      []string
	PlayTimeSec float64
	Player      PlayerSummary

	// MultiplayerWarning is true when SavedPlayerCount > 1: this summary
	// only reflects Player0, so the UI should warn the rest of the run
	// isn't represented.
	MultiplayerWarning bool
}

// ProfileSummary is the profile (SLOT{N}.sav) side of a Summary.
type ProfileSummary struct {
	PlayerName  string
	DeathCount  int
	Sapphire    int
	GameVersion string
	SaveVersion int
}

// Summary is the combined, UI-ready view of one slot's profile and run
// documents.
type Summary struct {
	Profile ProfileSummary
	Run     RunSummary
}

// Extract builds a Summary from a profile Document and a run (TMP)
// Document. Either may be nil (yielding the zero value for that half of
// the Summary), and any field missing from either document yields that
// field's zero value rather than an error or a panic.
func Extract(profile, run *savefile.Document) Summary {
	return Summary{
		Profile: extractProfile(profile),
		Run:     extractRun(run),
	}
}

func extractProfile(doc *savefile.Document) ProfileSummary {
	return ProfileSummary{
		PlayerName:  getString(doc, "PlayerName"),
		DeathCount:  getInt(doc, "DeathCount"),
		Sapphire:    getInt(doc, "Sapphire"),
		GameVersion: getString(doc, "Version"),
		SaveVersion: getInt(doc, "SaveVersion"),
	}
}

func extractRun(doc *savefile.Document) RunSummary {
	var rs RunSummary
	if doc == nil {
		return rs
	}

	rs.InRun = doc.Has("RunStarted") && getBool(doc, "RunStarted")
	rs.Seed = getInt(doc, "Seed")
	rs.CurrentGame = getInt(doc, "CurrentGame")
	rs.FloorCount = getInt(doc, "FloorCount")
	rs.PlayTimeSec = getFloat(doc, "PlayTime")
	rs.MultiplayerWarning = getInt(doc, "SavedPlayerCount") > 1

	if n := getInt(doc, "StagesCount"); n > 0 {
		rs.Stages = make([]string, n)
		for i := 0; i < n; i++ {
			rs.Stages[i] = getString(doc, fmt.Sprintf("StageName%d", i))
		}
	}

	rs.Player = PlayerSummary{
		Level: getInt(doc, "Player0Level"),
		MP:    getInt(doc, "Player0MP"),
		Money: getInt(doc, "Player0Money"),
		HP:    getFloat(doc, "Player0HP"),
	}

	return rs
}

// StateLabel returns "run" when a run is in progress, "town" otherwise --
// the two states the Snapshots table's State column distinguishes.
func (s Summary) StateLabel() string {
	if s.Run.InRun {
		return "run"
	}
	return "town"
}

// PlayTimeLabel formats the run's play time as a compact duration, e.g.
// "25m" or "1h 04m". It is a thin wrapper over FormatPlayTime for callers
// that already have a Summary in hand.
func (s Summary) PlayTimeLabel() string {
	return FormatPlayTime(s.Run.PlayTimeSec)
}

// FormatPlayTime formats a duration given in seconds as a compact string:
// minutes alone under an hour ("25m"), otherwise hours plus zero-padded
// minutes ("1h 04m"). A negative input is treated as zero.
func FormatPlayTime(seconds float64) string {
	if seconds < 0 {
		seconds = 0
	}
	totalMinutes := int(seconds / 60)
	hours := totalMinutes / 60
	minutes := totalMinutes % 60
	if hours == 0 {
		return fmt.Sprintf("%dm", minutes)
	}
	return fmt.Sprintf("%dh %02dm", hours, minutes)
}

// --- tolerant field accessors ---
//
// Each of these accepts a nil Document (yielding the zero value) and a
// missing or empty key (also the zero value), and never returns an error
// or panics on a value that fails to parse as its expected type -- it
// falls back to the zero value instead. Field.Value is always the
// original, untouched string form (see savefile.Field); these only ever
// read it, never mutate a Document.

func getField(doc *savefile.Document, key string) (savefile.Field, bool) {
	if doc == nil {
		return savefile.Field{}, false
	}
	return doc.Get(key)
}

func getString(doc *savefile.Document, key string) string {
	f, ok := getField(doc, key)
	if !ok {
		return ""
	}
	return f.Value
}

func getBool(doc *savefile.Document, key string) bool {
	f, ok := getField(doc, key)
	if !ok {
		return false
	}
	return f.Value == "true"
}

func getInt(doc *savefile.Document, key string) int {
	f, ok := getField(doc, key)
	if !ok || f.Value == "" {
		return 0
	}
	n, err := strconv.ParseInt(f.Value, 10, 64)
	if err != nil {
		return 0
	}
	return int(n)
}

func getFloat(doc *savefile.Document, key string) float64 {
	f, ok := getField(doc, key)
	if !ok || f.Value == "" {
		return 0
	}
	v, err := strconv.ParseFloat(f.Value, 64)
	if err != nil {
		return 0
	}
	return v
}
