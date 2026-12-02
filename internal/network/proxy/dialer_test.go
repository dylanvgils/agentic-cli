package proxy

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_blockedAddr(t *testing.T) {
	local := []string{"127.0.0.1", "::1", "169.254.169.254", "fe80::1", "0.0.0.0", "0.1.2.3", "::", "224.0.0.1", "ff02::1", "::ffff:127.0.0.1",
		"fd00:ec2::254", "100.100.100.200", "168.63.129.16", "::7f00:1", "fec0::1", "64:ff9b::7f00:1", "64:ff9b::a9fe:a9fe", "2002:7f00:1::",
		"240.0.0.1", "255.255.255.255", "::ffff:0:7f00:1", "64:ff9b:1::7f00:1", "2001:0:4136:e378::1"}
	private := []string{"10.0.0.1", "172.17.0.1", "192.168.1.1", "100.64.0.1", "fc00::1", "::ffff:10.0.0.1",
		"192.0.0.1", "198.18.0.1", "64:ff9b::a00:1", "2002:a00:1::"}
	public := []string{"203.0.113.10", "2001:db8::1", "64:ff9b::cb00:710a"}

	for _, raw := range local {
		t.Run("refuses "+raw+" even with privateOK", func(t *testing.T) {
			// Act
			blocked := blockedAddr(netip.MustParseAddr(raw), true)

			// Assert
			assert.True(t, blocked)
		})
	}

	for _, raw := range private {
		t.Run("refuses "+raw+" only without privateOK", func(t *testing.T) {
			// Act
			withoutOK := blockedAddr(netip.MustParseAddr(raw), false)
			withOK := blockedAddr(netip.MustParseAddr(raw), true)

			// Assert
			assert.True(t, withoutOK)
			assert.False(t, withOK)
		})
	}

	for _, raw := range public {
		t.Run("allows "+raw, func(t *testing.T) {
			// Act
			blocked := blockedAddr(netip.MustParseAddr(raw), false)

			// Assert
			assert.False(t, blocked)
		})
	}
}

func Test_dialTiming_dnsMillis(t *testing.T) {
	for _, tc := range []struct {
		name     string
		resolved bool
		want     int64
	}{
		{name: "time to the first socket", resolved: true, want: 1000},
		{name: "zero before any socket", want: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			ctx, timing := withDialTiming(context.Background())
			timing.start = time.Now().Add(-time.Second)
			if tc.resolved {
				markResolved(ctx)
				markResolved(ctx)
			}

			// Act
			got := timing.dnsMillis()

			// Assert
			assert.InDelta(t, tc.want, got, 100)
		})
	}
}

func Test_newUpstream(t *testing.T) {
	// Act
	upstream := newUpstream(blockedAddr)

	// Assert
	assert.Equal(t, maxIdleConnsPerHost, upstream.transport.MaxIdleConnsPerHost)
}

func Test_newGuardedDialer(t *testing.T) {
	// Arrange
	ctx, timing := withDialTiming(context.Background())

	// Act
	dialer := newGuardedDialer(blockedAddr)
	err := dialer.ControlContext(ctx, "tcp", "127.0.0.1:443", nil)

	// Assert
	require.ErrorIs(t, err, errBlockedAddr)
	assert.Equal(t, net.KeepAliveConfig{
		Enable:   true,
		Idle:     30 * time.Second,
		Interval: 10 * time.Second,
		Count:    3,
	}, dialer.KeepAliveConfig)
	assert.NotZero(t, timing.resolved.Load(), "marks the lookup done even for a refused address")
}

func Test_guardAddr(t *testing.T) {
	for _, tc := range []struct {
		name string
		addr string
	}{
		{
			name: "refuses a blocked address",
			addr: "127.0.0.1:443",
		},
		{
			name: "refuses a private address without privateOK",
			addr: "10.0.0.1:443",
		},
		{
			name: "fails closed on an unparsable address",
			addr: "not-an-address",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			err := guardAddr(blockedAddr)(context.Background(), "tcp", tc.addr, nil)

			// Assert
			assert.ErrorIs(t, err, errBlockedAddr)
		})
	}

	t.Run("passes privateOK from the context", func(t *testing.T) {
		// Arrange
		ctx := withPrivateOK(context.Background(), true)

		// Act
		err := guardAddr(blockedAddr)(ctx, "tcp", "10.0.0.1:443", nil)

		// Assert
		assert.NoError(t, err)
	})
}
