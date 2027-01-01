package jobflow

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// LockSchemaVersion is the lock file's version.
const LockSchemaVersion = "tei.reference.job-workflow.lock/v0"

// RunLock is one claim on a schedule's state directory. The lock is a file
// created with O_EXCL: two processes cannot both create it, and a stale lock
// (older than the declared threshold) is named rather than silently stolen.
type RunLock struct {
	SchemaVersion string    `json:"schemaVersion"`
	RunKey        string    `json:"runKey"`
	PID           int       `json:"pid"`
	Host          string    `json:"hostname"`
	CreatedAt     time.Time `json:"createdAt"`
	Path          string    `json:"-"`
}

// AcquireLock takes the lock in stateDir. A lock that exists but is older than
// staleAfter is removed and reported through stale; an existing fresh lock is
// returned as held, which the scheduler reports as an overlapping occurrence.
func AcquireLock(stateDir, runKey string, staleAfter time.Duration) (lock RunLock, held bool, stale bool, err error) {
	if stateDir == "" {
		return RunLock{}, false, false, fmt.Errorf("a state directory is required to take the run lock")
	}
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return RunLock{}, false, false, fmt.Errorf("create the state directory: %w", err)
	}
	return AcquireLockFile(filepath.Join(stateDir, "jobflow.lock"), runKey, staleAfter)
}

// AcquireLockFile takes a lock at an explicit path. It is used for the
// run-level lock as well as the schedule lock, so two concurrent resumes of the
// same journal cannot both choose the same attempt directory.
func AcquireLockFile(path, runKey string, staleAfter time.Duration) (lock RunLock, held bool, stale bool, err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return RunLock{}, false, false, fmt.Errorf("create the lock directory: %w", err)
	}
	host, _ := os.Hostname()
	candidate := RunLock{
		SchemaVersion: LockSchemaVersion,
		RunKey:        runKey,
		PID:           os.Getpid(),
		Host:          host,
		CreatedAt:     time.Now(),
		Path:          path,
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if !os.IsExist(err) {
			return RunLock{}, false, false, fmt.Errorf("create the lock: %w", err)
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return RunLock{}, true, false, fmt.Errorf("read the existing lock: %w", readErr)
		}
		var existing RunLock
		if decodeErr := json.Unmarshal(raw, &existing); decodeErr != nil {
			// An unreadable lock is not stolen: it may be another runner's.
			return RunLock{}, true, false, fmt.Errorf("the existing lock is unreadable: %w", decodeErr)
		}
		if staleAfter <= 0 || time.Since(existing.CreatedAt) < staleAfter {
			return RunLock{}, true, false, nil
		}
		// Move the stale lock out of the way before creating the new one. A
		// remove-then-create window lets two processes remove each other's
		// fresh lock; a rename is won by exactly one of them.
		tombstone := path + ".stale." + fmt.Sprint(os.Getpid())
		if renameErr := os.Rename(path, tombstone); renameErr != nil {
			return RunLock{}, true, false, nil
		}
		defer os.Remove(tombstone)
		file, err = os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return RunLock{}, true, false, fmt.Errorf("create the lock after removing a stale one: %w", err)
		}
		stale = true
	}
	defer file.Close()
	encoded, err := json.MarshalIndent(candidate, "", "  ")
	if err != nil {
		return RunLock{}, false, stale, fmt.Errorf("encode the lock: %w", err)
	}
	encoded = append(encoded, '\n')
	if _, err := file.Write(encoded); err != nil {
		os.Remove(path)
		return RunLock{}, false, stale, fmt.Errorf("write the lock: %w", err)
	}
	if err := file.Sync(); err != nil {
		os.Remove(path)
		return RunLock{}, false, stale, fmt.Errorf("sync the lock: %w", err)
	}
	return candidate, false, stale, nil
}

// Release removes the lock only if it is the one this process took. A lock
// rewritten by another process is not deleted.
func (l RunLock) Release() error {
	if l.Path == "" {
		return nil
	}
	raw, err := os.ReadFile(l.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var existing RunLock
	if err := json.Unmarshal(raw, &existing); err != nil {
		return nil
	}
	if existing.PID != l.PID || !existing.CreatedAt.Equal(l.CreatedAt) {
		return nil
	}
	return os.Remove(l.Path)
}
