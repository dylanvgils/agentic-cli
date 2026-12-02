//go:build integration

package perf

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/test/integration/platform"
	"github.com/stretchr/testify/require"
)

const (
	// upstreamHost is the fake upstream's alias on agentic-net, the proxy's egress network.
	upstreamHost = "upstream.perf.test"

	// publicHost is the internet host of the public scenarios, also reachable by msb's native rules.
	publicHost = "example.org"

	// sectionMarker starts a load's output in a script running several.
	sectionMarker = "== "

	// textColumns is how many leading report columns hold text; the rest are numbers.
	textColumns = 2
)

// reportHeader names the report's columns.
var reportHeader = []string{
	"scenario",
	"load",
	"p50 ms",
	"p99 ms",
	"req/s",
	"failed",
}

// load is a batch of HTTPS GETs from curl.
type load struct {
	requests    int
	concurrency int
	newConns    bool // a new HTTP/1.1 connection (a new tunnel) per request, else kept alive, h2 where offered
}

// result is what a load measured.
type result struct {
	p50, p99 time.Duration // time to first byte
	perSec   float64
	failed   int
}

// report collects result rows and logs them as a markdown table when the test ends.
type report struct {
	t     *testing.T
	mutex sync.Mutex
	rows  [][]string // cells, without the header
}

// name labels l in a table row and its script section.
func (l load) name() string {
	conns := "keep-alive"
	if l.newConns {
		conns = "new-conn"
	}
	return fmt.Sprintf("%d x%d %s", l.requests, l.concurrency, conns)
}

// script returns sh that runs l against url and prints a ttfb= line per request and the wall time in ns.
func (l load) script(url string) string {
	closeHeader := ""
	if l.newConns {
		closeHeader = " --http1.1 -H 'Connection: close'" // h2 ignores Connection and multiplexes
	}
	// -k: the upstream's identity isn't under test
	return fmt.Sprintf(
		"echo '%s%s'; start=$(date +%%s%%N); "+
			"curl -sk -Z --parallel-immediate --parallel-max %d%s -o /dev/null -w 'ttfb=%%{time_starttransfer} code=%%{http_code}\\n' '%s?[1-%d]'; "+
			"echo wall=$(( $(date +%%s%%N) - start ))",
		sectionMarker, l.name(), l.concurrency, closeHeader, url, l.requests,
	)
}

// newReport returns a report logging its table once t ends.
func newReport(t *testing.T) *report {
	r := &report{t: t}
	t.Cleanup(r.log)
	return r
}

// run runs every load against url with exec, in one script, and adds a row per load for scenario.
func (r *report) run(t *testing.T, scenario, url string, loads []load, exec func(script string) string) {
	t.Helper()
	scripts := make([]string, len(loads))
	for i, l := range loads {
		scripts[i] = l.script(url)
	}

	out := exec(strings.Join(scripts, "; "))

	for _, l := range loads {
		res := parseSection(t, out, l.name())
		r.add(scenario, l, res)
	}
}

// add records one row.
func (r *report) add(scenario string, l load, res result) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.rows = append(r.rows, []string{
		scenario,
		l.name(),
		fmt.Sprintf("%.1f", millis(res.p50)),
		fmt.Sprintf("%.1f", millis(res.p99)),
		fmt.Sprintf("%.0f", res.perSec),
		strconv.Itoa(res.failed),
	})
}

// log logs the table.
func (r *report) log() {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if len(r.rows) == 0 {
		return
	}
	r.t.Log("\n" + markdownTable(reportHeader, r.rows))
}

// markdownTable renders header and rows as a markdown table padded to align in a terminal: the first textColumns
// columns left-aligned, the numbers after them right-aligned.
func markdownTable(header []string, rows [][]string) string {
	widths := make([]int, len(header))
	for _, row := range append([][]string{header}, rows...) {
		for i, cell := range row {
			widths[i] = max(widths[i], len(cell))
		}
	}

	line := func(cells []string) string {
		padded := make([]string, len(cells))
		for i, cell := range cells {
			if i < textColumns {
				padded[i] = fmt.Sprintf("%-*s", widths[i], cell)
			} else {
				padded[i] = fmt.Sprintf("%*s", widths[i], cell)
			}
		}
		return "| " + strings.Join(padded, " | ") + " |"
	}

	rule := make([]string, len(header))
	for i, width := range widths {
		if i < textColumns {
			rule[i] = strings.Repeat("-", width)
		} else {
			rule[i] = strings.Repeat("-", width-1) + ":"
		}
	}

	lines := []string{line(header), line(rule)}
	for _, row := range rows {
		lines = append(lines, line(row))
	}
	return strings.Join(lines, "\n")
}

// startUpstream starts the fake upstream on agentic-net as upstreamHost.
func startUpstream(t *testing.T) {
	t.Helper()
	platform.FakeContainer(t).
		OnNetwork("agentic-net").
		WithAlias(upstreamHost).
		ServingUpstream().
		Create()
}

// direct runs script in a test tool container on network, without agentic or a proxy: the baseline.
func direct(t *testing.T, network string) func(script string) string {
	return func(script string) string {
		t.Helper()
		// The image bakes in the run's proxy env; empty values turn it off
		args := []string{"run", "--rm", "--entrypoint", ""}
		for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
			args = append(args, "--env", name+"=")
		}
		if network != "" {
			args = append(args, "--network", network)
		}
		args = append(args, platform.ToolImage, "sh", "-c", script)
		return platform.Docker(t, args...)
	}
}

// microsandbox reports whether msb runs are available.
func microsandbox() bool {
	return slices.ContainsFunc(platform.Runtimes(), func(rt platform.Runtime) bool { return !rt.Docker() })
}

// parseSection returns the result of the load named name in out.
func parseSection(t *testing.T, out, name string) result {
	t.Helper()
	_, section, found := strings.Cut(out, sectionMarker+name+"\n")
	require.True(t, found, "no output for load %q:\n%s", name, out)
	section, _, _ = strings.Cut(section, sectionMarker)

	var ttfbs []time.Duration
	var res result
	var wall time.Duration
	for line := range strings.Lines(section) {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "ttfb="):
			fields := strings.Fields(line)
			seconds, err := strconv.ParseFloat(strings.TrimPrefix(fields[0], "ttfb="), 64)
			require.NoError(t, err)
			if len(fields) < 2 || fields[1] != "code=200" {
				res.failed++
				continue
			}
			ttfbs = append(ttfbs, time.Duration(seconds*float64(time.Second)))
		case strings.HasPrefix(line, "wall="):
			ns, err := strconv.ParseInt(strings.TrimPrefix(line, "wall="), 10, 64)
			require.NoError(t, err)
			wall = time.Duration(ns)
		}
	}
	require.NotEmpty(t, ttfbs, "no successful requests for load %q:\n%s", name, section)

	slices.Sort(ttfbs)
	res.p50 = ttfbs[(len(ttfbs)-1)*50/100]
	res.p99 = ttfbs[(len(ttfbs)-1)*99/100]
	if wall > 0 {
		res.perSec = float64(len(ttfbs)) / wall.Seconds()
	}
	return res
}

// millis returns d in milliseconds.
func millis(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000
}
