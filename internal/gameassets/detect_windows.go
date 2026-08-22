// This file (detect_windows.go) implements game-folder detection for
// Windows, the only platform Sephiria and this manager run on. See
// detect_other.go for the non-Windows stub that keeps the rest of the
// package (and `go vet ./...`) buildable on any GOOS.
package gameassets

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// DetectGameFolder looks for an installed copy of Sephiria via Steam's
// library folders: HKCU\Software\Valve\Steam\SteamPath names the main
// Steam install, whose steamapps\libraryfolders.vdf lists every library
// root (including the main one) a game could be installed under.
//
// found is the first steamapps\common\Sephiria candidate that passes
// ValidateGameFolder, or "" if none did. candidates lists every
// steamapps\common\Sephiria that exists on disk, valid or not, so the
// wizard can show what else it tried when the automatic pick is wrong
// or nothing validated.
func DetectGameFolder() (found string, candidates []string) {
	steamPath, err := readSteamPath()
	if err != nil {
		return "", nil
	}
	for _, root := range libraryRoots(steamPath) {
		candidate := filepath.Join(root, "steamapps", "common", "Sephiria")
		info, statErr := os.Stat(candidate)
		if statErr != nil || !info.IsDir() {
			continue
		}
		candidates = append(candidates, candidate)
		if found == "" {
			if _, err := ValidateGameFolder(candidate); err == nil {
				found = candidate
			}
		}
	}
	return found, candidates
}

// readSteamPath reads Steam's own install location out of the registry.
func readSteamPath() (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE)
	if err != nil {
		return "", fmt.Errorf("gameassets: opening Steam registry key: %w", err)
	}
	defer k.Close()
	path, _, err := k.GetStringValue("SteamPath")
	if err != nil {
		return "", fmt.Errorf("gameassets: reading SteamPath: %w", err)
	}
	return path, nil
}

// vdfPathRe matches one `"path"  "..."` entry in Valve's KeyValues text
// format, capturing the (possibly backslash-escaped) value. A full VDF
// parser is unwarranted for reading one field out of a file this
// package never writes.
var vdfPathRe = regexp.MustCompile(`"path"\s*"((?:[^"\\]|\\.)*)"`)

// libraryRoots parses steamPath's steamapps\libraryfolders.vdf for
// every Steam library root, always including steamPath itself first
// (Steam's own install is a library root even when the file omits it,
// or is missing or unreadable, in which case steamPath is the only
// candidate returned).
func libraryRoots(steamPath string) []string {
	roots := []string{steamPath}
	data, err := os.ReadFile(filepath.Join(steamPath, "steamapps", "libraryfolders.vdf"))
	if err != nil {
		return roots
	}
	for _, m := range vdfPathRe.FindAllStringSubmatch(string(data), -1) {
		p := strings.ReplaceAll(m[1], `\\`, `\`)
		if p != "" && p != steamPath {
			roots = append(roots, p)
		}
	}
	return roots
}
