package run

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newRunID is the ID of a run after testRunID.
const newRunID = "ba9876543210"

func TestLatestProxyLog(t *testing.T) {
	start := time.Date(2027, 1, 2, 9, 5, 11, 0, time.Local)

	t.Run("finds the newest run that has a proxy log", func(t *testing.T) {
		// Arrange
		toolHome := t.TempDir()
		writeRunLog(t, toolHome, testRunID.String(), start, "{}")
		path := writeRunLog(t, toolHome, newRunID, start.Add(time.Hour), "{}")
		writeRunLog(t, toolHome, "aaaaaaaaaaaa", start.Add(2*time.Hour))
		writeRunLog(t, toolHome, "build", start.Add(3*time.Hour), "{}")

		// Act
		log, found, err := LatestProxyLog(toolHome)

		// Assert
		require.NoError(t, err)
		assert.True(t, found)
		assert.Equal(t, ProxyLog{
			ID:      newRunID,
			Path:    path,
			Started: start.Add(time.Hour),
		}, log)
	})

	t.Run("finds nothing without logs", func(t *testing.T) {
		// Act
		_, found, err := LatestProxyLog(t.TempDir())

		// Assert
		require.NoError(t, err)
		assert.False(t, found)
	})
}

func TestFindProxyLog(t *testing.T) {
	start := time.Date(2027, 1, 2, 9, 5, 11, 0, time.Local)
	toolHome := t.TempDir()
	path := writeRunLog(t, toolHome, testRunID.String(), start, "{}")
	writeRunLog(t, toolHome, newRunID, start.Add(time.Hour))

	t.Run("finds the run by its ID", func(t *testing.T) {
		// Act
		log, err := FindProxyLog(toolHome, testRunID.String())

		// Assert
		require.NoError(t, err)
		assert.Equal(t, ProxyLog{
			ID:      testRunID,
			Path:    path,
			Started: start,
		}, log)
	})

	for _, tc := range []struct {
		name  string
		runID string
		want  string
	}{
		{
			name:  "refuses an invalid ID",
			runID: "../0123456789ab",
			want:  `invalid run id "../0123456789ab"`,
		},
		{
			name:  "refuses part of an ID",
			runID: "012345",
			want:  `invalid run id "012345"`,
		},
		{
			name:  "an unknown run names the searched dir",
			runID: "aaaaaaaaaaaa",
			want: "no run aaaaaaaaaaaa in " + filepath.Join(toolHome, logging.DirName) +
				"; logs are removed after log_retention_days",
		},
		{
			name:  "a run without a proxy log didn't use agentic-proxy",
			runID: newRunID,
			want:  "run ba9876543210 has no proxy log, as it didn't use agentic-proxy",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			_, err := FindProxyLog(toolHome, tc.runID)

			// Assert
			assert.EqualError(t, err, tc.want)
		})
	}
}

func TestProxyLog_Report(t *testing.T) {
	for _, tc := range []struct {
		name  string
		first string
		want  string
	}{
		{
			name:  "reports every kind in enforce mode, credentials first",
			first: `{"host":"api.example.test","decision":"allow","enforced":true}`,
			want:  "report-enforce.txt",
		},
		{
			name:  "says what monitor mode would block",
			first: `{"host":"api.example.test","decision":"allow","enforced":false}`,
			want:  "report-monitor.txt",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			lines := []string{
				tc.first,
				`{"host":"localhost","decision":"deny","enforced":true,"reason":"blocked-address"}`,
				`{"host":"pull.example.test","decision":"deny","enforced":true,"intercepted":true,"method":"PUT","reason":"pull-only"}`,
				`{"host":"raw.example.test","path":"/other","decision":"deny","enforced":true,"intercepted":true,"reason":"path-blocked"}`,
				`{"host":"stats.example.test","port":"443","decision":"deny","enforced":true}`,
			}
			for range 10 {
				lines = append(lines, `{"host":"logs.example.test","port":"443","decision":"deny","enforced":true}`)
			}
			lines = append(lines,
				`{"host":"registry.example.test","decision":"allow","enforced":true,"intercepted":true,"reason":"no-login"}`,
				`{"host":"sonar.example.test","decision":"allow","enforced":true,"intercepted":true,"reason":"no-placeholder"}`,
				`{"host":"cdn.example.test","decision":"deny","enforced":true,"reason":"sni-mismatch"}`,
				`{"host":"key.example.test","decision":"deny","enforced":true,"intercepted":true,"reason":"foreign-credential"}`,
			)
			path := writeProxyLog(t, lines...)
			log := testProxyLog(path)
			out := iostreamstest.StubOut(t)

			// Act
			err := log.Report()

			// Assert
			require.NoError(t, err)
			got := strings.ReplaceAll(out.String(), path, "/example/proxy.jsonl")
			assertGolden(t, filepath.Join("proxylog", tc.want), got)
		})
	}

	t.Run("nothing flagged says so", func(t *testing.T) {
		// Arrange
		path := writeProxyLog(t, `{"host":"api.example.test","decision":"allow","enforced":true}`)
		log := testProxyLog(path)
		buf := iostreamstest.StubCombined(t)

		// Act
		err := log.Report()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "agentic: the proxy flagged nothing in run 0123456789ab (1 request)\n", buf.String())
	})

	t.Run("an unreadable log is an error", func(t *testing.T) {
		// Arrange
		path := filepath.Join(t.TempDir(), "absent.jsonl")
		_, openErr := os.Open(path)
		log := testProxyLog(path)
		buf := iostreamstest.StubCombined(t)

		// Act
		err := log.Report()

		// Assert
		require.EqualError(t, err, "read the proxy log: "+openErr.Error())
		assert.Empty(t, buf.String())
	})
}

func Test_proxyKind_printReport(t *testing.T) {
	// Arrange
	hosts := hostCount("a.example.test", 2)
	hosts.Count = 3
	hosts.Truncated = true
	kind := proxyKind{
		title: "Hosts",
		hosts: hosts,
	}
	out := iostreamstest.StubOut(t)

	// Act
	kind.printReport()

	// Assert
	assert.Equal(t, "Hosts (3)\n  2  a.example.test\n  and more, see the log\n", out.String())
}

// testProxyLog returns the log at path of run testRunID.
func testProxyLog(path string) ProxyLog {
	return ProxyLog{
		ID:      testRunID,
		Path:    path,
		Started: time.Date(2027, 1, 2, 9, 5, 11, 0, time.Local),
	}
}
