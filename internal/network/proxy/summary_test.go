package proxy

import (
	"bufio"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHostCount_ByHits(t *testing.T) {
	// Arrange
	hosts := []HostHits{
		{
			Host: "a.example.test",
			Hits: 1,
		},
		{
			Host: "b.example.test",
			Hits: 3,
		},
		{
			Host: "c.example.test",
			Hits: 1,
		},
	}
	count := HostCount{Hosts: slices.Clone(hosts)}

	// Act
	sorted := count.ByHits()

	// Assert
	assert.Equal(t, []HostHits{hosts[1], hosts[0], hosts[2]}, sorted)
	assert.Equal(t, hosts, count.Hosts, "the stored order stays")
}

func Test_HostCount_add(t *testing.T) {
	t.Run("counts hits per host in first-seen order", func(t *testing.T) {
		// Arrange
		var count HostCount

		// Act
		count.add("b.example.test", 1)
		count.add("a.example.test", 2)
		count.add("b.example.test", 1)

		// Assert
		assert.Equal(t, []HostHits{
			{
				Host: "b.example.test",
				Hits: 2,
			},
			{
				Host: "a.example.test",
				Hits: 2,
			},
		}, count.Hosts)
		assert.Equal(t, 4, count.Count)
		assert.False(t, count.Truncated)
	})

	t.Run("past the limit only stored hosts get hits", func(t *testing.T) {
		// Arrange
		var count HostCount
		for i := range maxStoredHosts {
			count.add(fmt.Sprintf("%d.example.test", i), 1)
		}
		require.False(t, count.Truncated)

		// Act
		count.add("new.example.test", 1)
		count.add("0.example.test", 1)

		// Assert
		assert.Len(t, count.Hosts, maxStoredHosts)
		assert.Equal(t, 2, count.Hosts[0].Hits)
		assert.Equal(t, maxStoredHosts+2, count.Count)
		assert.True(t, count.Truncated)
	})
}

func Test_Summary_Flagged(t *testing.T) {
	cases := map[string]struct {
		summary Summary
		want    bool
	}{
		"only attempts": {Summary{Attempts: 3}, false},
		"denied":        {Summary{Denied: HostCount{Count: 1}}, true},
		"paths":         {Summary{Paths: HostCount{Count: 1}}, true},
		"pushes":        {Summary{Pushes: HostCount{Count: 1}}, true},
		"foreign":       {Summary{Foreign: HostCount{Count: 1}}, true},
		"refused":       {Summary{Refused: HostCount{Count: 1}}, true},
		"mismatched":    {Summary{Mismatched: HostCount{Count: 1}}, true},
		"missed":        {Summary{Missed: HostCount{Count: 1}}, true},
		"no login":      {Summary{NoLogin: HostCount{Count: 1}}, true},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// Act
			got := c.summary.Flagged()

			// Assert
			assert.Equal(t, c.want, got)
		})
	}
}

func Test_Entry_repeatsAttempt(t *testing.T) {
	cases := map[string]struct {
		entry Entry
		want  bool
	}{
		"intercepted tunnel":             {Entry{Intercepted: true}, false},
		"failed request inside a tunnel": {Entry{Intercepted: true, Reason: ReasonUpstreamFailed}, true},
		"missed placeholder":             {Entry{Intercepted: true, Reason: ReasonNoPlaceholder}, true},
		"failed plain tunnel":            {Entry{Reason: ReasonUpstreamFailed}, false},
		"monitor mode path verdict":      {Entry{Reason: ReasonPathBlocked}, true},
		"monitor mode foreign verdict":   {Entry{Reason: ReasonForeignCredential}, true},
		"pull-only refusal":              {Entry{Reason: ReasonPullOnly, Enforced: true}, false},
		"enforced path block":            {Entry{Reason: ReasonPathBlocked, Enforced: true}, false},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// Act
			got := c.entry.repeatsAttempt()

			// Assert
			assert.Equal(t, c.want, got)
		})
	}
}

func Test_Entry_allowable(t *testing.T) {
	for _, tc := range []struct {
		name  string
		entry Entry
		want  bool
	}{
		{
			name:  "a denied name",
			entry: Entry{Host: "a.example.test", Port: "443", Decision: DecisionDeny},
			want:  true,
		},
		{
			name:  "an allowed name",
			entry: Entry{Host: "a.example.test", Port: "443", Decision: DecisionAllow},
		},
		{
			name:  "another port",
			entry: Entry{Host: "a.example.test", Port: "8443", Decision: DecisionDeny},
		},
		{
			name:  "a local name",
			entry: Entry{Host: "nas", Port: "443", Decision: DecisionDeny},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := tc.entry.allowable()

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

func Test_isPublicName(t *testing.T) {
	for _, tc := range []struct {
		name string
		host string
		want bool
	}{
		{name: "a public name", host: "a.example.test", want: true},
		{name: "a local word inside a public name", host: "a.local.example.test", want: true},
		{name: "an IP", host: "192.0.2.1"},
		{name: "a single label", host: "nas"},
		{name: "a local suffix", host: "host.docker.internal"},
		{name: "a local suffix in capitals", host: "NAS.LAN"},
		{name: "a name that could break out of the line", host: `b"]#`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := isPublicName(tc.host)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

func Test_loginTracker_missing(t *testing.T) {
	const host = "registry.example.test"
	refused := Entry{Host: host, Reason: ReasonNoLogin}
	login := Entry{Host: host, Event: EventLogin}
	closing := Entry{Host: host, Event: EventClose, Reason: ReasonNoLogin}

	for _, tc := range []struct {
		name    string
		entries []Entry
		want    int
	}{
		{
			name:    "a registry that never got its login counts",
			entries: []Entry{refused},
			want:    1,
		},
		{
			name:    "a login after the refusal clears it",
			entries: []Entry{refused, login},
		},
		{
			name:    "a login before the refusal clears it",
			entries: []Entry{login, refused},
		},
		{
			name:    "a closing entry isn't counted again",
			entries: []Entry{refused, closing},
			want:    1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			logins := newLoginTracker()
			for _, entry := range tc.entries {
				logins.add(entry)
			}

			// Act
			missing := logins.missing()

			// Assert
			assert.Equal(t, tc.want, missing.Count)
		})
	}
}

func Test_loginTracker_add(t *testing.T) {
	// Arrange
	logins := newLoginTracker()

	// Act
	for range 5 {
		logins.add(Entry{Host: "registry.example.test", Reason: ReasonNoLogin})
	}

	// Assert
	assert.Equal(t, []string{"registry.example.test"}, logins.refused)
	assert.Equal(t, 5, logins.missing().Count)
}

func TestReadSummary(t *testing.T) {
	t.Run("collects unique denied hosts in first-seen order and their total", func(t *testing.T) {
		// Arrange
		path := writeAccessLog(t,
			`{"host":"api.anthropic.com","decision":"allow"}`,
			`{"host":"evil.com","decision":"deny"}`,
			`{"host":"evil.com","decision":"deny"}`,
			`{"host":"tracker.net","port":"443","decision":"deny"}`,
		)

		// Act
		summary, err := ReadSummary(path)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"evil.com", "tracker.net"}, summary.Denied.Names())
		assert.Equal(t, []string{"tracker.net"}, summary.Allowable.Names(), "only hosts to suggest")
		assert.Equal(t, 3, summary.Denied.Count)
		assert.Equal(t, 4, summary.Attempts)
	})

	t.Run("sorts each entry into one kind", func(t *testing.T) {
		// Arrange
		path := writeAccessLog(t,
			`{"host":"down.example.test","decision":"deny","reason":"upstream-failed"}`,
			`{"host":"local.example.test","decision":"deny","reason":"blocked-address"}`,
			`{"host":"cdn.example.test","decision":"deny","reason":"sni-mismatch"}`,
			`{"host":"api.example.test","decision":"deny","intercepted":true,"reason":"no-placeholder"}`,
			`{"host":"registry.example.test","decision":"allow","intercepted":true,"reason":"no-login"}`,
			`{"host":"raw.example.test","decision":"deny","intercepted":true,"path":"/other","reason":"path-blocked"}`,
			`{"host":"pull.example.test","decision":"deny","intercepted":true,"method":"POST","path":"/service/token","reason":"pull-only"}`,
			`{"host":"pull.example.test","decision":"deny","intercepted":true,"method":"PUT","path":"/v2/app","reason":"pull-only"}`,
			`{"host":"key.example.test","decision":"deny","intercepted":true,"reason":"foreign-credential"}`,
		)

		// Act
		summary, err := ReadSummary(path)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{
			"down.example.test",
		}, summary.Denied.Names(), "a denied host whose upstream failed in monitor mode still counts")
		assert.Equal(t, []string{"raw.example.test/other"}, summary.Paths.Names())
		assert.Equal(t, []string{"pull.example.test"}, summary.Pushes.Names())
		assert.Equal(t, 1, summary.Pushes.Count, "docker's login attempt isn't a push")
		assert.Equal(t, []string{"key.example.test"}, summary.Foreign.Names())
		assert.Equal(t, []string{"local.example.test"}, summary.Refused.Names())
		assert.Equal(t, []string{"cdn.example.test"}, summary.Mismatched.Names())
		assert.Equal(t, []string{"api.example.test"}, summary.Missed.Names())
		assert.Equal(t, []string{"registry.example.test"}, summary.NoLogin.Names())
		assert.Equal(t, 3, summary.Attempts, "entries that repeat an attempt aren't counted")
	})

	t.Run("refused pushes count one attempt each in monitor mode", func(t *testing.T) {
		// Arrange
		path := writeAccessLog(t,
			`{"host":"pull.example.test","decision":"allow","enforced":false,"intercepted":true}`,
			`{"host":"pull.example.test","decision":"deny","enforced":true,"intercepted":true,"method":"PUT","path":"/v2/app","reason":"pull-only"}`,
			`{"host":"pull.example.test","decision":"deny","enforced":true,"method":"PUT","path":"/v2/app","reason":"pull-only"}`,
			`{"host":"pull.example.test","decision":"deny","enforced":true,"reason":"pull-only"}`,
		)

		// Act
		summary, err := ReadSummary(path)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, 3, summary.Pushes.Count)
		assert.Equal(t, 3, summary.Attempts, "a decrypted tunnel, a plain HTTP request and a refused tunnel")
	})

	t.Run("closing and login entries count as nothing", func(t *testing.T) {
		// Arrange
		path := writeAccessLog(t,
			`{"host":"evil.com","decision":"deny"}`,
			`{"event":"close","host":"evil.com","decision":"deny"}`,
			`{"event":"login","host":"registry.example.test","decision":"allow","intercepted":true}`,
		)

		// Act
		summary, err := ReadSummary(path)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, 1, summary.Denied.Count)
		assert.Equal(t, 1, summary.Attempts)
	})

	t.Run("hosts are made safe to print", func(t *testing.T) {
		// Arrange
		path := writeAccessLog(t, `{"host":"evil\u202e.test","decision":"deny"}`)

		// Act
		summary, err := ReadSummary(path)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{`"evil\u202e.test"`}, summary.Denied.Names())
	})

	t.Run("skips lines it can't parse", func(t *testing.T) {
		// Arrange
		path := writeAccessLog(t, `not json`, `{"host":"evil.com","decision":"deny"}`)

		// Act
		summary, err := ReadSummary(path)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, 1, summary.Denied.Count)
		assert.Equal(t, 1, summary.Attempts)
	})

	t.Run("a missing log is an error", func(t *testing.T) {
		// Act
		_, err := ReadSummary(filepath.Join(t.TempDir(), "absent.jsonl"))

		// Assert
		assert.ErrorIs(t, err, fs.ErrNotExist)
	})

	t.Run("a failed read returns what came before it", func(t *testing.T) {
		// Arrange
		tooLong := strings.Repeat("a", bufio.MaxScanTokenSize)
		path := writeAccessLog(t, `{"host":"evil.example.test","decision":"deny"}`, tooLong)

		// Act
		summary, err := ReadSummary(path)

		// Assert
		require.ErrorIs(t, err, bufio.ErrTooLong)
		assert.Equal(t, 1, summary.Denied.Count)
	})

	for _, tc := range []struct {
		name string
		last string
		want bool
	}{
		{
			name: "an unenforced entry means monitor mode",
			last: `{"decision":"allow","enforced":false}`,
			want: true,
		},
		{name: "only enforced entries mean enforce mode", last: `{"decision":"allow","enforced":true}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			path := writeAccessLog(t, `{"decision":"deny","enforced":true}`, tc.last)

			// Act
			summary, err := ReadSummary(path)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, summary.Monitor)
		})
	}
}

func TestReadSummary_longValues(t *testing.T) {
	const length = 70_000

	for _, tc := range []struct {
		name   string
		target string
		want   string
	}{
		{
			name:   "a long host",
			target: strings.Repeat("a", length) + ":443",
			want:   strings.Repeat("a", maxLoggedHost) + "...",
		},
		{
			name:   "a long port",
			target: "port.example:" + strings.Repeat("1", length),
			want:   "port.example",
		},
	} {
		t.Run(tc.name+" doesn't hide the hosts after it", func(t *testing.T) {
			// Arrange
			logFile, path := createAccessLog(t)
			proxy := startProxy(t, NewServer(NewAllowlist(nil), NewLogger(logFile), false, nil))
			for _, target := range []string{"first.example:443", tc.target, "evil.example:443"} {
				resp := connect(t, proxy.Listener.Addr().String(), target)
				require.Equal(t, http.StatusForbidden, resp.StatusCode)
			}

			// Act
			summary, err := ReadSummary(path)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, []string{"first.example", tc.want, "evil.example"}, summary.Denied.Names())
			assert.Equal(t, 3, summary.Denied.Count)
		})
	}

	t.Run("a long path doesn't hide the hosts after it", func(t *testing.T) {
		// Arrange
		logFile, path := createAccessLog(t)
		rules := []Rule{{Host: "path.example", Paths: []string{"/org/**"}}}
		proxy := startProxy(t, NewServer(NewAllowlist(rules), NewLogger(logFile), false, nil))
		longPath := "/" + strings.Repeat("a", length)
		for _, target := range []string{"first.example", "path.example" + longPath, "evil.example"} {
			resp := proxyGet(t, proxy.URL, "http://"+target)
			require.Equal(t, http.StatusForbidden, resp.StatusCode)
			require.NoError(t, resp.Body.Close())
		}

		// Act
		summary, err := ReadSummary(path)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"first.example", "evil.example"}, summary.Denied.Names())
		assert.Equal(t, []string{"path.example" + longPath[:maxLoggedPath] + "..."}, summary.Paths.Names())
	})
}
