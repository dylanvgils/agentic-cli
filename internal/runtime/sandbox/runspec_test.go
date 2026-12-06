package sandbox

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRunSpec(t *testing.T) {
	for _, tc := range []struct {
		name         string
		spec         RunSpec
		wantProxy    bool
		wantSidecars bool
	}{
		{name: "no proxy and no dind"},
		{
			name:         "enforced proxy",
			spec:         RunSpec{Egress: EgressPolicy{Mode: EgressEnforce}},
			wantProxy:    true,
			wantSidecars: true,
		},
		{
			name:         "monitored proxy",
			spec:         RunSpec{Egress: EgressPolicy{Mode: EgressMonitor}},
			wantProxy:    true,
			wantSidecars: true,
		},
		{
			name:         "dind only",
			spec:         RunSpec{Dind: DindSpec{Enabled: true}},
			wantSidecars: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			proxy := tc.spec.ProxyEnabled()
			sidecars := tc.spec.HasSidecars()

			// Assert
			assert.Equal(t, tc.wantProxy, proxy)
			assert.Equal(t, tc.wantSidecars, sidecars)
		})
	}
}
