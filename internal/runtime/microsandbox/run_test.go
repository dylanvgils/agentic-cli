package microsandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClient_Run(t *testing.T) {
	creds := []sandbox.Credential{
		{
			Name:    "EXAMPLE_TOKEN",
			Hosts:   []string{"api.example.test"},
			Headers: []string{"Authorization"},
			Secret:  "test-secret",
		},
	}

	t.Run("refuses an invalid run id", func(t *testing.T) {
		// Arrange
		client := newTestClient(&fakeRunner{})

		// Act
		err := client.Run(sandbox.RunSpec{Image: "agentic-claude"})

		// Assert
		require.EqualError(t, err, `invalid run id ""`)
	})

	t.Run("runs msb interactively, labelled with its run", func(t *testing.T) {
		// Arrange
		client, call := stubRunInteractive()

		// Act
		err := client.Run(sandbox.RunSpec{
			RunID:    testRunID,
			Image:    "agentic-claude",
			ToolArgs: []string{"--help"},
		})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "run", call.args[0])
		assert.Contains(t, call.args, "--label=agentic.run="+string(testRunID))
		assert.Equal(t, []string{"agentic-claude", "--", "--help"}, call.args[len(call.args)-3:])
	})

	t.Run("passes credential secrets in msb's env, never in its args", func(t *testing.T) {
		// Arrange
		stubRunTempDir(t)
		client, call := stubRunInteractive()

		// Act
		err := client.Run(sandbox.RunSpec{
			RunID:       testRunID,
			Image:       "agentic-claude",
			Credentials: creds,
		})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"EXAMPLE_TOKEN=test-secret"}, call.env)
		assert.NotContains(t, strings.Join(call.args, " "), "test-secret")
	})

	t.Run("forwards a host var through a runtime-conf file removed after the run", func(t *testing.T) {
		// Arrange
		stubRunTempDir(t)
		t.Setenv("EXAMPLE_TOKEN", "test-secret")
		client, call := stubRunInteractive()

		// Act
		err := client.Run(sandbox.RunSpec{
			RunID: testRunID,
			Image: "agentic-claude",
			Env:   []string{"EXAMPLE_TOKEN"},
		})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "env:\n  \"EXAMPLE_TOKEN\": \"${EXAMPLE_TOKEN}\"\n", call.conf)
		assert.Equal(t, envConfPath(testRunID), call.confPath)
		assert.NoFileExists(t, call.confPath)
	})

	t.Run("passes credentials through a secret-conf file removed after the run", func(t *testing.T) {
		// Arrange
		stubRunTempDir(t)
		client, call := stubRunInteractive()

		// Act
		err := client.Run(sandbox.RunSpec{
			RunID:       testRunID,
			Image:       "agentic-claude",
			Credentials: creds,
		})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, secretConfPath(testRunID), call.secretConfPath)
		assert.NoFileExists(t, call.secretConfPath)
	})

	t.Run("routes through the proxy with the token only in msb's env", func(t *testing.T) {
		// Arrange
		stubRunTempDir(t)
		client, call := stubRunInteractive()
		apiKey := []sandbox.Credential{
			{
				Name:    "EXAMPLE_API_KEY",
				Hosts:   []string{"api.example.test"},
				Headers: []string{"X-Api-Key"},
				Secret:  "test-secret",
			},
		}
		rs := sandbox.RunSpec{
			RunID:       testRunID,
			Image:       "agentic-claude",
			Credentials: apiKey,
			Egress:      sandbox.EgressPolicy{Mode: sandbox.EgressMonitor},
		}
		route := ProxyRoute{
			Port:  "49153",
			Token: "test-token",
			CAPEM: []byte("test-ca"),
			Env:   []string{"EXAMPLE_API_KEY=agentic-placeholder"},
		}

		// Act
		err := client.RunThroughProxy(rs, route)

		// Assert
		require.NoError(t, err)
		joined := strings.Join(call.args, " ")
		assert.NotContains(t, joined, "test-token")
		assert.NotContains(t, joined, "test-secret")
		assert.NotContains(t, joined, "--secret", "the proxy injects instead of msb")
		assert.Contains(t, call.args, "--env=EXAMPLE_API_KEY=agentic-placeholder")
		assert.Contains(t, call.args, "--net-rule=allow@host:tcp:49153")
		assert.Contains(t, call.conf, `"HTTPS_PROXY": "${AGENTIC_GUEST_HTTPS_PROXY}"`)
		assert.Contains(t, call.conf, `"AGENTIC_PROXY_CA": "${AGENTIC_GUEST_AGENTIC_PROXY_CA}"`)
		assert.Contains(t, call.env, "AGENTIC_GUEST_HTTPS_PROXY=http://agentic:test-token@host.microsandbox.internal:49153")
		assert.Contains(t, call.env, "AGENTIC_GUEST_AGENTIC_PROXY_CA=test-ca")
		assert.NotContains(t, call.env, "HTTPS_PROXY=http://agentic:test-token@host.microsandbox.internal:49153", "msb's own calls skip the guest proxy")
		assert.NotContains(t, strings.Join(call.env, " "), "test-secret")
	})

	t.Run("passes integrations the proxy endpoint only in msb's env", func(t *testing.T) {
		// Arrange
		stubRunTempDir(t)
		client, call := stubRunInteractive()
		rs := sandbox.RunSpec{
			RunID:  testRunID,
			Image:  "agentic-claude",
			Egress: sandbox.EgressPolicy{Mode: sandbox.EgressEnforce, Integrations: []string{"maven"}},
		}
		route := ProxyRoute{
			Port:  "49153",
			Token: "test-token",
		}

		// Act
		err := client.RunThroughProxy(rs, route)

		// Assert
		require.NoError(t, err)
		assert.NotContains(t, strings.Join(call.args, " "), "test-token")
		assert.Contains(t, call.env, "AGENTIC_GUEST_AGENTIC_MAVEN_PROXY_PASSWORD=test-token")
	})
}

func TestClient_Run_registryLogin(t *testing.T) {
	// Arrange
	stubRunTempDir(t)
	client, call := stubRunInteractive()
	rs := sandbox.RunSpec{
		RunID:       testRunID,
		Image:       "agentic-claude",
		Credentials: []sandbox.Credential{testRegistryLogin},
		Dind:        sandbox.DindSpec{Enabled: true},
	}

	// Act
	err := client.Run(rs)

	// Assert
	require.NoError(t, err)
	assert.Contains(t, call.env, "AGENTIC_REGISTRY_1=test-secret")
	auth := guestRegistryAuth(t, call.env)
	username, placeholder, _ := strings.Cut(auth, ":")
	assert.Equal(t, "robot$test", username)
	assert.Contains(t, call.secretConf, placeholder, "msb swaps the placeholder docker sends")
	assert.NotContains(t, strings.Join(call.args, " "), "test-secret")
}

func TestClient_DryRun_registryLogin(t *testing.T) {
	// Arrange
	stubRunTempDir(t)
	client := newTestClient(&fakeRunner{})
	rs := sandbox.RunSpec{
		RunID:       testRunID,
		Image:       "agentic-claude",
		Credentials: []sandbox.Credential{testRegistryLogin},
		Dind:        sandbox.DindSpec{Enabled: true},
	}

	// Act
	var err error
	out := iostreamstest.CaptureOut(t, func() { err = client.DryRun(rs) })

	// Assert
	require.NoError(t, err)
	assert.Contains(t, out, "--runtime-conf="+dryRunEnvConfPlaceholder)
	assert.NotContains(t, out, "test-secret")
}

func Test_dockerConfig(t *testing.T) {
	login := sandbox.RegistryLogin{
		Host:        "registry.example.test",
		Username:    "robot$test",
		Placeholder: "test-placeholder",
	}
	placeholders := map[string]string{testRegistryLogin.Name: login.Placeholder}
	creds := []sandbox.Credential{testRegistryLogin}
	dind := sandbox.DindSpec{Enabled: true}
	route := &ProxyRoute{
		Port:   "49153",
		Token:  "test-token",
		Logins: []sandbox.RegistryLogin{login},
	}

	for _, tc := range []struct {
		name  string
		rs    sandbox.RunSpec
		route *ProxyRoute
		want  sandbox.DockerConfig
	}{
		{
			name:  "nothing without dind",
			route: route,
		},
		{
			name: "msb's own backend gets only the logins",
			rs:   sandbox.RunSpec{Credentials: creds, Dind: dind},
			want: sandbox.DockerConfig{Logins: []sandbox.RegistryLogin{login}},
		},
		{
			name:  "agentic-proxy adds the proxy",
			rs:    sandbox.RunSpec{Credentials: creds, Dind: dind},
			route: route,
			want: sandbox.DockerConfig{
				ProxyURL: "http://agentic:test-token@host.microsandbox.internal:49153",
				NoProxy:  routeNoProxy,
				Logins:   []sandbox.RegistryLogin{login},
			},
		},
		{
			name:  "nothing when the entrypoint is skipped without a login",
			rs:    sandbox.RunSpec{Dind: dind, SkipEntrypoint: true},
			route: route,
		},
		{
			name: "a login is kept when the entrypoint is skipped",
			rs:   sandbox.RunSpec{Credentials: creds, Dind: dind, SkipEntrypoint: true},
			want: sandbox.DockerConfig{Logins: []sandbox.RegistryLogin{login}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			config := dockerConfig(tc.rs, tc.route, placeholders)

			// Assert
			assert.Equal(t, tc.want, config)
		})
	}
}

func TestClient_DryRun(t *testing.T) {
	t.Run("prints the command without running it or its secrets", func(t *testing.T) {
		// Arrange
		stubRunTempDir(t)
		client := newTestClient(&fakeRunner{})
		creds := []sandbox.Credential{
			{
				Name:    "EXAMPLE_TOKEN",
				Hosts:   []string{"api.example.test"},
				Headers: []string{"Authorization"},
				Secret:  "test-secret",
			},
		}
		rs := sandbox.RunSpec{RunID: testRunID, Image: "agentic-claude", Credentials: creds}

		// Act
		var err error
		out := iostreamstest.CaptureOut(t, func() { err = client.DryRun(rs) })

		// Assert
		require.NoError(t, err)
		assert.Regexp(t, `(?s)^msb run \\\n.*  agentic-claude\n$`, out)
		assert.Contains(t, out, "--secret-conf="+dryRunSecretConfPlaceholder)
		assert.NotContains(t, out, "test-secret")
		assert.NoFileExists(t, secretConfPath(testRunID))
	})

	t.Run("shows a placeholder for the env file and writes none", func(t *testing.T) {
		// Arrange
		stubRunTempDir(t)
		t.Setenv("EXAMPLE_TOKEN", "test-secret")
		rs := sandbox.RunSpec{RunID: testRunID, Image: "agentic-claude", Env: []string{"EXAMPLE_TOKEN"}}

		// Act
		var err error
		out := iostreamstest.CaptureOut(t, func() { err = newTestClient(&fakeRunner{}).DryRun(rs) })

		// Assert
		require.NoError(t, err)
		assert.Contains(t, out, "--runtime-conf="+dryRunEnvConfPlaceholder)
		assert.NoFileExists(t, envConfPath(testRunID))
	})
}

func TestClient_DryRunThroughProxy(t *testing.T) {
	// Arrange
	rs := sandbox.RunSpec{
		RunID:  testRunID,
		Image:  "agentic-claude",
		Egress: sandbox.EgressPolicy{Mode: sandbox.EgressEnforce},
	}
	route := ProxyRoute{Port: "49153", Token: "test-token"}

	// Act
	var err error
	out := iostreamstest.CaptureOut(t, func() { err = newTestClient(&fakeRunner{}).DryRunThroughProxy(rs, route) })

	// Assert
	require.NoError(t, err)
	assert.Contains(t, out, "--net-rule=allow@host:tcp:49153")
	assert.NotContains(t, out, "test-token")
}

func Test_buildRunArgs(t *testing.T) {
	for _, tc := range []struct {
		name     string
		rs       sandbox.RunSpec
		wantTail []string
	}{
		{
			name:     "passes the image and tool args after --",
			rs:       sandbox.RunSpec{Image: "agentic-claude", ToolArgs: []string{"-p", "hi"}},
			wantTail: []string{"agentic-claude", "--", "-p", "hi"},
		},
		{
			name: "omits -- without tool args",
			rs:   sandbox.RunSpec{RunID: testRunID, Image: "agentic-claude"},
			wantTail: []string{
				"--label=project=agentic-cli",
				"--label=agentic.run=" + string(testRunID),
				"--net=public",
				"agentic-claude",
			},
		},
		{
			name: "labels the VM with its disks",
			rs: sandbox.RunSpec{
				RunID: testRunID,
				Image: "agentic-claude",
				Mounts: []sandbox.Mount{
					{Source: "app", Target: "/workspace/node_modules", Named: true, Disk: true},
				},
			},
			wantTail: []string{
				"--label=project=agentic-cli",
				"--label=agentic.run=" + string(testRunID),
				"--label=agentic.disk.app-disk=true",
				"--mount-named=agentic-app-disk:/workspace/node_modules:kind=disk,size=20G",
				"--net=public",
				"agentic-claude",
			},
		},
		{
			name:     "passes only the tool args the entrypoint leaves",
			rs:       sandbox.RunSpec{Image: "img", SkipEntrypoint: true, ToolArgs: []string{"bash", "-l"}},
			wantTail: []string{"--entrypoint=bash", "img", "--", "-l"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			args, err := buildRunArgs(tc.rs, nil, nil, nil)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.wantTail, args[len(args)-len(tc.wantTail):])
		})
	}

	t.Run("puts the flags and env args before the image", func(t *testing.T) {
		// Arrange
		rs := sandbox.RunSpec{
			Image:         "img",
			ContainerHome: "/home/claude",
			Limits:        sandbox.ResourceLimits{CPUs: "2"},
			Mounts:        []sandbox.Mount{{Source: "/example.test/data", Target: "/data"}},
			Ports:         []sandbox.PortMapping{{Host: 8080, Guest: 80}},
			Egress: sandbox.EgressPolicy{
				Mode:  sandbox.EgressEnforce,
				Rules: []sandbox.AllowRule{{Host: "api.example.test"}},
			},
		}

		// Act
		args, err := buildRunArgs(rs, []string{"--runtime-conf=/example.test/env.yaml"}, nil, nil)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "run", args[0])
		image := slices.Index(args, "img")
		for _, flag := range []string{
			"--quiet",
			"--label=project=agentic-cli",
			"--cpus=2",
			"--mount-dir=/example.test/data:/data:stat-virt=off",
			"--net-default-egress=deny",
			"--port=127.0.0.1:8080:80",
			"--runtime-conf=/example.test/env.yaml",
		} {
			assert.Contains(t, args, flag)
			assert.Less(t, slices.Index(args, flag), image)
		}
	})

	t.Run("leaves out the ephemeral dirs, since the VM root is writable", func(t *testing.T) {
		// Arrange
		rs := sandbox.RunSpec{Image: "img", EphemeralDirs: []sandbox.EphemeralDir{{Path: "/tmp", Size: "1g"}}}

		// Act
		args, err := buildRunArgs(rs, nil, nil, nil)

		// Assert
		require.NoError(t, err)
		assert.NotContains(t, strings.Join(args, " "), "tmpfs")
	})

	t.Run("returns a helper's error", func(t *testing.T) {
		// Arrange
		rs := sandbox.RunSpec{Image: "img", Limits: sandbox.ResourceLimits{CPUs: "many"}}

		// Act
		_, err := buildRunArgs(rs, nil, nil, nil)

		// Assert
		assert.ErrorContains(t, err, `invalid cpus "many"`)
	})
}

func Test_buildLimitArgs(t *testing.T) {
	t.Run("maps limits and ignores the pids limit", func(t *testing.T) {
		// Act
		args, err := buildLimitArgs(sandbox.ResourceLimits{PidsLimit: "1024", CPUs: "1.5", Memory: "4g"})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"--cpus=2", "--memory=4G"}, args)
	})

	t.Run("rejects an invalid cpus value", func(t *testing.T) {
		// Act
		_, err := buildLimitArgs(sandbox.ResourceLimits{CPUs: "many"})

		// Assert
		assert.ErrorContains(t, err, `invalid cpus "many"`)
	})
}

func Test_buildVolumeArgs(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	rs := sandbox.RunSpec{Mounts: []sandbox.Mount{
		{Source: dir, Target: "/workspace", Options: []string{"rw"}},
		{Source: "cache-vol", Target: "/cache", Named: true},
	}}

	// Act
	args := buildVolumeArgs(rs)

	// Assert
	assert.Equal(t, []string{
		"--mount-dir=" + dir + ":/workspace:stat-virt=off",
		"--mount-named=agentic-cache-vol:/cache:" + ownerOptions(),
	}, args)
}

func Test_namedVolumeArg(t *testing.T) {
	for _, tc := range []struct {
		name     string
		readOnly bool
		disk     bool
		want     string
	}{
		{name: "owns the volume by the host user", want: "--mount-named=agentic-maven:/home/claude/.m2:" + ownerOptions()},
		{
			name:     "adds ro before the owner",
			readOnly: true,
			want:     "--mount-named=agentic-maven:/home/claude/.m2:ro," + ownerOptions(),
		},
		{
			name: "mounts a disk without an owner",
			disk: true,
			want: "--mount-named=agentic-maven-disk:/home/claude/.m2:kind=disk,size=20G",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			m := sandbox.Mount{
				Source:   "maven",
				Target:   "/home/claude/.m2",
				Named:    true,
				Disk:     tc.disk,
				ReadOnly: tc.readOnly,
			}

			// Act
			result := namedVolumeArg(m)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_buildNetworkArgs(t *testing.T) {
	rules := []sandbox.AllowRule{{Host: "api.example.test"}}
	route := &ProxyRoute{Port: "49153"}
	routed := []string{"--net-default-egress=deny", "--net-rule=allow@host:tcp:49153"}

	for _, tc := range []struct {
		name   string
		egress sandbox.EgressPolicy
		route  *ProxyRoute
		want   []string
	}{
		{
			name:   "allows only the public internet with the proxy off",
			egress: sandbox.EgressPolicy{Rules: rules},
			want:   []string{"--net=public"},
		},
		{
			name:  "a route with the proxy off still allows only the public internet",
			route: route,
			want:  []string{"--net=public"},
		},
		{
			name:   "a route allows only the proxy's host port",
			egress: sandbox.EgressPolicy{Mode: sandbox.EgressEnforce, Rules: rules},
			route:  route,
			want:   routed,
		},
		{
			name:   "a route allows only the proxy's host port in monitor mode too",
			egress: sandbox.EgressPolicy{Mode: sandbox.EgressMonitor, Rules: rules},
			route:  route,
			want:   routed,
		},
		{
			name:   "denies egress but DNS and the allowlist, intercepting HTTPS",
			egress: sandbox.EgressPolicy{Mode: sandbox.EgressEnforce, Rules: rules},
			want: []string{
				"--net-default-egress=deny",
				"--tls-intercept",
				"--net-rule=allow@dns",
				"--net-rule=allow@api.example.test:tcp:80",
				"--net-rule=allow@api.example.test:tcp:443",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			args, err := buildNetworkArgs(tc.egress, tc.route)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, args)
		})
	}

	t.Run("refuses monitor mode", func(t *testing.T) {
		// Act
		_, err := buildNetworkArgs(sandbox.EgressPolicy{Mode: sandbox.EgressMonitor}, nil)

		// Assert
		assert.EqualError(t, err, "msb can't run the proxy in monitor mode")
	})
}

func Test_netRuleTargets(t *testing.T) {
	t.Run("sorts, dedupes and skips blanks", func(t *testing.T) {
		// Act
		targets, err := netRuleTargets([]string{"b.example.test", "", "a.example.test", "b.example.test"})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"a.example.test", "b.example.test"}, targets)
	})

	t.Run("refuses the list when an entry is refused", func(t *testing.T) {
		// Act
		targets, err := netRuleTargets([]string{"api.example.test", "public"})

		// Assert
		require.ErrorContains(t, err, `msb can't allow "public"`)
		assert.Nil(t, targets)
	})
}

func Test_netRuleTarget(t *testing.T) {
	for _, tc := range []struct {
		name  string
		entry string
		want  string
	}{
		{name: "keeps an exact host", entry: "api.example.test", want: "api.example.test"},
		{name: "a dot suffix becomes a wildcard", entry: ".example.test", want: "*.example.test"},
		{name: "a wildcard suffix stays a wildcard", entry: "*.example.test", want: "*.example.test"},
		{name: "normalizes case, spaces and a trailing dot", entry: " API.Example.Test. ", want: "api.example.test"},
		{name: "returns nothing for a blank entry", entry: "  ", want: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			target, err := netRuleTarget(tc.entry)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, target)
		})
	}

	t.Run("refuses entries msb would read as more than a hostname", func(t *testing.T) {
		for _, entry := range []string{
			"public",                  // msb address group
			"any",                     // msb address group
			"10.0.0.0/8",              // CIDR
			"2001:db8::1",             // IPv6
			"api.example.test:8443",   // port
			".test",                   // single-label suffix
			"*",                       // bare wildcard
			"*example.test",           // wildcard without a dot
			"domain=api.example.test", // msb rule syntax
		} {
			// Act
			_, err := netRuleTarget(entry)

			// Assert
			assert.ErrorContains(t, err, fmt.Sprintf("msb can't allow %q", entry))
		}
	})
}

func Test_buildPortArgs(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ports []sandbox.PortMapping
		want  []string
	}{
		{
			name:  "no ports",
			ports: nil,
			want:  nil,
		},
		{
			name: "binds each port to loopback",
			ports: []sandbox.PortMapping{
				{Host: 3000, Guest: 3000},
				{Host: 8080, Guest: 80},
			},
			want: []string{
				"--port=127.0.0.1:3000:3000",
				"--port=127.0.0.1:8080:80",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			args := buildPortArgs(sandbox.RunSpec{Ports: tc.ports})

			// Assert
			assert.Equal(t, tc.want, args)
		})
	}
}

func Test_buildCredentialArgs(t *testing.T) {
	for _, tc := range []struct {
		name  string
		creds []sandbox.Credential
		want  []string
	}{
		{
			name:  "passes the secret file",
			creds: []sandbox.Credential{{Name: "EXAMPLE_TOKEN"}},
			want:  []string{"--secret-conf=/example.test/secrets.yaml"},
		},
		{
			name: "gives aliases their credential's placeholder, then sets the host env",
			creds: []sandbox.Credential{
				{
					Name:    "GITHUB_TOKEN",
					Aliases: []string{"GH_TOKEN"},
					HostEnv: []string{"GH_HOST=acme.ghe.com"},
				},
				{Name: "EXAMPLE_TOKEN", Aliases: []string{"EXAMPLE_KEY"}},
			},
			want: []string{
				"--secret-conf=/example.test/secrets.yaml",
				"--env=GH_TOKEN=github_pat_example",
				"--env=GH_HOST=acme.ghe.com",
				"--env=EXAMPLE_KEY=agentic-example",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			placeholders := map[string]string{"GITHUB_TOKEN": "github_pat_example", "EXAMPLE_TOKEN": "agentic-example"}

			// Act
			args := buildCredentialArgs(sandbox.RunSpec{Credentials: tc.creds}, placeholders, "/example.test/secrets.yaml")

			// Assert
			assert.Equal(t, tc.want, args)
		})
	}
}

func Test_credentialEnv(t *testing.T) {
	// Arrange
	rs := sandbox.RunSpec{Credentials: []sandbox.Credential{
		{Name: "EXAMPLE_TOKEN", Aliases: []string{"EXAMPLE_KEY"}, Secret: "test-secret"},
		{Name: "OTHER_KEY", Secret: "other-secret"},
	}}

	// Act
	env := credentialEnv(rs)

	// Assert
	assert.Equal(t, []string{"EXAMPLE_TOKEN=test-secret", "OTHER_KEY=other-secret"}, env)
}

func Test_buildDockerArgs(t *testing.T) {
	for _, tc := range []struct {
		name string
		rs   sandbox.RunSpec
		want []string
	}{
		{name: "none without dind"},
		{
			name: "dind adds an owned disk and the dockerd init",
			rs:   sandbox.RunSpec{Dind: sandbox.DindSpec{Enabled: true}},
			want: []string{
				"--mount-owned=/var/lib/docker:kind=disk,size=20G",
				"--init=/usr/local/bin/agentic-dockerd-init",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			args := buildDockerArgs(tc.rs)

			// Assert
			assert.Equal(t, tc.want, args)
		})
	}
}

func Test_buildEntrypointArgs(t *testing.T) {
	for _, tc := range []struct {
		name     string
		rs       sandbox.RunSpec
		wantArgs []string
		wantRest []string
	}{
		{
			name:     "keeps the image's entrypoint by default",
			rs:       sandbox.RunSpec{ToolArgs: []string{"--help"}},
			wantRest: []string{"--help"},
		},
		{
			name:     "skipping the entrypoint makes the first tool arg the entrypoint",
			rs:       sandbox.RunSpec{SkipEntrypoint: true, ToolArgs: []string{"bash", "-l"}},
			wantArgs: []string{"--entrypoint=bash"},
			wantRest: []string{"-l"},
		},
		{
			name: "a registry login keeps the dockerd entrypoint, which skips the tool's",
			rs: sandbox.RunSpec{
				SkipEntrypoint: true,
				ToolArgs:       []string{"bash", "-l"},
				Credentials:    []sandbox.Credential{testRegistryLogin},
				Dind:           sandbox.DindSpec{Enabled: true},
			},
			wantArgs: []string{
				"--env=AGENTIC_SKIP_ENTRYPOINT=1",
				"--entrypoint=/usr/local/bin/agentic-dockerd-entrypoint",
			},
			wantRest: []string{"bash", "-l"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			args, rest, err := buildEntrypointArgs(tc.rs)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.wantArgs, args)
			assert.Equal(t, tc.wantRest, rest)
		})
	}

	t.Run("skipping the entrypoint without a command errors", func(t *testing.T) {
		// Act
		_, _, err := buildEntrypointArgs(sandbox.RunSpec{SkipEntrypoint: true})

		// Assert
		assert.ErrorContains(t, err, "on microsandbox needs a command")
	})
}

func Test_mountArg(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, ".claude.json")
	require.NoError(t, os.WriteFile(file, []byte("{}"), 0o600))

	for _, tc := range []struct {
		name  string
		mount sandbox.Mount
		want  string
	}{
		{
			name:  "mounts a directory with --mount-dir",
			mount: sandbox.Mount{Source: dir, Target: "/workspace"},
			want:  "--mount-dir=" + dir + ":/workspace:stat-virt=off",
		},
		{
			name:  "mounts a file with --mount-file",
			mount: sandbox.Mount{Source: file, Target: "/home/claude/.claude.json"},
			want:  "--mount-file=" + file + ":/home/claude/.claude.json:stat-virt=off",
		},
		{
			name:  "adds ro and drops other options",
			mount: sandbox.Mount{Source: dir, Target: "/workspace", ReadOnly: true, Options: []string{"z"}},
			want:  "--mount-dir=" + dir + ":/workspace:ro,stat-virt=off",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := mountArg(tc.mount)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}
