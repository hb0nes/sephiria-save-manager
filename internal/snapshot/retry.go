package snapshot

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// retryDelays are the fixed backoff delays Take waits between read
// attempts on a file locked by the game (a Windows sharing violation),
// per the build spec's Phase D spec. The first attempt happens
// immediately; these four delays precede the four retries that follow it,
// five attempts total.
var retryDelays = []time.Duration{
	20 * time.Millisecond,
	50 * time.Millisecond,
	120 * time.Millisecond,
	300 * time.Millisecond,
}

// Windows sharing-violation errno values. These are plain numeric
// constants, not behind a Windows build tag: checking whether an
// arbitrary error happens to carry one of these codes is harmless on
// every platform, since it simply never matches off Windows.
const (
	errnoSharingViolation syscall.Errno = 32 // ERROR_SHARING_VIOLATION
	errnoLockViolation    syscall.Errno = 33 // ERROR_LOCK_VIOLATION
)

// isSharingViolation reports whether err indicates a file couldn't be
// read because another process -- the game, mid-write -- has it open:
// either a generic fs.ErrPermission or, on Windows, the specific
// ERROR_SHARING_VIOLATION / ERROR_LOCK_VIOLATION errno.
func isSharingViolation(err error) bool {
	if errors.Is(err, fs.ErrPermission) {
		return true
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno == errnoSharingViolation || errno == errnoLockViolation
	}
	return false
}

// readFileWithRetry reads path, retrying with retryDelays' backoff on a
// sharing violation. Any other read failure (the file doesn't exist, an
// unrelated permission error, ...) returns immediately without retrying.
// If every attempt still fails on a sharing violation, it returns an
// *ErrFileLocked ready for the UI to render directly.
func readFileWithRetry(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		return data, nil
	}
	if !isSharingViolation(err) {
		return nil, fmt.Errorf("snapshot: reading %s: %w", path, err)
	}
	lastErr := err

	for _, delay := range retryDelays {
		time.Sleep(delay)
		data, err := os.ReadFile(path)
		if err == nil {
			return data, nil
		}
		if !isSharingViolation(err) {
			return nil, fmt.Errorf("snapshot: reading %s: %w", path, err)
		}
		lastErr = err
	}

	return nil, &ErrFileLocked{FileName: filepath.Base(path), Path: path, Err: lastErr}
}
