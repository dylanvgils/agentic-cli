package run

import (
	"errors"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
)

func Test_resolveLimits(t *testing.T) {
	dindOn := precedence.DindInput{DindFlag: true}
	toolCPUs := agenticrc.Limits{CPUs: "8"}
	dindCPUs := agenticrc.Dind{
		Limits: agenticrc.Limits{CPUs: "6"},
	}

	for _, tc := range []struct {
		name     string
		flags    Flags
		run      agenticrc.Run
		cpus     int
		cpusErr  error
		want     string
		wantDind string
		wantWarn string
	}{
		{
			name:     "the default fits",
			flags:    Flags{Dind: dindOn},
			cpus:     4,
			want:     "4",
			wantDind: "4",
		},
		{
			name:     "the default is lowered silently",
			flags:    Flags{Dind: dindOn},
			cpus:     2,
			want:     "2",
			wantDind: "2",
		},
		{
			name: "a fraction below the maximum is kept",
			flags: Flags{
				Dind:   dindOn,
				Limits: sandbox.ResourceLimits{CPUs: "1.5"},
			},
			cpus:     2,
			want:     "1.5",
			wantDind: "1.5",
		},
		{
			name: "a flag is lowered with one warning, also for the daemon that inherits it",
			flags: Flags{
				Dind:   dindOn,
				Limits: sandbox.ResourceLimits{CPUs: "8"},
			},
			cpus:     2,
			want:     "2",
			wantDind: "2",
			wantWarn: "agentic: warning: --cpus 8 is more than the 2 available CPUs; using 2\n",
		},
		{
			name:     "a config value is lowered with a warning",
			flags:    Flags{Dind: dindOn},
			run:      agenticrc.Run{Limits: toolCPUs},
			cpus:     2,
			want:     "2",
			wantDind: "2",
			wantWarn: "agentic: warning: [run] cpus = \"8\" is more than the 2 available CPUs; using 2\n",
		},
		{
			name: "the daemon's flag is lowered with a warning",
			flags: Flags{
				Dind:       dindOn,
				DindLimits: sandbox.ResourceLimits{CPUs: "6"},
			},
			cpus:     4,
			want:     "4",
			wantDind: "4",
			wantWarn: "agentic: warning: --dind-cpus 6 is more than the 4 available CPUs; using 4\n",
		},
		{
			name:     "the daemon's config value is lowered with a warning",
			flags:    Flags{Dind: dindOn},
			run:      agenticrc.Run{Dind: dindCPUs},
			cpus:     4,
			want:     "4",
			wantDind: "4",
			wantWarn: "agentic: warning: [run.dind] cpus = \"6\" is more than the 4 available CPUs; using 4\n",
		},
		{
			name:     "a daemon that is off gives no warning",
			run:      agenticrc.Run{Dind: dindCPUs},
			cpus:     4,
			want:     "4",
			wantDind: "6",
		},
		{
			name:     "an unknown maximum keeps the limits",
			flags:    Flags{Dind: dindOn},
			run:      agenticrc.Run{Limits: toolCPUs},
			want:     "8",
			wantDind: "8",
		},
		{
			name:     "a failed check keeps the limits with a warning",
			flags:    Flags{Dind: dindOn},
			cpusErr:  errors.New("stub: no count"),
			want:     "4",
			wantDind: "4",
			wantWarn: "agentic: warning: could not check the CPU limit: stub: no count\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			stderr := iostreamstest.StubErr(t)
			caps := sandbox.Capabilities{
				Features: sandbox.Features{Dind: true},
			}
			d := &dockertest.Fake{
				CPUsFn:         func() (int, error) { return tc.cpus, tc.cpusErr },
				CapabilitiesFn: func() sandbox.Capabilities { return caps },
			}
			r := dockerRunner{docker: d}
			rc := &agenticrc.Config{Run: tc.run}
			req := Request{Flags: tc.flags}

			// Act
			limits, dind := resolveLimits(req, rc, r)

			// Assert
			assert.Equal(t, tc.want, limits.CPUs)
			assert.Equal(t, tc.wantDind, dind.Limits.CPUs)
			assert.Equal(t, tc.wantWarn, stderr.String())
		})
	}
}
