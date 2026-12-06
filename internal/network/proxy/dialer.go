package proxy

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"sync/atomic"
	"syscall"
	"time"
)

var (
	// errBlockedAddr marks a dial refused because the destination resolved to a local or private address.
	errBlockedAddr = errors.New("destination resolves to a blocked address")

	// alwaysBlocked holds ranges the stdlib checks miss: "this network" (reaches the proxy itself on Linux), reserved IPv4,
	// deprecated IPv4-compatible and site-local IPv6, translators that embed an IPv4 we don't decode, and cloud metadata
	// endpoints outside link-local.
	// NOSONAR on each line: ranges to refuse, not addresses to reach
	alwaysBlocked = mustParsePrefixes(
		"0.0.0.0/8",          // NOSONAR
		"240.0.0.0/4",        // NOSONAR - reserved and broadcast
		"::/96",              // NOSONAR
		"::ffff:0:0:0/96",    // NOSONAR - SIIT
		"64:ff9b:1::/48",     // NOSONAR - local-use NAT64
		"2001::/32",          // NOSONAR - Teredo
		"fec0::/10",          // NOSONAR
		"fd00:ec2::254/128",  // NOSONAR - AWS IPv6 metadata
		"100.100.100.200/32", // NOSONAR - Alibaba metadata
		"168.63.129.16/32",   // NOSONAR - Azure WireServer
	)

	// privateRanges holds private ranges IsPrivate misses: CGNAT, IETF protocol assignments and benchmarking (fake-IP VPNs).
	privateRanges = mustParsePrefixes("100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15") // NOSONAR - ranges to refuse, not addresses to reach

	// nat64Prefix and sixToFourPrefix embed an IPv4 address, which is checked instead.
	nat64Prefix     = netip.MustParsePrefix("64:ff9b::/96") // NOSONAR - a prefix to decode, not an address to reach
	sixToFourPrefix = netip.MustParsePrefix("2002::/16")    // NOSONAR - a prefix to decode, not an address to reach
)

// upstream connects to hosts, checking each resolved address so DNS can't point an allowed name inward.
type upstream struct {
	dialer    *net.Dialer
	transport *http.Transport // forwards plain HTTP requests through dialer
}

// privateOKKey is the context key for whether a dial may reach private addresses.
type privateOKKey struct{}

// dialTimingKey is the context key for a dial's *dialTiming.
type dialTimingKey struct{}

// dialTiming times a dial; its first socket marks the end of the DNS lookup.
type dialTiming struct {
	start    time.Time
	resolved atomic.Int64 // UnixNano, atomic as Happy Eyeballs opens sockets concurrently
}

// newUpstream returns an upstream refusing the addresses blocked reports.
func newUpstream(blocked func(addr netip.Addr, privateOK bool) bool) upstream {
	dialer := newGuardedDialer(blocked)
	return upstream{
		dialer: dialer,
		transport: &http.Transport{
			DialContext:         dialer.DialContext,
			TLSHandshakeTimeout: handshakeTimeout,
			MaxIdleConns:        100,
			MaxIdleConnsPerHost: maxIdleConnsPerHost,
			IdleConnTimeout:     90 * time.Second,
		},
	}
}

// withDialTiming returns ctx carrying a dialTiming started now.
func withDialTiming(ctx context.Context) (context.Context, *dialTiming) {
	timing := &dialTiming{start: time.Now()}
	return context.WithValue(ctx, dialTimingKey{}, timing), timing
}

// dnsMillis returns how long the DNS lookup took, 0 if it never finished.
func (d *dialTiming) dnsMillis() int64 {
	resolved := d.resolved.Load()
	if resolved == 0 {
		return 0
	}
	return time.Unix(0, resolved).Sub(d.start).Milliseconds()
}

// elapsedMillis returns how long since d started.
func (d *dialTiming) elapsedMillis() int64 {
	return time.Since(d.start).Milliseconds()
}

// newGuardedDialer returns a dialer refusing the addresses blocked reports and failing fast on a dead peer.
func newGuardedDialer(blocked func(addr netip.Addr, privateOK bool) bool) *net.Dialer {
	guard := guardAddr(blocked)
	return &net.Dialer{
		Timeout: dialTimeout,
		KeepAliveConfig: net.KeepAliveConfig{
			Enable:   true,
			Idle:     30 * time.Second,
			Interval: 10 * time.Second,
			Count:    3,
		},
		ControlContext: func(ctx context.Context, network, address string, raw syscall.RawConn) error {
			markResolved(ctx)
			if err := guard(ctx, network, address, raw); err != nil {
				return err
			}
			setUserTimeout(raw, upstreamUserTimeout)
			return nil
		},
	}
}

// allowPrivate passes whether next's upstream dials may reach private addresses.
func allowPrivate(next http.Handler, ok bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := withPrivateOK(r.Context(), ok)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// withPrivateOK returns ctx carrying whether a dial may reach private addresses.
func withPrivateOK(ctx context.Context, ok bool) context.Context {
	return context.WithValue(ctx, privateOKKey{}, ok)
}

// privateOK reports whether ctx allows dialing private addresses; false when unset.
func privateOK(ctx context.Context) bool {
	ok, _ := ctx.Value(privateOKKey{}).(bool)
	return ok
}

// markResolved records the end of the DNS lookup once, if ctx has a dialTiming.
func markResolved(ctx context.Context) {
	if timing, ok := ctx.Value(dialTimingKey{}).(*dialTiming); ok {
		timing.resolved.CompareAndSwap(0, time.Now().UnixNano())
	}
}

// guardAddr returns a dial control refusing blocked addresses; it runs after DNS, so it sees the real IP.
func guardAddr(blocked func(addr netip.Addr, privateOK bool) bool) func(ctx context.Context, _, address string, _ syscall.RawConn) error {
	return func(ctx context.Context, _, address string, _ syscall.RawConn) error {
		addrPort, err := netip.ParseAddrPort(address)
		if err != nil {
			return fmt.Errorf("%w: unparsable %q", errBlockedAddr, address)
		}
		if blocked(addrPort.Addr(), privateOK(ctx)) {
			return fmt.Errorf("%w: %s", errBlockedAddr, addrPort.Addr())
		}
		return nil
	}
}

// blockedAddr reports whether addr is local, link-local or multicast, or private without privateOK.
func blockedAddr(addr netip.Addr, privateOK bool) bool {
	addr = addr.Unmap()
	addr = embeddedIPv4(addr)
	if alwaysBlockedAddr(addr) {
		return true
	}
	if privateOK {
		return false
	}
	return addr.IsPrivate() || inPrefixes(addr, privateRanges)
}

// alwaysBlockedAddr reports whether addr is refused even to a client allowed private addresses: loopback, link-local,
// multicast, unspecified or in alwaysBlocked.
func alwaysBlockedAddr(addr netip.Addr) bool {
	return addr.IsLoopback() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified() ||
		inPrefixes(addr, alwaysBlocked)
}

// inPrefixes reports whether addr falls in any of prefixes.
func inPrefixes(addr netip.Addr, prefixes []netip.Prefix) bool {
	for _, prefix := range prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// embeddedIPv4 returns the IPv4 address inside a NAT64 or 6to4 address, else addr.
func embeddedIPv4(addr netip.Addr) netip.Addr {
	b := addr.As16()
	switch {
	case nat64Prefix.Contains(addr):
		return netip.AddrFrom4([4]byte(b[12:16]))
	case sixToFourPrefix.Contains(addr):
		return netip.AddrFrom4([4]byte(b[2:6]))
	}
	return addr
}

// mustParsePrefixes parses CIDRs, panicking on a malformed one.
func mustParsePrefixes(cidrs ...string) []netip.Prefix {
	prefixes := make([]netip.Prefix, 0, len(cidrs))
	for _, cidr := range cidrs {
		prefixes = append(prefixes, netip.MustParsePrefix(cidr))
	}
	return prefixes
}
