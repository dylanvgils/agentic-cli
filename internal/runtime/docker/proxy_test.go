package docker

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStartProxy(t *testing.T) {
	client := newTestClient()

	stubTiming(t, client, func(tm *timing) { tm.proxyReadyTimeout = 0 })

	t.Run("creates, then boots the proxy", func(t *testing.T) {
		// Arrange
		get := stubProxyDocker(t, client, "true")
		stubDockerRunWithStdinCapture(t, client, nil)
		rs := newProxyRun(t, sandbox.RunSpec{
			Credentials: testCredentials,
			Egress:      sandbox.EgressPolicy{CA: testProxyCA},
		})
		handle := newTestProxyHandle(t, client, rs)

		// Act
		err := client.startProxy(handle, nil)

		// Assert
		require.NoError(t, err)
		assert.NotNil(t, findCall(get(), "create"))
		assert.NotNil(t, findCall(get(), "network", "connect", networkName, handle.container))
	})

	t.Run("fails when the create fails", func(t *testing.T) {
		// Arrange
		stubProxyDocker(t, client, "true", "create")
		rs := newProxyRun(t, sandbox.RunSpec{})
		handle := newTestProxyHandle(t, client, rs)

		// Act
		err := client.startProxy(handle, nil)

		// Assert
		require.ErrorContains(t, err, "create proxy")
	})

	t.Run("fails when interrupted while starting", func(t *testing.T) {
		// Arrange
		stubProxyDocker(t, client, "true")
		rs := newProxyRun(t, sandbox.RunSpec{})
		interrupt := make(chan os.Signal, 1)
		interrupt <- os.Interrupt
		handle := newTestProxyHandle(t, client, rs)

		// Act
		err := client.startProxy(handle, interrupt)

		// Assert
		require.EqualError(t, err, "interrupted while starting egress proxy")
	})
}

func TestClient_createProxy(t *testing.T) {
	client := newTestClient()

	t.Run("creates a hardened sidecar on the run network without starting it", func(t *testing.T) {
		// Arrange
		get := stubProxyDocker(t, client, "true")
		rs := newProxyRun(t, sandbox.RunSpec{
			Egress: sandbox.EgressPolicy{Rules: []sandbox.AllowRule{{Host: "api.anthropic.com"}}},
		})
		rs.container = "agentic-claude-abc"
		handle := newTestProxyHandle(t, client, rs)

		// Act
		err := client.createProxy(handle)

		// Assert
		require.NoError(t, err)
		calls := get()
		createArgs := findCall(calls, "create")

		assert.Nil(t, findCall(calls, "network", "create"), "startSidecars creates the run network")
		assert.Nil(t, findCall(calls, "start"))

		assert.Contains(t, createArgs, "--network=agentic-run-abc")
		assert.Contains(t, createArgs, "--read-only")
		assert.Contains(t, createArgs, "--pull=never")
		assert.Contains(t, createArgs, "--pids-limit="+sandbox.DefaultLimits.PidsLimit)
		assert.Contains(t, createArgs, "--memory="+sandbox.DefaultLimits.Memory)
		assert.Contains(t, createArgs, "--network-alias=agentic-proxy")
		assert.Contains(t, createArgs, "--dns-option=timeout:1")
		assert.Contains(t, createArgs, "--dns-option=attempts:3")
		assert.Contains(t, createArgs, "--cap-drop=ALL")
		assert.Contains(t, createArgs, "--security-opt=no-new-privileges:true")
		assert.Contains(t, createArgs, "--user="+testUser.String(), "runs as the tool's user, who owns its credential files")
		assert.Contains(t, createArgs, "--env=AGENTIC_PROXY_ADDR=:3128")
		assert.Contains(t, createArgs, `--env=AGENTIC_PROXY_RULES=[{"host":"api.anthropic.com"}]`)
		assert.Contains(t, createArgs, "--env=AGENTIC_PROXY_MONITOR=false")
		assert.Contains(t, createArgs, "--env=AGENTIC_PROXY_LOG="+proxyLogMountDir+"/proxy_abc.jsonl")
		assert.Contains(t, createArgs, "--volume="+handle.logPath+":"+proxyLogMountDir+"/proxy_abc.jsonl", "only the run's own log file is mounted")
		assert.FileExists(t, handle.logPath)
		assert.True(t, hasArgWithPrefix(createArgs, "--env=AGENTIC_PROXY_TZ_OFFSET="))
		assert.Contains(t, createArgs, "--label=agentic.owner=agentic-claude-abc")
		assert.Contains(t, createArgs, "--label=agentic.run="+string(testRunID))
		assert.True(t, hasArgWithPrefix(createArgs, "--label=agentic.started="))
		assert.Equal(t, sidecars.ProxyImage, createArgs[len(createArgs)-1])
	})

	t.Run("restricts clients to the run network's subnets", func(t *testing.T) {
		// Arrange
		get := stubProxyDocker(t, client, "true")
		rs := newProxyRun(t, sandbox.RunSpec{})
		handle := newTestProxyHandle(t, client, rs)

		// Act
		err := client.createProxy(handle)

		// Assert
		require.NoError(t, err)
		calls := get()
		assert.NotNil(t, findCall(calls, "network", "inspect", "--format={{range .IPAM.Config}}{{.Subnet}} {{end}}", "agentic-run-abc"), "the subnets are the run network's")
		assert.Contains(t, findCall(calls, "create"), "--env="+proxy.EnvClientNets+"=172.30.0.0/16", "other containers on the egress network may not use the proxy")
	})

	t.Run("credentials add their files and an anonymous volume", func(t *testing.T) {
		// Arrange
		get := stubProxyDocker(t, client, "true")
		rs := newProxyRun(t, sandbox.RunSpec{
			Credentials: testCredentials,
			Egress:      sandbox.EgressPolicy{CA: testProxyCA},
		})
		handle := newTestProxyHandle(t, client, rs)

		// Act
		err := client.createProxy(handle)

		// Assert
		require.NoError(t, err)
		createArgs := findCall(get(), "create")
		assert.Contains(t, createArgs, "--env=AGENTIC_PROXY_CA_DIR="+proxyCredentialsDir)
		assert.Contains(t, createArgs, "--env=AGENTIC_PROXY_CREDENTIALS="+proxyCredentialsDir+"/"+proxyCredentialsFile)
		assert.Contains(t, createArgs, "--volume="+proxyRunMountDir, "an anonymous volume has no host path")
		for _, arg := range createArgs {
			assert.NotContains(t, arg, "test-secret")
		}
	})

	t.Run("path rules add their env, the CA files and an anonymous volume", func(t *testing.T) {
		// Arrange
		get := stubProxyDocker(t, client, "true")
		rules := []sandbox.AllowRule{{Host: "raw.example.test", Paths: []string{"/org/repo/**"}}}
		rs := newProxyRun(t, sandbox.RunSpec{Egress: sandbox.EgressPolicy{
			Rules: rules,
			CA:    testProxyCA,
		}})
		handle := newTestProxyHandle(t, client, rs)

		// Act
		err := client.createProxy(handle)

		// Assert
		require.NoError(t, err)
		createArgs := findCall(get(), "create")
		assert.Contains(t, createArgs, `--env=AGENTIC_PROXY_RULES=[{"host":"raw.example.test","paths":["/org/repo/**"]}]`)
		assert.Contains(t, createArgs, "--env=AGENTIC_PROXY_CA_DIR="+proxyCredentialsDir)
		assert.Contains(t, createArgs, "--volume="+proxyRunMountDir)
	})

	t.Run("without credentials nothing is mounted", func(t *testing.T) {
		// Arrange
		get := stubProxyDocker(t, client, "true")
		rs := newProxyRun(t, sandbox.RunSpec{})
		handle := newTestProxyHandle(t, client, rs)

		// Act
		err := client.createProxy(handle)

		// Assert
		require.NoError(t, err)
		createArgs := findCall(get(), "create")
		assert.False(t, hasArgWithPrefix(createArgs, "--env=AGENTIC_PROXY_CA_DIR="))
		assert.NotContains(t, createArgs, "--volume="+proxyRunMountDir)
	})

	t.Run("creates nothing when the run network's subnets can't be read", func(t *testing.T) {
		// Arrange
		var calls []dockerCall
		stubDockerRun(t, client, func(args ...string) (string, error) {
			calls = append(calls, dockerCall{args: args})
			if args[len(args)-1] == networkName {
				return sandbox.LabelProjectVal + "\n", nil
			}
			return "", nil
		})
		rs := newProxyRun(t, sandbox.RunSpec{})
		handle := newTestProxyHandle(t, client, rs)

		// Act
		err := client.createProxy(handle)

		// Assert
		require.ErrorContains(t, err, "has no subnet")
		assert.Nil(t, findCall(calls, "create"))
	})
}

func Test_proxyHandle_createLogFile(t *testing.T) {
	t.Run("creates an empty file", func(t *testing.T) {
		// Arrange
		h := proxyHandle{logPath: filepath.Join(t.TempDir(), "proxy_abc.jsonl")}

		// Act
		err := h.createLogFile()

		// Assert
		require.NoError(t, err)
		got, err := os.ReadFile(h.logPath)
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("existing file is refused", func(t *testing.T) {
		// Arrange
		h := proxyHandle{logPath: filepath.Join(t.TempDir(), "proxy_abc.jsonl")}
		require.NoError(t, os.WriteFile(h.logPath, nil, 0o600))

		// Act
		err := h.createLogFile()

		// Assert
		assert.ErrorContains(t, err, "create proxy log")
	})
}

func TestNewProxyHandle(t *testing.T) {
	client := newTestClient()

	t.Run("refuses a spec without a host user", func(t *testing.T) {
		// Act
		_, err := client.newProxyHandle(toolRun{
			RunSpec: sandbox.RunSpec{Egress: sandbox.EgressPolicy{Mode: sandbox.EgressEnforce}},
		})

		// Assert
		assert.ErrorIs(t, err, errNoHostUser)
	})

	t.Run("refuses a decrypting run without a CA", func(t *testing.T) {
		// Arrange
		rs := toolRun{RunSpec: sandbox.RunSpec{
			User:        &testUser,
			Credentials: testCredentials,
		}}

		// Act
		_, err := client.newProxyHandle(rs)

		// Assert
		require.ErrorContains(t, err, "no proxy CA")
	})

	t.Run("logs to the run's proxy log", func(t *testing.T) {
		// Arrange
		rs := toolRun{RunSpec: sandbox.RunSpec{User: &testUser}, proxyLog: "/example.test/logs/proxy_abc.jsonl"}

		// Act
		handle, err := client.newProxyHandle(rs)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, rs.proxyLog, handle.logPath)
	})

	t.Run("points the integrations at the sidecar", func(t *testing.T) {
		// Arrange
		rs := toolRun{
			RunSpec: sandbox.RunSpec{User: &testUser, Egress: sandbox.EgressPolicy{Integrations: []string{"maven"}}},
		}

		// Act
		handle, err := client.newProxyHandle(rs)

		// Assert
		require.NoError(t, err)
		assert.Contains(t, handle.integrationEnv, "AGENTIC_MAVEN_PROXY_HOST=agentic-proxy")
	})

	for _, tc := range []struct {
		name        string
		mode        sandbox.EgressMode
		wantMonitor bool
	}{
		{name: "enforce mode does not monitor", mode: sandbox.EgressEnforce},
		{name: "monitor mode monitors", mode: sandbox.EgressMonitor, wantMonitor: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			rs := toolRun{RunSpec: sandbox.RunSpec{User: &testUser, Egress: sandbox.EgressPolicy{Mode: tc.mode}}}

			// Act
			handle, err := client.newProxyHandle(rs)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.wantMonitor, handle.monitor)
		})
	}
}

// Test_proxyHandle_decrypts pins the proxy's decrypted hosts to the CA scope.
func Test_proxyHandle_decrypts(t *testing.T) {
	cred := sandbox.Credential{
		Name:    "API_TOKEN",
		Hosts:   []string{"API.example.test."},
		Headers: []string{"Authorization"},
		Secret:  "test-secret",
	}
	pathRule := sandbox.AllowRule{
		Host:  "Raw.Example.Test.",
		Paths: []string{"/org/**"},
	}
	wholeRules := []sandbox.AllowRule{
		{Host: "whole.example.test"},
		{Host: "*.wild.example.test"},
	}

	for _, tc := range []struct {
		name  string
		creds []sandbox.Credential
		rules []sandbox.AllowRule
	}{
		{
			name: "nothing",
		},
		{
			name:  "whole-host and wildcard rules only",
			rules: wholeRules,
		},
		{
			name:  "credentials only",
			creds: []sandbox.Credential{cred},
		},
		{
			name:  "path rules only",
			rules: []sandbox.AllowRule{pathRule},
		},
		{
			name:  "credential host with a path rule",
			creds: []sandbox.Credential{cred},
			rules: []sandbox.AllowRule{
				pathRule,
				{
					Host:  "api.example.test",
					Paths: []string{"/v1/**"},
				},
			},
		},
		{
			name:  "everything",
			creds: []sandbox.Credential{cred},
			rules: append([]sandbox.AllowRule{pathRule}, wholeRules...),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			creds, _, err := proxyCredentials(tc.creds)
			require.NoError(t, err)
			rules, err := proxyRules(tc.rules)
			require.NoError(t, err)
			h := proxyHandle{
				credentials: creds,
				rules:       rules,
			}

			// Act
			hosts := proxy.DecryptedHosts(creds, rules)
			decrypts := h.decrypts()

			// Assert
			want := sandbox.DecryptedHosts(tc.creds, tc.rules)
			assert.Equal(t, want, hosts)
			assert.Equal(t, len(want) > 0, decrypts)
		})
	}
}

func Test_proxyHandle_toolEnvArgs(t *testing.T) {
	t.Run("adds the placeholders and integrations' env", func(t *testing.T) {
		// Arrange
		h := proxyHandle{
			credentialEnv:  []string{"EXAMPLE_API_KEY=placeholder"},
			integrationEnv: []string{"MAVEN_ARGS=--example"},
		}

		// Act
		args := h.toolEnvArgs(false)

		// Assert
		assert.Contains(t, args, "--env=HTTPS_PROXY=http://agentic-proxy:3128")
		assert.Contains(t, args, "--env=EXAMPLE_API_KEY=placeholder")
		assert.Contains(t, args, "--env=MAVEN_ARGS=--example")
	})
}

func Test_proxyEnvArgs(t *testing.T) {
	t.Run("points at the proxy, excludes loopback and makes node read the proxy vars", func(t *testing.T) {
		// Act
		args := proxyEnvArgs(false)

		// Assert
		assert.Contains(t, args, "--env=HTTPS_PROXY=http://agentic-proxy:3128")
		assert.Contains(t, args, "--env=NO_PROXY=localhost,127.0.0.1")
	})

	t.Run("dind excludes the docker sidecar", func(t *testing.T) {
		// Act
		args := proxyEnvArgs(true)

		// Assert
		assert.Contains(t, args, "--env=NO_PROXY=localhost,127.0.0.1,agentic-docker")
	})
}

func Test_proxyHandle_boot(t *testing.T) {
	client := newTestClient()

	stubTiming(t, client, func(tm *timing) { tm.proxyReadyTimeout = 0 })
	rs := toolRun{RunSpec: sandbox.RunSpec{
		User:        &testUser,
		Credentials: testCredentials,
		Egress:      sandbox.EgressPolicy{CA: testProxyCA},
	}}

	t.Run("copies the run's CA and the credentials in before start, then connects to the egress network", func(t *testing.T) {
		// Arrange
		var callsAtCopy int
		get := stubProxyDocker(t, client, "true")
		stdin := stubDockerRunWithStdinCapture(t, client, nil)
		f := fakeOf(client)
		orig := f.runWithStdin
		f.runWithStdin = func(r io.Reader, args ...string) (string, error) {
			callsAtCopy = len(get())
			return orig(r, args...)
		}
		handle, err := client.newProxyHandle(rs)
		require.NoError(t, err)

		// Act
		err = handle.boot()

		// Assert
		require.NoError(t, err)
		calls := get()
		require.Len(t, stdin(), 1)
		assert.Equal(t, []string{"cp", "--archive", "-", handle.container + ":" + proxyRunMountDir}, stdin()[0].args)
		assert.Nil(t, findCall(calls[:callsAtCopy], "start", handle.container), "credentials must be in place before the proxy starts")
		assert.NotNil(t, findCall(calls[callsAtCopy:], "start", handle.container))
		assert.Equal(t, []string{"network", "connect", networkName, handle.container}, findCall(calls, "network", "connect"))

		files := readTar(t, stdin()[0].input)
		for _, name := range []string{proxy.CACertFile, proxy.CAKeyFile, proxyCredentialsFile} {
			entry := proxyCredentialsSubdir + "/" + name
			require.Contains(t, files, entry)
			assert.Equal(t, testUser.UID, files[entry].header.Uid, name)
		}

		var loaded []proxy.Credential
		require.NoError(t, json.Unmarshal(files[proxyCredentialsSubdir+"/"+proxyCredentialsFile].content, &loaded))
		assert.Equal(t, handle.credentials, loaded)
		require.Len(t, loaded, 1)
		assert.Equal(t, redact.String("test-secret"), loaded[0].Secret)

		assert.Equal(t, testProxyCA.CertPEM, files[proxyCredentialsSubdir+"/"+proxy.CACertFile].content, "the tool must trust the CA the proxy got")
		assert.Equal(t, testProxyCA.KeyPEM, files[proxyCredentialsSubdir+"/"+proxy.CAKeyFile].content)
	})

	t.Run("a failed copy starts nothing", func(t *testing.T) {
		// Arrange
		get := stubProxyDocker(t, client, "true")
		stubDockerRunWithStdinCapture(t, client, fmt.Errorf("stub: cp failed"))
		handle, err := client.newProxyHandle(rs)
		require.NoError(t, err)

		// Act
		err = handle.boot()

		// Assert
		require.ErrorContains(t, err, "copy proxy credentials")
		assert.Nil(t, findCall(get(), "start"))
	})

	t.Run("a proxy that exits on start isn't connected", func(t *testing.T) {
		// Arrange
		get := stubProxyDocker(t, client, "false")
		stubDockerRunWithStdinCapture(t, client, nil)
		handle, err := client.newProxyHandle(rs)
		require.NoError(t, err)

		// Act
		err = handle.boot()

		// Assert
		require.ErrorContains(t, err, "proxy exited on start")
		assert.Nil(t, findCall(get(), "network", "connect"))
	})

	t.Run("without credentials nothing is copied", func(t *testing.T) {
		// Arrange
		get := stubProxyDocker(t, client, "true")
		stdin := stubDockerRunWithStdinCapture(t, client, nil)
		handle, err := client.newProxyHandle(toolRun{RunSpec: sandbox.RunSpec{User: &testUser}})
		require.NoError(t, err)

		// Act
		err = handle.boot()

		// Assert
		require.NoError(t, err)
		assert.Empty(t, stdin())
		assert.NotNil(t, findCall(get(), "network", "connect", networkName, handle.container))
	})
}

func Test_proxyHandle_checkStarted(t *testing.T) {
	client := newTestClient()

	stubTiming(t, client, func(tm *timing) { tm.proxyReadyTimeout = 0 })
	creds := []proxy.Credential{
		{
			Hosts:       []string{"api.example.test"},
			Headers:     []string{"X-Api-Key"},
			Placeholder: "agentic-0123456789abcdef",
			Secret:      "test-secret",
		},
	}

	t.Run("ready proxy passes without waiting for the timeout", func(t *testing.T) {
		// Arrange
		stubDockerRunBySubcmd(t, client, map[string]string{
			"logs":    "level=INFO msg=" + proxy.ReadyMessage + " addr=[::]:3128\n",
			"inspect": "false\n",
		})
		handle := proxyHandle{client: client, container: "agentic-proxy-abc", credentials: creds}

		// Act
		err := handle.checkStarted()

		// Assert
		assert.NoError(t, err)
	})

	t.Run("running proxy without a ready line passes at the timeout", func(t *testing.T) {
		// Arrange
		stubDockerRunBySubcmd(t, client, map[string]string{"inspect": "true\n"})
		handle := proxyHandle{client: client, container: "agentic-proxy-abc", credentials: creds}

		// Act
		err := handle.checkStarted()

		// Assert
		assert.NoError(t, err)
	})

	t.Run("exited proxy fails with its logs", func(t *testing.T) {
		// Arrange
		stubDockerRunBySubcmd(t, client, map[string]string{"inspect": "false\n", "logs": "load proxy CA: bad key\n"})
		handle := proxyHandle{client: client, container: "agentic-proxy-abc", credentials: creds}

		// Act
		err := handle.checkStarted()

		// Assert
		require.ErrorContains(t, err, "proxy exited on start")
		assert.ErrorContains(t, err, "load proxy CA: bad key")
	})

	t.Run("without credentials nothing is checked", func(t *testing.T) {
		// Arrange
		get := stubDockerRunCapture(t, client)
		handle := proxyHandle{client: client, container: "agentic-proxy-abc"}

		// Act
		err := handle.checkStarted()

		// Assert
		require.NoError(t, err)
		assert.Empty(t, get())
	})
}

func Test_dryRunProxy(t *testing.T) {
	// Arrange
	client := newTestClient()
	calls := stubDockerRunCapture(t, client)
	stdin := stubDockerRunWithStdinCapture(t, client, nil)
	rs := newProxyRun(t, sandbox.RunSpec{
		Credentials: testCredentials,
		Egress: sandbox.EgressPolicy{
			Mode: sandbox.EgressEnforce,
			CA:   testProxyCA,
		},
	})

	// Act
	var toolArgs []string
	out := iostreamstest.CaptureOut(t, func() {
		var err error
		toolArgs, err = client.dryRunProxy(rs)
		require.NoError(t, err)
	})

	// Assert
	assert.Contains(t, toolArgs, "--env="+sandbox.ProxyCAEnvName+"="+dryRunCAPlaceholder)
	assert.Regexp(t, `--env=EXAMPLE_API_KEY=agentic-[0-9a-f]{24}`, strings.Join(toolArgs, " "))
	assert.Contains(t, out, "--volume="+proxyRunMountDir)
	assert.Contains(t, out, proxy.EnvClientNets+"="+dryRunClientNetsPlaceholder)
	_, connect, _ := strings.Cut(out, "docker network")
	assert.Contains(t, connect, "connect")
	assert.Contains(t, connect, networkName)
	assert.NotContains(t, connect, "docker create", "the proxy joins the egress network after it is created")
	assert.NotContains(t, out, "test-secret")
	assert.Empty(t, calls())
	assert.Empty(t, stdin())
}

func Test_proxyRules(t *testing.T) {
	t.Run("converts the rules for the proxy", func(t *testing.T) {
		// Arrange
		rules := []sandbox.AllowRule{{Host: "raw.example.test", Paths: []string{"/org/repo/**"}}}

		// Act
		converted, err := proxyRules(rules)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []proxy.Rule{{Host: "raw.example.test", Paths: []string{"/org/repo/**"}}}, converted)
	})

	t.Run("an invalid rule is an error", func(t *testing.T) {
		// Arrange
		rules := []sandbox.AllowRule{{Host: "raw.example.test", Paths: []string{"/org/../repo"}}}

		// Act
		_, err := proxyRules(rules)

		// Assert
		assert.ErrorContains(t, err, "proxy allow rules")
	})
}
