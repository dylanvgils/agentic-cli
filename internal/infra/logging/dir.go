package logging

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

// DirName is the subdirectory under $AGENTIC_HOME holding one dated log dir per run or command.
const DirName = "logs"

// logTimeLayout stamps a log dir with its local start time.
const logTimeLayout = "20060102-150405"

// logDirPattern matches Dir names, capturing the start time and name.
var logDirPattern = regexp.MustCompile(`^(\d{8}-\d{6})-(.+)$`)

// LogDir is the log dir of a run or command.
type LogDir struct {
	Path    string
	Name    string
	Started time.Time
}

// Dir returns the log dir of name (a run ID or command), started at start, under home.
func Dir(home, name string, start time.Time) string {
	dirName := start.Format(logTimeLayout) + "-" + name
	return filepath.Join(home, DirName, dirName)
}

// Dirs returns the log dirs under home, newest first.
func Dirs(home string) ([]LogDir, error) {
	dir := filepath.Join(home, DirName)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	dirs := logDirs(dir, entries)
	slices.SortStableFunc(dirs, func(a, b LogDir) int { return b.Started.Compare(a.Started) })
	return dirs, nil
}

// Prune removes the log dirs and loose log files under home older than maxAge (<= 0 removes all), ignoring errors.
func Prune(home string, maxAge time.Duration) {
	dir := filepath.Join(home, DirName)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	cutoff := time.Now().Add(-maxAge)
	for _, entry := range entries {
		started, ok := logEntryTime(entry)
		if !ok || (maxAge > 0 && started.After(cutoff)) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		_ = os.RemoveAll(path)
	}
}

// logDirs returns the log dirs among the entries of dir.
func logDirs(dir string, entries []os.DirEntry) []LogDir {
	var dirs []LogDir
	for _, entry := range entries {
		name, started, ok := parseDirName(entry.Name())
		if !ok || !entry.IsDir() {
			continue
		}

		dirs = append(dirs, LogDir{
			Path:    filepath.Join(dir, entry.Name()),
			Name:    name,
			Started: started,
		})
	}

	return dirs
}

// logEntryTime returns a log dir's start time from its name or a loose file's mtime; false for anything else.
func logEntryTime(entry os.DirEntry) (time.Time, bool) {
	if !entry.IsDir() {
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return time.Time{}, false
		}
		return info.ModTime(), true
	}

	_, started, ok := parseDirName(entry.Name())
	return started, ok
}

// parseDirName returns the name and start time in a log dir's name.
func parseDirName(dirName string) (string, time.Time, bool) {
	m := logDirPattern.FindStringSubmatch(dirName)
	if m == nil {
		return "", time.Time{}, false
	}

	started, err := time.ParseInLocation(logTimeLayout, m[1], time.Local)
	return m[2], started, err == nil
}
