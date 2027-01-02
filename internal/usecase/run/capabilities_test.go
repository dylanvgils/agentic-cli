package run

import (
	"reflect"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_requiredFeatures(t *testing.T) {
	noProxy := precedence.ProxyInput{NoProxy: true}
	paths := []agenticrc.AllowedPath{{Host: "raw.example.test", Paths: []string{"/a"}}}
	creds := []agenticrc.Credential{{Preset: "github", Secret: "/example.test/token"}}

	for _, tc := range []struct {
		name  string
		flags Flags
		rc    agenticrc.Config
		want  sandbox.Features
	}{
		{
			name: "a bare run needs nothing",
		},
		{
			name:  "the pids limit flag asks for limit support",
			flags: Flags{Limits: sandbox.ResourceLimits{PidsLimit: "50"}},
			want:  sandbox.Features{PidsLimit: true},
		},
		{
			name: "a config pids limit asks for limit support",
			rc:   agenticrc.Config{Run: agenticrc.Run{Limits: agenticrc.Limits{PidsLimit: "50"}}},
			want: sandbox.Features{PidsLimit: true},
		},
		{
			name:  "the monitor flag asks for monitor mode",
			flags: Flags{Proxy: precedence.ProxyInput{MonitorFlag: true}},
			want:  sandbox.Features{ProxyMonitor: true},
		},
		{
			name:  "dind limits ask for limit support with dind",
			flags: Flags{Dind: precedence.DindInput{DindFlag: true}, DindLimits: sandbox.ResourceLimits{Memory: "8g"}},
			want:  sandbox.Features{DindLimits: true},
		},
		{
			name: "dind limits without dind have nothing to limit",
			rc:   agenticrc.Config{Run: agenticrc.Run{Dind: agenticrc.Dind{Limits: agenticrc.Limits{Memory: "8g"}}}},
			want: sandbox.Features{},
		},
		{
			name: "plain credentials need nothing",
			rc:   agenticrc.Config{Run: agenticrc.Run{Proxy: agenticrc.Proxy{Credentials: creds}}},
			want: sandbox.Features{},
		},
		{
			name: "a registry login asks for pull-only support",
			rc:   agenticrc.Config{Run: agenticrc.Run{Proxy: agenticrc.Proxy{Credentials: registryLogin(false)}}},
			want: sandbox.Features{PullOnlyCredentials: true},
		},
		{
			name: "a registry login with push needs nothing",
			rc:   agenticrc.Config{Run: agenticrc.Run{Proxy: agenticrc.Proxy{Credentials: registryLogin(true)}}},
			want: sandbox.Features{},
		},
		{
			name:  "path rules without the proxy or credentials need nothing",
			flags: Flags{Proxy: noProxy},
			rc:    agenticrc.Config{Run: agenticrc.Run{Proxy: agenticrc.Proxy{AllowedPaths: paths}}},
			want:  sandbox.Features{},
		},
		{
			name: "path rules ask for path rule support with the proxy",
			rc:   agenticrc.Config{Run: agenticrc.Run{Proxy: agenticrc.Proxy{AllowedPaths: paths}}},
			want: sandbox.Features{PathRules: true},
		},
		{
			name:  "path rules ask for path rule support with credentials",
			flags: Flags{Proxy: noProxy},
			rc:    agenticrc.Config{Run: agenticrc.Run{Proxy: agenticrc.Proxy{AllowedPaths: paths, Credentials: creds}}},
			want:  sandbox.Features{PathRules: true},
		},
		{
			name:  "ports without the proxy or credentials need nothing",
			flags: Flags{Proxy: noProxy, Ports: []string{"3000"}},
			want:  sandbox.Features{},
		},
		{
			name:  "ports ask for ports with the proxy when it's on",
			flags: Flags{Ports: []string{"3000"}},
			want:  sandbox.Features{PortsWithProxy: true},
		},
		{
			name:  "config ports ask for ports with the proxy with credentials",
			flags: Flags{Proxy: noProxy},
			rc:    agenticrc.Config{Run: agenticrc.Run{Ports: []string{"3000"}, Proxy: agenticrc.Proxy{Credentials: creds}}},
			want:  sandbox.Features{PortsWithProxy: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			need := requiredFeatures(tc.flags, &tc.rc)

			// Assert
			assert.Equal(t, tc.want, need)
		})
	}
}

func Test_featureRules(t *testing.T) {
	typ := reflect.TypeFor[sandbox.Features]()
	for i := range typ.NumField() {
		field := typ.Field(i)
		t.Run(field.Name, func(t *testing.T) {
			// Arrange
			require.Equal(t, reflect.Bool, field.Type.Kind(), "featureRules only covers bool fields")
			var only sandbox.Features
			reflect.ValueOf(&only).Elem().Field(i).SetBool(true)

			// Act
			var rules []featureRule
			for _, r := range featureRules {
				if *r.field(&only) {
					rules = append(rules, r)
				}
			}

			// Assert
			require.Len(t, rules, 1, "featureRules needs exactly one row for %s", field.Name)
			rule := rules[0]
			assert.NotNil(t, rule.needed, "the row says when a run needs %s", field.Name)
			assert.Equal(t, rule.relied != nil, rule.spec != "", "relied and spec go together")
			assert.NotEqual(t, rule.refuse != nil, rule.warn != nil, "the row sets refuse or warn")
			if rule.refuse != nil {
				assert.NotNil(t, rule.relied, "checkSpec backs up every refused feature")
			}
		})
	}
}

func Test_missingFeatures(t *testing.T) {
	// Arrange
	offered := sandbox.Features{
		ProxyMonitor: true,
		DindLimits:   true,
	}
	need := sandbox.Features{
		ProxyMonitor: true,
		PathRules:    true,
	}

	// Act
	missing := missingFeatures(offered, need)

	// Assert
	assert.Equal(t, sandbox.Features{PathRules: true}, missing)
}

func Test_checkCapabilities(t *testing.T) {
	msb := sandbox.Features{PortsWithProxy: true}

	for _, tc := range []struct {
		name    string
		req     Request
		offered sandbox.Features
		wantErr string
	}{
		{
			name:    "a missing monitor mode is an error pointing to --proxy",
			req:     msbRequest(Flags{Proxy: precedence.ProxyInput{MonitorFlag: true}}, nil),
			offered: msb,
			wantErr: "msb's network rules have no monitor mode (--proxy-monitor); use --proxy-backend agentic, or pass --proxy to enforce the allowlist instead",
		},
		{
			name:    "ports with the proxy flag are an error with the opt-out",
			req:     dockerRequest(Flags{Proxy: precedence.ProxyInput{ProxyFlag: true}, Ports: []string{"3000"}}, nil),
			wantErr: "--port can't be used with the egress proxy (--proxy) on the docker runtime, as its run network has no route to the host; pass --no-proxy or use --runtime microsandbox",
		},
		{
			name:    "ports with the default proxy say it's on by default",
			req:     dockerRequest(Flags{Ports: []string{"3000"}}, nil),
			wantErr: "--port can't be used with the egress proxy (on by default) on the docker runtime, as its run network has no route to the host; pass --no-proxy or use --runtime microsandbox",
		},
		{
			name: "config ports with credentials name both layers",
			req: dockerRequest(Flags{}, func(rc *agenticrc.Config) {
				rc.Run.Ports = []string{"3000"}
				rc.Run.Proxy.Credentials = []agenticrc.Credential{{Preset: "github", Secret: "/example.test/token"}}
			}),
			wantErr: "[run] ports in /example.test/project/.agenticrc.toml can't be used with the egress proxy ([[run.proxy.credentials]] in /example.test/project/.agenticrc.toml) on the docker runtime, as its run network has no route to the host; use --runtime microsandbox",
		},
		{
			name: "a pull-only login msb can't enforce is an error with both ways out",
			req: msbRequest(Flags{}, func(rc *agenticrc.Config) {
				rc.Run.Proxy.Credentials = registryLogin(false)
			}),
			offered: msb,
			wantErr: "msb's network rules can't keep the docker-registry login of [[run.proxy.credentials]] in /example.test/project/.agenticrc.toml pull-only; use --proxy-backend agentic, or set push = true on it to allow pushes",
		},
		{
			name: "a pull-only login is reported before monitor mode",
			req: msbRequest(Flags{Proxy: precedence.ProxyInput{MonitorFlag: true}}, func(rc *agenticrc.Config) {
				rc.Run.Proxy.Credentials = registryLogin(false)
			}),
			offered: msb,
			wantErr: "msb's network rules can't keep the docker-registry login of [[run.proxy.credentials]] in /example.test/project/.agenticrc.toml pull-only; use --proxy-backend agentic, or set push = true on it to allow pushes",
		},
		{
			name: "path rules with the proxy on name the layer",
			req: msbRequest(Flags{Proxy: precedence.ProxyInput{ProxyFlag: true}}, func(rc *agenticrc.Config) {
				rc.Run.Proxy.AllowedPaths = []agenticrc.AllowedPath{{Host: "raw.example.test", Paths: []string{"/a"}}}
			}),
			offered: msb,
			wantErr: "msb's network rules can't limit hosts to the paths of [[run.proxy.allowed_paths]] in /example.test/project/.agenticrc.toml; use --proxy-backend agentic",
		},
		{
			name: "path rules with only credentials are an error too",
			req: msbRequest(Flags{Proxy: precedence.ProxyInput{NoProxy: true}}, func(rc *agenticrc.Config) {
				rc.Run.Proxy.AllowedPaths = []agenticrc.AllowedPath{{Host: "raw.example.test", Paths: []string{"/a"}}}
				rc.Run.Proxy.Credentials = []agenticrc.Credential{{Preset: "github", Secret: "/example.test/token"}}
			}),
			offered: msb,
			wantErr: "msb's network rules can't limit hosts to the paths of [[run.proxy.allowed_paths]] in /example.test/project/.agenticrc.toml; use --proxy-backend agentic",
		},
		{
			name:    "a missing monitor mode asked for in config names the layer",
			req:     msbRequest(Flags{}, func(rc *agenticrc.Config) { rc.Run.Proxy.Mode = agenticrc.ModeMonitor }),
			offered: msb,
			wantErr: "msb's network rules have no monitor mode ([run.proxy] mode in /example.test/project/.agenticrc.toml); use --proxy-backend agentic, or pass --proxy to enforce the allowlist instead",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			err := checkCapabilities(tc.req, sandbox.RuntimeDocker, tc.offered)

			// Assert
			assert.EqualError(t, err, tc.wantErr)
		})
	}

	t.Run("a runtime with the needed features passes silently", func(t *testing.T) {
		// Arrange
		errLog := iostreamstest.StubErr(t)
		flags := Flags{
			Proxy:  precedence.ProxyInput{MonitorFlag: true},
			Limits: sandbox.ResourceLimits{PidsLimit: "50"},
		}
		req := dockerRequest(flags, nil)
		offered := sandbox.Features{
			ProxyMonitor: true,
			PidsLimit:    true,
		}

		// Act
		err := checkCapabilities(req, sandbox.RuntimeDocker, offered)

		// Assert
		require.NoError(t, err)
		assert.Empty(t, errLog.String())
	})

	t.Run("warnings keep their order", func(t *testing.T) {
		// Arrange
		errLog := iostreamstest.StubErr(t)
		flags := Flags{
			Dind:       precedence.DindInput{DindFlag: true},
			Limits:     sandbox.ResourceLimits{PidsLimit: "50"},
			DindLimits: sandbox.ResourceLimits{Memory: "8g"},
		}
		req := msbRequest(flags, nil)

		// Act
		err := checkCapabilities(req, sandbox.RuntimeDocker, msb)

		// Assert
		require.NoError(t, err)
		assert.Regexp(t, "(?s)Docker daemon limits.*process limit", errLog.String())
	})

	dindLimits := Flags{Dind: precedence.DindInput{DindFlag: true}, DindLimits: sandbox.ResourceLimits{Memory: "8g"}}
	for _, tc := range []struct {
		name     string
		req      Request
		wantWarn string
	}{
		{
			name: "an enforcing proxy passes silently without monitor mode",
			req:  msbRequest(Flags{Proxy: precedence.ProxyInput{ProxyFlag: true}}, nil),
		},
		{
			name: "a registry login with push passes silently",
			req: msbRequest(Flags{}, func(rc *agenticrc.Config) {
				rc.Run.Proxy.Credentials = registryLogin(true)
			}),
		},
		{
			name: "a missing pids limit is silent",
			req:  msbRequest(Flags{}, nil),
		},
		{
			name:     "missing dind limits only warn",
			req:      msbRequest(dindLimits, nil),
			wantWarn: "--runtime microsandbox ignores the Docker daemon limits ([run.dind] or --dind-*); dockerd shares the VM's CPUs and memory",
		},
		{
			name:     "a set pids limit only warns",
			req:      msbRequest(Flags{Limits: sandbox.ResourceLimits{PidsLimit: "50"}}, nil),
			wantWarn: "--runtime microsandbox ignores the process limit ([run] pids_limit or --pids-limit); the VM has its own kernel",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			errLog := iostreamstest.StubErr(t)

			// Act
			err := checkCapabilities(tc.req, sandbox.RuntimeDocker, msb)

			// Assert
			require.NoError(t, err)
			want := ""
			if tc.wantWarn != "" {
				want = "agentic: warning: " + tc.wantWarn + "\n"
			}
			assert.Equal(t, want, errLog.String())
		})
	}
}

func Test_specFeatures(t *testing.T) {
	paths := []sandbox.AllowRule{{Host: "raw.example.test", Paths: []string{"/a"}}}

	for _, tc := range []struct {
		name string
		rs   sandbox.RunSpec
		want sandbox.Features
	}{
		{
			name: "a bare spec relies on nothing",
		},
		{
			name: "the proxy and credentials alone rely on nothing",
			rs: sandbox.RunSpec{
				Egress:      sandbox.EgressPolicy{Mode: sandbox.EgressEnforce},
				Credentials: []sandbox.Credential{{Name: "API_TOKEN"}},
			},
			want: sandbox.Features{},
		},
		{
			name: "a pull-only login counts",
			rs: sandbox.RunSpec{Credentials: []sandbox.Credential{
				{
					Username: "test",
					PullOnly: true,
				},
			}},
			want: sandbox.Features{PullOnlyCredentials: true},
		},
		{
			name: "path rules without the proxy don't count",
			rs:   sandbox.RunSpec{Egress: sandbox.EgressPolicy{Rules: paths}},
		},
		{
			name: "path rules count with the proxy",
			rs:   sandbox.RunSpec{Egress: sandbox.EgressPolicy{Mode: sandbox.EgressEnforce, Rules: paths}},
			want: sandbox.Features{PathRules: true},
		},
		{
			name: "ports without the proxy don't count",
			rs:   sandbox.RunSpec{Ports: []sandbox.PortMapping{{Host: 3000, Guest: 3000}}},
		},
		{
			name: "ports count with the proxy",
			rs: sandbox.RunSpec{
				Egress: sandbox.EgressPolicy{Mode: sandbox.EgressEnforce},
				Ports:  []sandbox.PortMapping{{Host: 3000, Guest: 3000}},
			},
			want: sandbox.Features{PortsWithProxy: true},
		},
		{
			name: "monitor mode counts",
			rs:   sandbox.RunSpec{Egress: sandbox.EgressPolicy{Mode: sandbox.EgressMonitor}},
			want: sandbox.Features{ProxyMonitor: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			need := specFeatures(tc.rs)

			// Assert
			assert.Equal(t, tc.want, need)
		})
	}
}

func Test_checkSpec(t *testing.T) {
	t.Run("passes a spec the runtime can enforce", func(t *testing.T) {
		// Arrange
		rs := sandbox.RunSpec{Egress: sandbox.EgressPolicy{Mode: sandbox.EgressMonitor}}

		// Act
		err := checkSpec(rs, sandbox.Features{ProxyMonitor: true})

		// Assert
		assert.NoError(t, err)
	})

	t.Run("refuses every missing feature at once", func(t *testing.T) {
		// Arrange
		rs := sandbox.RunSpec{
			Egress:      sandbox.EgressPolicy{Mode: sandbox.EgressMonitor},
			Credentials: []sandbox.Credential{{PullOnly: true}},
		}

		// Act
		err := checkSpec(rs, sandbox.Features{})

		// Assert
		assert.EqualError(t, err, "the runtime can't enforce pull-only registry logins or proxy monitor mode that the run asks for")
	})

	t.Run("refuses ports with the proxy", func(t *testing.T) {
		// Arrange
		rs := sandbox.RunSpec{
			Egress: sandbox.EgressPolicy{Mode: sandbox.EgressEnforce},
			Ports:  []sandbox.PortMapping{{Host: 3000, Guest: 3000}},
		}

		// Act
		err := checkSpec(rs, sandbox.Features{})

		// Assert
		assert.EqualError(t, err, "the runtime can't enforce published ports with the egress proxy that the run asks for")
	})
}

// registryLogin returns a registry login, with push or pull-only.
func registryLogin(push bool) []agenticrc.Credential {
	return []agenticrc.Credential{
		{
			Preset: agenticrc.PresetDockerRegistry,
			Push:   push,
		},
	}
}
