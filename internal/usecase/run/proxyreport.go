package run

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// ProxyLog is the proxy's access log of run ID.
type ProxyLog struct {
	ID      sandbox.RunID
	Path    string
	Started time.Time
}

// LatestProxyLog returns the newest proxy log under toolHome, if any.
func LatestProxyLog(toolHome string) (ProxyLog, bool, error) {
	dirs, err := logging.Dirs(toolHome)
	if err != nil {
		return ProxyLog{}, false, fmt.Errorf("list the log dirs: %w", err)
	}

	for _, dir := range dirs {
		// Other commands have log dirs too
		id, err := sandbox.ParseRunID(dir.Name)
		if err != nil {
			continue
		}

		if log := newProxyLog(id, dir); log.exists() {
			return log, true, nil
		}
	}

	return ProxyLog{}, false, nil
}

// FindProxyLog returns the proxy log of run runID under toolHome.
func FindProxyLog(toolHome, runID string) (ProxyLog, error) {
	id, err := sandbox.ParseRunID(runID)
	if err != nil {
		return ProxyLog{}, err
	}

	dirs, err := logging.Dirs(toolHome)
	if err != nil {
		return ProxyLog{}, fmt.Errorf("list the log dirs: %w", err)
	}

	i := slices.IndexFunc(dirs, func(dir logging.LogDir) bool { return dir.Name == id.String() })
	if i < 0 {
		logsDir := filepath.Join(toolHome, logging.DirName)
		return ProxyLog{}, fmt.Errorf("no run %s in %s; logs are removed after log_retention_days", id, logsDir)
	}

	log := newProxyLog(id, dirs[i])
	if !log.exists() {
		return ProxyLog{}, fmt.Errorf("run %s has no proxy log, as it didn't use agentic-proxy", id)
	}

	return log, nil
}

// newProxyLog returns run id's proxy log in dir, which may not exist.
func newProxyLog(id sandbox.RunID, dir logging.LogDir) ProxyLog {
	return ProxyLog{
		ID:      id,
		Path:    filepath.Join(dir.Path, proxy.LogFileName),
		Started: dir.Started,
	}
}

// Report prints everything the proxy flagged in l's run.
func (l ProxyLog) Report() error {
	s, err := proxy.ReadSummary(l.Path)
	if err != nil {
		return fmt.Errorf("read the proxy log: %w", err)
	}

	if !s.Flagged() {
		logging.Infof("the proxy flagged nothing in run %s (%s)", l.ID, requestCount(s.Attempts))
		return nil
	}

	l.printHeader(s)
	for _, kind := range flaggedKinds(s, s.Monitor) {
		iostreams.Println()
		kind.printReport()
	}

	return nil
}

// exists reports whether l's file is there, readable or not.
func (l ProxyLog) exists() bool {
	_, err := os.Stat(l.Path)
	return !errors.Is(err, fs.ErrNotExist)
}

// printHeader prints which run s is about and where its log is.
func (l ProxyLog) printHeader(s proxy.Summary) {
	mode := ""
	if s.Monitor {
		mode = ", monitor mode"
	}

	started := l.Started.Format(time.DateTime)
	iostreams.Println(fmt.Sprintf("run %s, started %s, %s%s", l.ID, started, requestCount(s.Attempts), mode))
	iostreams.Println("log: " + l.Path)
}

// printReport prints k's hosts, most hits first, and its hint.
func (k proxyKind) printReport() {
	iostreams.Println(fmt.Sprintf("%s (%d)", k.title, k.hosts.Count))

	hosts := k.hosts.ByHits()
	width := len(strconv.Itoa(hosts[0].Hits))
	for _, host := range hosts {
		iostreams.Println(fmt.Sprintf("  %*d  %s", width, host.Hits, host.Host))
	}

	if k.hosts.Truncated {
		iostreams.Println("  and more, see the log")
	}

	if k.hint != "" {
		iostreams.Println()
		iostreams.Println("  " + capitalize(k.hint))
	}
}

// requestCount returns n with its noun.
func requestCount(n int) string {
	if n == 1 {
		return "1 request"
	}

	return fmt.Sprintf("%d requests", n)
}

// capitalize returns s with its first ASCII letter in upper case.
func capitalize(s string) string {
	return strings.ToUpper(s[:1]) + s[1:]
}
