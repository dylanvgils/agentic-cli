package proxy

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/urlmatch"
)

// localSuffixes aren't suggested, as an exact allowed_hosts entry permits private IPs.
var localSuffixes = []string{
	".home.arpa", // home networks (RFC 8375)
	".internal",  // private networks and host.docker.internal
	".lan",       // the default of many home routers
	".local",     // devices found over mDNS (RFC 6762)
	".localhost", // this machine (RFC 6761)
}

// HostCount counts one kind of access-log entry and keeps their unique hosts in first-seen order, made safe to print.
type HostCount struct {
	Hosts []string
	Count int
	seen  map[string]bool
}

// Summary counts a run's access log by kind of refusal, plus the connection attempts.
type Summary struct {
	Denied HostCount
	// Allowable are the denied hosts to suggest for allowed_hosts
	Allowable  HostCount
	Paths      HostCount
	Pushes     HostCount
	Foreign    HostCount
	Refused    HostCount
	Mismatched HostCount
	Missed     HostCount
	NoLogin    HostCount
	Attempts   int
}

// loginTracker finds the registries that never got their login.
type loginTracker struct {
	refused  []string
	loggedIn map[string]bool
}

// add counts an entry for host.
func (c *HostCount) add(host string) {
	c.Count++
	if c.seen[host] {
		return
	}

	if c.seen == nil {
		c.seen = make(map[string]bool)
	}
	c.seen[host] = true
	c.Hosts = append(c.Hosts, DisplayHost(host))
}

// Flagged reports whether the log shows anything the user should hear about.
func (s Summary) Flagged() bool {
	counts := []HostCount{
		s.Denied,
		s.Paths,
		s.Pushes,
		s.Foreign,
		s.Refused,
		s.Mismatched,
		s.Missed,
		s.NoLogin,
	}

	return slices.ContainsFunc(counts, func(c HostCount) bool { return c.Count > 0 })
}

// add counts entry as an attempt unless it repeats one or closes a tunnel, and under its refusal kind.
func (s *Summary) add(entry Entry) {
	if entry.Event == EventClose || entry.Event == EventLogin {
		return
	}

	if !entry.repeatsAttempt() {
		s.Attempts++
	}

	switch entry.Reason {
	case ReasonPathBlocked:
		s.Paths.add(entry.Host + entry.Path)
	case ReasonPullOnly:
		// Docker always tries its login as a POST first
		if entry.refusedPush() {
			s.Pushes.add(entry.Host)
		}
	case ReasonForeignCredential:
		s.Foreign.add(entry.Host)
	case ReasonBlockedAddr:
		s.Refused.add(entry.Host)
	case ReasonSNIMismatch:
		s.Mismatched.add(entry.Host)
	case ReasonNoPlaceholder:
		s.Missed.add(entry.Host)
	default:
		if entry.Decision == DecisionDeny {
			s.Denied.add(entry.Host)
		}

		if entry.allowable() {
			s.Allowable.add(entry.Host)
		}
	}
}

// add tracks entry's login or refusal; a closing entry only repeats one.
func (l *loginTracker) add(entry Entry) {
	switch {
	case entry.Event == EventClose:
		return
	case entry.Event == EventLogin:
		l.loggedIn[entry.Host] = true
	case entry.Reason == ReasonNoLogin:
		l.refused = append(l.refused, entry.Host)
	}
}

// missing counts the refusals of registries that never got their login.
func (l *loginTracker) missing() HostCount {
	var missing HostCount
	for _, host := range l.refused {
		// Docker always tries without the login first
		if !l.loggedIn[host] {
			missing.add(host)
		}
	}

	return missing
}

// repeatsAttempt reports whether e adds to an attempt that has its own entry.
func (e Entry) repeatsAttempt() bool {
	insideTunnel := e.Intercepted && e.Reason != ""
	monitored := e.Reason == ReasonPathBlocked || e.Reason == ReasonForeignCredential
	observed := monitored && !e.Enforced
	return insideTunnel || observed
}

// allowable reports whether to suggest e's host for allowed_hosts.
func (e Entry) allowable() bool {
	return e.Decision == DecisionDeny && isPublicName(e.Host) && slices.Contains(DefaultPorts, e.Port)
}

// ReadSummary sums up the access log at path, skipping unparsable lines; an unreadable log sums to nothing.
func ReadSummary(path string) Summary {
	f, err := os.Open(path)
	if err != nil {
		return Summary{}
	}
	defer func() { _ = f.Close() }()

	var s Summary
	logins := loginTracker{loggedIn: make(map[string]bool)}

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var entry Entry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}

		s.add(entry)
		logins.add(entry)
	}

	// A read error only means the summary covers what was scanned before it
	_ = scanner.Err()

	s.NoLogin = logins.missing()
	return s
}

// isPublicName reports whether host is a DNS name that doesn't look local.
func isPublicName(host string) bool {
	if !urlmatch.ValidHost(host) || net.ParseIP(host) != nil {
		return false
	}

	name := urlmatch.NormalizeHost(host)
	isLocal := func(suffix string) bool { return strings.HasSuffix(name, suffix) }

	return strings.Contains(name, ".") && !slices.ContainsFunc(localSuffixes, isLocal)
}
