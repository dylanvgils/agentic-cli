package proxy

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/urlmatch"
)

// maxStoredHosts is the most unique hosts a HostCount keeps.
const maxStoredHosts = 1000

// localSuffixes aren't suggested, as an exact allowed_hosts entry permits private IPs.
var localSuffixes = []string{
	".home.arpa", // home networks (RFC 8375)
	".internal",  // private networks and host.docker.internal
	".lan",       // the default of many home routers
	".local",     // devices found over mDNS (RFC 6762)
	".localhost", // this machine (RFC 6761)
}

// HostHits is a host, made safe to print, and how many entries it has.
type HostHits struct {
	Host string
	Hits int
}

// HostCount counts one kind of entry and keeps its first unique hosts in first-seen order.
type HostCount struct {
	Hosts []HostHits
	Count int
	// Truncated reports whether hosts past maxStoredHosts are missing
	Truncated bool
	// index holds each raw host's place in Hosts
	index map[string]int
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
	// Monitor reports whether the log has decisions the proxy didn't enforce
	Monitor bool
}

// loginTracker finds the registries that never got their login.
type loginTracker struct {
	// refused holds the raw hosts, to match loggedIn
	refused  []string
	refusals map[string]int
	loggedIn map[string]bool
}

// Names returns the stored hosts in first-seen order.
func (c HostCount) Names() []string {
	names := make([]string, 0, len(c.Hosts))
	for _, host := range c.Hosts {
		names = append(names, host.Host)
	}

	return names
}

// ByHits returns the stored hosts, most hits first and ties in first-seen order.
func (c HostCount) ByHits() []HostHits {
	hosts := slices.Clone(c.Hosts)
	slices.SortStableFunc(hosts, func(a, b HostHits) int { return cmp.Compare(b.Hits, a.Hits) })

	return hosts
}

// add counts hits entries for host, storing a new host only below the limit.
func (c *HostCount) add(host string, hits int) {
	c.Count += hits
	if i, ok := c.index[host]; ok {
		c.Hosts[i].Hits += hits
		return
	}

	if len(c.Hosts) >= maxStoredHosts {
		c.Truncated = true
		return
	}

	if c.index == nil {
		c.index = make(map[string]int)
	}

	c.index[host] = len(c.Hosts)
	c.Hosts = append(c.Hosts, HostHits{
		Host: DisplayHost(host),
		Hits: hits,
	})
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
	if !entry.Enforced {
		s.Monitor = true
	}

	if entry.Event == EventClose || entry.Event == EventLogin {
		return
	}

	if !entry.repeatsAttempt() {
		s.Attempts++
	}

	switch entry.Reason {
	case ReasonPathBlocked:
		s.Paths.add(entry.Host+entry.Path, 1)
	case ReasonPullOnly:
		// Docker always tries its login as a POST first
		if entry.refusedPush() {
			s.Pushes.add(entry.Host, 1)
		}
	case ReasonForeignCredential:
		s.Foreign.add(entry.Host, 1)
	case ReasonBlockedAddr:
		s.Refused.add(entry.Host, 1)
	case ReasonSNIMismatch:
		s.Mismatched.add(entry.Host, 1)
	case ReasonNoPlaceholder:
		s.Missed.add(entry.Host, 1)
	default:
		if entry.Decision == DecisionDeny {
			s.Denied.add(entry.Host, 1)
		}

		if entry.allowable() {
			s.Allowable.add(entry.Host, 1)
		}
	}
}

// newLoginTracker returns an empty loginTracker.
func newLoginTracker() loginTracker {
	return loginTracker{
		refusals: make(map[string]int),
		loggedIn: make(map[string]bool),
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
		if l.refusals[entry.Host] == 0 {
			l.refused = append(l.refused, entry.Host)
		}
		l.refusals[entry.Host]++
	}
}

// missing counts the refusals of registries that never got their login.
func (l *loginTracker) missing() HostCount {
	var missing HostCount
	for _, host := range l.refused {
		// Docker always tries without the login first
		if !l.loggedIn[host] {
			missing.add(host, l.refusals[host])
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

// ReadSummary sums up the parsable lines of the access log at path, up to a read error.
func ReadSummary(path string) (Summary, error) {
	f, err := os.Open(path)
	if err != nil {
		return Summary{}, err
	}
	defer func() { _ = f.Close() }()

	s, err := summarize(f)
	if err != nil {
		return s, fmt.Errorf("read %s: %w", path, err)
	}

	return s, nil
}

// summarize sums up the parsable lines of log, up to a read error.
func summarize(log io.Reader) (Summary, error) {
	var s Summary
	logins := newLoginTracker()

	scanner := bufio.NewScanner(log)
	for scanner.Scan() {
		var entry Entry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}

		s.add(entry)
		logins.add(entry)
	}

	s.NoLogin = logins.missing()
	return s, scanner.Err()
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
