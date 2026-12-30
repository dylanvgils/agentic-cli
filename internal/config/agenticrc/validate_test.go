package agenticrc

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_validateRC(t *testing.T) {
	t.Run("valid config passes", func(t *testing.T) {
		// Arrange
		rc := &Config{
			Build: Build{
				AquaPackages:   []string{"example/tool@v1.0.0"},
				CustomInstalls: []CustomInstall{{Name: "helm", Run: []string{"true"}}},
			},
			Run:          Run{Runtime: "docker"},
			Marketplaces: []Marketplace{{Name: "acme", URL: "https://example.test/acme.git"}},
		}

		// Act
		err := validateRC(rc)

		// Assert
		assert.NoError(t, err)
	})

	tests := []struct {
		name string
		rc   *Config
		want string
	}{
		{
			name: "invalid run table",
			rc:   &Config{Run: Run{Limits: Limits{PidsLimit: "-1"}}},
			want: `[run] pids_limit "-1": must be a positive whole number`,
		},
		{
			name: "invalid marketplace",
			rc:   &Config{Marketplaces: []Marketplace{{Name: "acme"}}},
			want: `marketplace "acme": url must not be empty`,
		},
		{
			name: "invalid aqua package",
			rc:   &Config{Build: Build{AquaPackages: []string{"example/tool"}}},
			want: `invalid [build] aqua_packages entry "example/tool": must be <owner>/<name>@<version>`,
		},
		{
			name: "inline tool",
			rc:   &Config{Tools: []Tool{validTool()}},
			want: "[[tools]] is not read here: define each tool in .agentic/tools/<name>.toml",
		},
		{
			name: "invalid custom install",
			rc:   &Config{Build: Build{CustomInstalls: []CustomInstall{{Name: "helm"}}}},
			want: `custom install "helm": run must not be empty`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name+" is refused", func(t *testing.T) {
			// Act
			err := validateRC(tt.rc)

			// Assert
			assert.EqualError(t, err, tt.want)
		})
	}
}

func Test_validateRun(t *testing.T) {
	t.Run("valid run table passes", func(t *testing.T) {
		// Arrange
		run := Run{
			Runtime: "docker",
			Ports:   []string{"3000", "8080:80"},
			Limits:  Limits{PidsLimit: "512"},
			Dind:    Dind{Limits: Limits{CPUs: "2"}},
		}

		// Act
		err := validateRun(run)

		// Assert
		assert.NoError(t, err)
	})

	t.Run("refuses an unknown runtime", func(t *testing.T) {
		// Act
		err := validateRun(Run{Runtime: "podman"})

		// Assert
		assert.ErrorContains(t, err, `[run] unknown runtime "podman"`)
	})

	tests := []struct {
		name string
		run  Run
		want string
	}{
		{
			name: "run limit that lifts the limit",
			run:  Run{Limits: Limits{PidsLimit: "-1"}},
			want: `[run] pids_limit "-1": must be a positive whole number`,
		},
		{
			name: "dind limit that lifts the limit",
			run:  Run{Dind: Dind{Limits: Limits{CPUs: "0"}}},
			want: `[run.dind] cpus "0": must be a positive number`,
		},
		{
			name: "invalid port",
			run:  Run{Ports: []string{"0.0.0.0:8080:80"}},
			want: `[run] ports: port "0.0.0.0:8080:80": ports bind to 127.0.0.1; drop the address`,
		},
		{
			name: "sandbox dir outside the workspace",
			run:  Run{SandboxDirs: []string{"../node_modules"}},
			want: `[run] sandbox_dirs: "../node_modules" must be a path below the workspace, e.g. node_modules`,
		},
		{
			name: "unknown sandbox dirs storage",
			run:  Run{SandboxDirsStorage: "tmpfs"},
			want: `[run] sandbox_dirs_storage: unknown storage "tmpfs": must be "directory" or "disk"`,
		},
		{
			name: "invalid proxy table",
			run:  Run{Proxy: Proxy{Mode: "bogus"}},
			want: `invalid [run.proxy] mode "bogus": must be "enforce" or "monitor"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name+" is refused", func(t *testing.T) {
			// Act
			err := validateRun(tt.run)

			// Assert
			assert.EqualError(t, err, tt.want)
		})
	}
}

func Test_validateSandboxDirs(t *testing.T) {
	const notBelow = " must be a path below the workspace, e.g. node_modules"

	for _, tc := range []struct {
		name string
		dir  string
		want string // empty when valid
	}{
		{name: "dir", dir: "node_modules"},
		{name: "nested dir with a trailing slash", dir: "./frontend/node_modules/"},
		{name: "glob above the dir", dir: "packages/*/node_modules"},
		{name: "empty", dir: "", want: `""` + notBelow},
		{name: "workspace itself", dir: "a/..", want: `"a/.."` + notBelow},
		{name: "parent", dir: "../a", want: `"../a"` + notBelow},
		{name: "absolute", dir: "/etc", want: `"/etc"` + notBelow},
		{name: "glob as the dir", dir: "packages/*", want: `"packages/*": the last element can't be a glob`},
		{
			name: "recursive glob",
			dir:  "**/node_modules",
			want: `"**/node_modules": ** isn't supported; add an entry per level, e.g. */node_modules`,
		},
		{name: "malformed glob", dir: "[/node_modules", want: `"[/node_modules": syntax error in pattern`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			err := validateSandboxDirs([]string{tc.dir})

			// Assert
			if tc.want == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.want)
			}
		})
	}
}

func TestCheckProxyBackend(t *testing.T) {
	t.Run("accepts native and agentic", func(t *testing.T) {
		for _, name := range []string{BackendNative, BackendAgentic} {
			// Act
			err := CheckProxyBackend(name)

			// Assert
			assert.NoError(t, err, name)
		}
	})

	t.Run("refuses an unknown or empty backend", func(t *testing.T) {
		cases := map[string]string{
			"bogus": `unknown proxy backend "bogus": must be "native" or "agentic"`,
			"":      `unknown proxy backend "": must be "native" or "agentic"`,
		}
		for name, want := range cases {
			// Act
			err := CheckProxyBackend(name)

			// Assert
			assert.EqualError(t, err, want)
		}
	})
}

func Test_validateProxy(t *testing.T) {
	t.Run("valid proxy table passes", func(t *testing.T) {
		// Arrange
		proxy := Proxy{
			Mode:         ModeMonitor,
			Backend:      BackendAgentic,
			Credentials:  []Credential{{Preset: "example", Secret: "/example.test/secret"}},
			AllowedPaths: []AllowedPath{{Host: "raw.example.test", Paths: []string{"/a"}}},
			Integrations: []string{"maven"},
		}

		// Act
		err := validateProxy(proxy)

		// Assert
		assert.NoError(t, err)
	})

	t.Run("refuses an unknown integration", func(t *testing.T) {
		// Act
		err := validateProxy(Proxy{Integrations: []string{"bogus"}})

		// Assert
		assert.ErrorContains(t, err, `[run.proxy] integrations: unknown integration "bogus"`)
	})

	tests := []struct {
		name  string
		proxy Proxy
		want  string
	}{
		{
			name:  "invalid mode",
			proxy: Proxy{Mode: "bogus"},
			want:  `invalid [run.proxy] mode "bogus": must be "enforce" or "monitor"`,
		},
		{
			name:  "invalid backend",
			proxy: Proxy{Backend: "bogus"},
			want:  `[run.proxy] backend: unknown proxy backend "bogus": must be "native" or "agentic"`,
		},
		{
			name: "invalid credential",
			proxy: Proxy{Credentials: []Credential{
				{Preset: "example", Secret: "/example.test/secret"},
				{Preset: "example"},
			}},
			want: "[[run.proxy.credentials]] entry 2: secret must not be empty",
		},
		{
			name:  "invalid allowed path",
			proxy: Proxy{AllowedPaths: []AllowedPath{{Host: "*.example.test", Paths: []string{"/a"}}}},
			want:  `[[run.proxy.allowed_paths]] entry 1: host "*.example.test" must be an exact hostname, without wildcards, port or path`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name+" is refused", func(t *testing.T) {
			// Act
			err := validateProxy(tt.proxy)

			// Assert
			assert.EqualError(t, err, tt.want)
		})
	}
}

func Test_validateCredential(t *testing.T) {
	t.Run("accepts a preset or hosts with a header", func(t *testing.T) {
		for _, cred := range []Credential{
			{Preset: "example", Secret: "/example.test/secret"},
			{
				Hosts:  []string{"api.example.test"},
				Header: "Authorization",
				Env:    []string{"EXAMPLE_TOKEN"},
				Secret: "/example.test/secret",
			},
			{
				Preset:   "docker-registry",
				Host:     "registry.example.test",
				Username: "robot$test",
				Push:     true,
				Secret:   "/example.test/secret",
			},
		} {
			// Act
			err := validateCredential(cred)

			// Assert
			assert.NoError(t, err, cred)
		}
	})

	t.Run("refuses a bad shape", func(t *testing.T) {
		cases := map[string]Credential{
			"secret must not be empty": {Preset: "example"},
			`preset "example" cannot be combined with hosts or header`: {
				Preset: "example",
				Hosts:  []string{"api.example.test"},
				Secret: "/s",
			},
			"cannot be combined with hosts or header":    {Preset: "example", Header: "X-Api-Key", Secret: "/s"},
			"set either preset or both hosts and header": {Hosts: []string{"api.example.test"}, Secret: "/s"},
			`preset "docker-registry" needs username`:    {Preset: "docker-registry", Secret: "/s"},
			`username needs preset "docker-registry"`:    {Preset: "github", Username: "test", Secret: "/s"},
			`push needs preset "docker-registry"`:        {Preset: "github", Push: true, Secret: "/s"},
			`username "a:b" must not contain ":", which separates it from the password`: {
				Preset:   "docker-registry",
				Username: "a:b",
				Secret:   "/s",
			},
		}
		for want, cred := range cases {
			// Act
			err := validateCredential(cred)

			// Assert
			assert.ErrorContains(t, err, want)
		}
	})

	t.Run("names the value with control characters", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			cred  Credential
			value string
		}{
			{
				name:  "host in hosts",
				cred:  Credential{Hosts: []string{"evil.example.test\u001b[2K"}, Header: "X-Token", Secret: "/s"},
				value: "evil.example.test\u001b[2K",
			},
			{
				name:  "header",
				cred:  Credential{Hosts: []string{"api.example.test"}, Header: "X-Token\r", Secret: "/s"},
				value: "X-Token\r",
			},
			{name: "secret", cred: Credential{Preset: "anthropic", Secret: "/s\u001b[2K\rhidden"}, value: "/s\u001b[2K\rhidden"},
			{name: "preset", cred: Credential{Preset: "anthropic\u0007", Secret: "/s"}, value: "anthropic\u0007"},
			{name: "env", cred: Credential{Preset: "anthropic", Env: []string{"KEY\u202e"}, Secret: "/s"}, value: "KEY\u202e"},
			{
				name:  "host",
				cred:  Credential{Preset: "github", Host: "acme.ghe.com\u001b[2K", Secret: "/s"},
				value: "acme.ghe.com\u001b[2K",
			},
			{
				name:  "username",
				cred:  Credential{Preset: "docker-registry", Username: "test\u202e", Secret: "/s"},
				value: "test\u202e",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				// Act
				err := validateCredential(tc.cred)

				// Assert
				assert.EqualError(t, err, fmt.Sprintf("value %q contains control or non-printable characters", tc.value))
			})
		}
	})
}

func Test_validateLimits(t *testing.T) {
	t.Run("positive limits pass", func(t *testing.T) {
		// Arrange
		limits := Limits{PidsLimit: "2048", CPUs: "1.5", Memory: "8g"}

		// Act
		err := validateLimits(limits)

		// Assert
		assert.NoError(t, err)
	})

	t.Run("unset limits pass", func(t *testing.T) {
		// Act
		err := validateLimits(Limits{})

		// Assert
		assert.NoError(t, err)
	})

	tests := []struct {
		name   string
		limits Limits
		want   string
	}{
		{"unlimited pids", Limits{PidsLimit: "-1"}, "pids_limit"},
		{"zero pids", Limits{PidsLimit: "0"}, "pids_limit"},
		{"zero cpus", Limits{CPUs: "0"}, "cpus"},
		{"infinite cpus", Limits{CPUs: "Inf"}, "cpus"},
		{"nan cpus", Limits{CPUs: "NaN"}, "cpus"},
		{"zero memory", Limits{Memory: "0g"}, "memory"},
		{"malformed memory", Limits{Memory: "-1"}, "memory"},
	}
	for _, tt := range tests {
		t.Run(tt.name+" is refused", func(t *testing.T) {
			// Act
			err := validateLimits(tt.limits)

			// Assert
			assert.ErrorContains(t, err, tt.want)
		})
	}
}

func Test_validateAllowedPath(t *testing.T) {
	t.Run("accepts an exact host with valid paths", func(t *testing.T) {
		// Arrange
		rule := AllowedPath{Host: "raw.example.test", Paths: []string{"/org/repo/**"}}

		// Act
		err := validateAllowedPath(rule)

		// Assert
		assert.NoError(t, err)
	})

	t.Run("refuses a bad host, no paths or a bad path", func(t *testing.T) {
		cases := map[string]AllowedPath{
			"host must not be empty":                       {Paths: []string{"/a"}},
			"must be an exact hostname, without wildcards": {Host: "*.example.test", Paths: []string{"/a"}},
			"must be an exact hostname, without":           {Host: ".example.test", Paths: []string{"/a"}},
			"without wildcards, port":                      {Host: "raw.example.test:8443", Paths: []string{"/a"}},
			"without wildcards, port or path":              {Host: "raw.example.test/org", Paths: []string{"/a"}},
			"paths must not be empty":                      {Host: "raw.example.test"},
			"must start with /":                            {Host: "raw.example.test", Paths: []string{"org"}},
		}
		for want, rule := range cases {
			// Act
			err := validateAllowedPath(rule)

			// Assert
			assert.ErrorContains(t, err, want, rule.Host)
		}
	})
}

func TestValidateMarketplace(t *testing.T) {
	withPlugins := func(plugins ...string) Marketplace {
		return Marketplace{
			Name:    "acme",
			URL:     "https://example.test/acme.git",
			Plugins: plugins,
		}
	}

	t.Run("valid marketplace passes", func(t *testing.T) {
		// Arrange
		marketplace := Marketplace{
			Name:    "acme",
			URL:     "https://example.test/acme.git",
			Plugins: []string{"dev", "lint-rules_1.0"},
		}

		// Act
		err := ValidateMarketplace(marketplace)

		// Assert
		assert.NoError(t, err)
	})

	tests := []struct {
		name        string
		marketplace Marketplace
		want        string
	}{
		{
			name:        "empty url",
			marketplace: Marketplace{Name: "acme"},
			want:        `marketplace "acme": url must not be empty`,
		},
		{
			name:        "local url",
			marketplace: Marketplace{Name: "acme", URL: "/srv/repos/acme"},
			want:        `marketplace "acme": url "/srv/repos/acme" must be https://, ssh:// or user@host:path`,
		},
		{
			name:        "empty plugin name",
			marketplace: withPlugins(""),
			want:        `marketplace "acme": plugin: name must not be empty`,
		},
		{
			name:        "plugin name with a slash",
			marketplace: withPlugins("dev", "a/b"),
			want:        `marketplace "acme": plugin "a/b": name must match ^[a-zA-Z0-9._-]+$`,
		},
		{
			name:        "plugin name starting with a dash",
			marketplace: withPlugins("-x"),
			want:        `marketplace "acme": plugin "-x": name must not start with "-"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name+" is refused", func(t *testing.T) {
			// Act
			err := ValidateMarketplace(tt.marketplace)

			// Assert
			assert.EqualError(t, err, tt.want)
		})
	}
}

func Test_isRemoteGitURL(t *testing.T) {
	t.Run("accepts https and ssh urls", func(t *testing.T) {
		for _, url := range []string{
			"https://example.test/acme.git",
			"ssh://git@example.test/acme.git",
			"git@example.test:acme/plugins.git",
			"example.test:acme.git",
		} {
			// Act
			ok := isRemoteGitURL(url)

			// Assert
			assert.True(t, ok, url)
		}
	})

	t.Run("refuses local paths and other transports", func(t *testing.T) {
		for _, url := range []string{
			"/srv/repos/acme",
			"./acme",
			"file:///srv/repos/acme",
			"git://example.test/acme.git",
			"http://example.test/acme.git",
			"ext::sh -c touch% /tmp/pwned",
			"C:\\\\repos\\\\acme",
			"C:/repos/acme",
		} {
			// Act
			ok := isRemoteGitURL(url)

			// Assert
			assert.False(t, ok, url)
		}
	})
}

func Test_validateAquaPackages(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pkg     string
		wantErr bool
	}{
		{name: "owner and name", pkg: "example/tool@v1.0.0"},
		{name: "sub-package", pkg: "example/tools/cli@1.2.3-rc.1"},
		{name: "no version", pkg: "example/tool", wantErr: true},
		{name: "empty version", pkg: "example/tool@", wantErr: true},
		{name: "no owner", pkg: "tool@v1.0.0", wantErr: true},
		{name: "yaml injection", pkg: "example/tool@v1\n  - name: evil/x@v1", wantErr: true},
		{name: "space", pkg: "example/tool@v1 latest", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			err := validateAquaPackages([]string{tc.pkg})

			// Assert
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func Test_validateCustomInstalls(t *testing.T) {
	t.Run("unique valid installs pass", func(t *testing.T) {
		// Arrange
		installs := []CustomInstall{
			{Name: "helm", Run: []string{"true"}},
			{Name: "golangci-lint", Run: []string{"true"}},
		}

		// Act
		err := validateCustomInstalls(installs)

		// Assert
		assert.NoError(t, err)
	})

	tests := []struct {
		name     string
		installs []CustomInstall
		want     string
	}{
		{
			name:     "empty run",
			installs: []CustomInstall{{Name: "helm"}},
			want:     `custom install "helm": run must not be empty`,
		},
		{
			name: "duplicate name",
			installs: []CustomInstall{
				{Name: "helm", Run: []string{"true"}},
				{Name: "helm", Run: []string{"true"}},
			},
			want: `custom install "helm": name must be unique`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name+" is refused", func(t *testing.T) {
			// Act
			err := validateCustomInstalls(tt.installs)

			// Assert
			assert.EqualError(t, err, tt.want)
		})
	}
}

func Test_validateEntryName(t *testing.T) {
	t.Run("accepts a safe name", func(t *testing.T) {
		// Act
		err := validateEntryName("marketplace", "acme-plugins_1.0")

		// Assert
		assert.NoError(t, err)
	})

	t.Run("refuses an empty name", func(t *testing.T) {
		// Act
		err := validateEntryName("custom install", "")

		// Assert
		assert.EqualError(t, err, "custom install: name must not be empty")
	})

	t.Run("refuses an unsafe name", func(t *testing.T) {
		// Act
		err := validateEntryName("marketplace", "../escape")

		// Assert
		assert.EqualError(t, err, `marketplace "../escape": name must match ^[a-zA-Z0-9._-]+$`)
	})
}

func Test_duplicateInstall(t *testing.T) {
	t.Run("unique names have no duplicate", func(t *testing.T) {
		// Act
		_, ok := duplicateInstall([]CustomInstall{{Name: "helm"}, {Name: "golangci-lint"}})

		// Assert
		assert.False(t, ok)
	})

	t.Run("returns the first repeated name", func(t *testing.T) {
		// Arrange
		installs := []CustomInstall{
			{Name: "helm"},
			{Name: "golangci-lint"},
			{Name: "golangci-lint"},
			{Name: "helm"},
		}

		// Act
		name, ok := duplicateInstall(installs)

		// Assert
		assert.True(t, ok)
		assert.Equal(t, "golangci-lint", name)
	})
}
