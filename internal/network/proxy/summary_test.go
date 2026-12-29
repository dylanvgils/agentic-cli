package proxy

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_Summary_Flagged(t *testing.T) {
	cases := map[string]struct {
		summary Summary
		want    bool
	}{
		"only attempts": {Summary{Attempts: 3}, false},
		"denied":        {Summary{Denied: HostCount{Count: 1}}, true},
		"paths":         {Summary{Paths: HostCount{Count: 1}}, true},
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
			logins := loginTracker{loggedIn: make(map[string]bool)}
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

func TestReadSummary(t *testing.T) {
	t.Run("collects unique denied hosts in first-seen order and their total", func(t *testing.T) {
		// Arrange
		path := writeAccessLog(t,
			`{"host":"api.anthropic.com","decision":"allow"}`,
			`{"host":"evil.com","decision":"deny"}`,
			`{"host":"evil.com","decision":"deny"}`,
			`{"host":"tracker.net","decision":"deny"}`,
		)

		// Act
		summary := ReadSummary(path)

		// Assert
		assert.Equal(t, []string{"evil.com", "tracker.net"}, summary.Denied.Hosts)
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
		)

		// Act
		summary := ReadSummary(path)

		// Assert
		assert.Equal(t, []string{
			"down.example.test",
		}, summary.Denied.Hosts, "a denied host whose upstream failed in monitor mode still counts")
		assert.Equal(t, []string{"raw.example.test/other"}, summary.Paths.Hosts)
		assert.Equal(t, []string{"local.example.test"}, summary.Refused.Hosts)
		assert.Equal(t, []string{"cdn.example.test"}, summary.Mismatched.Hosts)
		assert.Equal(t, []string{"api.example.test"}, summary.Missed.Hosts)
		assert.Equal(t, []string{"registry.example.test"}, summary.NoLogin.Hosts)
		assert.Equal(t, 3, summary.Attempts, "entries that repeat an attempt aren't counted")
	})

	t.Run("closing and login entries count as nothing", func(t *testing.T) {
		// Arrange
		path := writeAccessLog(t,
			`{"host":"evil.com","decision":"deny"}`,
			`{"event":"close","host":"evil.com","decision":"deny"}`,
			`{"event":"login","host":"registry.example.test","decision":"allow","intercepted":true}`,
		)

		// Act
		summary := ReadSummary(path)

		// Assert
		assert.Equal(t, 1, summary.Denied.Count)
		assert.Equal(t, 1, summary.Attempts)
	})

	t.Run("hosts are made safe to print", func(t *testing.T) {
		// Arrange
		path := writeAccessLog(t, `{"host":"evil\u202e.test","decision":"deny"}`)

		// Act
		summary := ReadSummary(path)

		// Assert
		assert.Equal(t, []string{`"evil\u202e.test"`}, summary.Denied.Hosts)
	})

	t.Run("skips lines it can't parse", func(t *testing.T) {
		// Arrange
		path := writeAccessLog(t, `not json`, `{"host":"evil.com","decision":"deny"}`)

		// Act
		summary := ReadSummary(path)

		// Assert
		assert.Equal(t, 1, summary.Denied.Count)
		assert.Equal(t, 1, summary.Attempts)
	})

	t.Run("missing log yields nothing", func(t *testing.T) {
		// Act
		summary := ReadSummary(filepath.Join(t.TempDir(), "absent.jsonl"))

		// Assert
		assert.Equal(t, Summary{}, summary)
	})
}
