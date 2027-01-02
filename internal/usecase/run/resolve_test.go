package run

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agentichome/agentichometest"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox/microsandboxtest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_Resolve(t *testing.T) {
	built := func(string) (*docker.ImageInfo, error) {
		return &docker.ImageInfo{Image: "agentic-claude", Version: "1.0.0", ProxyTrust: true}, nil
	}

	// dueUpdate offers an update from 1.0.0 to 2.0.0 through the prompter, as a due update check does
	dueUpdate := &fakeToolUpdates{offer: func(u ToolUpdate, prompter Prompter) error {
		prompter.OfferToolUpdate(u.Tool, "1.0.0", "2.0.0")
		return nil
	}}

	t.Run("starts nothing", func(t *testing.T) {
		// Arrange
		t.Setenv("TMPDIR", t.TempDir())
		req := newResolveRequest(t)
		w := &fakeWatchdog{}
		d := &dockertest.Fake{InspectImageFn: built}
		svc := newTestService(d, nil)
		svc.watchdog = w

		// Act
		_, err := svc.Resolve(req, &fakePrompter{})

		// Assert
		require.NoError(t, err)
		assert.Empty(t, w.spawned)
		entries, err := os.ReadDir(os.TempDir())
		require.NoError(t, err)
		assert.Empty(t, entries)
	})

	t.Run("names the image in the approved config's namespace", func(t *testing.T) {
		// Arrange
		req := newResolveRequest(t)
		req.Project.Config.Namespace = "example"

		// Act
		plan, err := newTestService(&dockertest.Fake{InspectImageFn: built}, nil).Resolve(req, &fakePrompter{})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "example-claude", plan.config.Target.ImageName)
	})

	for _, tc := range []struct {
		name    string
		request func(t *testing.T) Request
		docker  *dockertest.Fake
		wantErr string
	}{
		{
			name:    "missing image stops before any prompt",
			request: newResolveRequest,
			docker:  &dockertest.Fake{},
			wantErr: "agentic build claude",
		},
		{
			name: "dind on an image without the docker layer stops before any prompt",
			request: func(t *testing.T) Request {
				req := newResolveRequest(t)
				req.Project.Config.Namespace = "example"
				req.Flags.Dind = precedence.DindInput{DindFlag: true}
				return req
			},
			docker:  &dockertest.Fake{InspectImageFn: built},
			wantErr: `--dind needs the docker CLI in "example-claude"`,
		},
		{
			name: "a port in use stops before any prompt",
			request: func(t *testing.T) Request {
				req := newResolveRequest(t)
				req.Flags.Ports = []string{strconv.Itoa(int(busyPort(t)))}
				req.Flags.Proxy = precedence.ProxyInput{NoProxy: true}
				return req
			},
			docker:  &dockertest.Fake{InspectImageFn: built},
			wantErr: "is in use",
		},
		{
			name: "a credential without env stops before any prompt",
			request: func(t *testing.T) Request {
				req := newCredentialRequest(t)
				req.Project.Config.Run.Proxy.Credentials[0].Env = nil
				return req
			},
			docker:  &dockertest.Fake{InspectImageFn: built},
			wantErr: "needs env, as the tool must send the placeholder",
		},
		{
			name: "an invalid machine-wide marketplace stops before any prompt",
			request: func(t *testing.T) Request {
				req := newResolveRequest(t)
				path := agentichome.ConfigFile(req.Flags.ToolHome)
				require.NoError(t, os.WriteFile(path, []byte(`{"marketplaces": [{"name": "acme"}]}`), 0o600))
				return req
			},
			docker:  &dockertest.Fake{InspectImageFn: built},
			wantErr: `agentic.json: marketplace "acme": url must not be empty`,
		},
		{
			name: "a tool off agentic.json's allowed_tools stops before any prompt",
			request: func(t *testing.T) Request {
				req := newResolveRequest(t)
				path := agentichome.ConfigFile(req.Flags.ToolHome)
				require.NoError(t, os.WriteFile(path, []byte(`{"allowed_tools": ["copilot"]}`), 0o600))
				return req
			},
			docker:  &dockertest.Fake{InspectImageFn: built},
			wantErr: "claude is not allowed on this machine",
		},
		{
			name: "a tool off run.allowed_tools stops before any prompt",
			request: func(t *testing.T) Request {
				req := newResolveRequest(t)
				req.Project.Config.Run.AllowedTools = []string{"codex"}
				return req
			},
			docker:  &dockertest.Fake{InspectImageFn: built},
			wantErr: "claude is not allowed here",
		},
		{
			name: "a project tool under the built-in name being run stops before any prompt",
			request: func(t *testing.T) Request {
				req := newResolveRequest(t)
				req.Project.Config.Tools = []agenticrc.Tool{{Name: "claude"}}
				return req
			},
			docker:  &dockertest.Fake{InspectImageFn: built},
			wantErr: `tool "claude" is built in and can't be redefined`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			req := tc.request(t)
			p := &fakePrompter{}

			// Act
			_, err := newTestService(tc.docker, nil).Resolve(req, p)

			// Assert
			require.ErrorContains(t, err, tc.wantErr)
			assert.Empty(t, p.TrustAsked)
		})
	}

	t.Run("missing msb stops before the image check and any prompt", func(t *testing.T) {
		// Arrange
		req := newResolveRequest(t)
		req.Flags.Runtime = sandbox.RuntimeMicrosandbox
		inspected := false
		d := &dockertest.Fake{InspectImageFn: func(name string) (*docker.ImageInfo, error) {
			inspected = true
			return built(name)
		}}
		p := &fakePrompter{}
		m := &microsandboxtest.Fake{AvailableFn: func() error { return errors.New("msb not found on PATH") }}

		// Act
		_, err := newTestService(d, m).Resolve(req, p)

		// Assert
		require.EqualError(t, err, "msb not found on PATH")
		assert.False(t, inspected)
		assert.Empty(t, p.TrustAsked)
	})

	t.Run("refused trust stops before the tool update and setup", func(t *testing.T) {
		// Arrange
		req := newResolveRequest(t)
		iostreamstest.StubOut(t)
		stateDir := filepath.Join(req.Flags.ToolHome, tools.ToolsDirName, "claude")
		p := &fakePrompter{Approver: agentichometest.Approver{TrustErr: errors.New("directory not trusted")}}

		// Act
		_, err := newUpdatingService(&dockertest.Fake{InspectImageFn: built}, dueUpdate).Resolve(req, p)

		// Assert
		require.EqualError(t, err, "directory not trusted")
		assert.Empty(t, p.updatesOffered)
		assert.NoDirExists(t, stateDir)
	})

	t.Run("offers the tool update through the prompter", func(t *testing.T) {
		// Arrange
		req := newResolveRequest(t)
		iostreamstest.StubOut(t)
		var got ToolUpdate
		u := &fakeToolUpdates{offer: func(update ToolUpdate, prompter Prompter) error {
			got = update
			prompter.OfferToolUpdate(update.Tool, "1.0.0", "2.0.0")
			return nil
		}}
		p := &fakePrompter{}

		// Act
		_, err := newUpdatingService(&dockertest.Fake{InspectImageFn: built}, u).Resolve(req, p)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, ToolUpdate{
			Home:    req.Flags.ToolHome,
			Project: req.Project,
			Tool:    "claude",
			Image:   "agentic-claude",
		}, got)
		assert.Equal(t, []string{"claude"}, p.updatesOffered)
	})

	t.Run("machine-wide marketplaces reach the run config", func(t *testing.T) {
		// Arrange
		req := newResolveRequest(t)
		iostreamstest.StubOut(t)
		configFile := agentichome.ConfigFile(req.Flags.ToolHome)
		content := `{"marketplaces": [{"name": "acme", "url": "https://git.example.test/acme.git"}]}`
		require.NoError(t, os.WriteFile(configFile, []byte(content), 0o600))

		// Act
		plan, err := newTestService(&dockertest.Fake{InspectImageFn: built}, nil).Resolve(req, &fakePrompter{})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []precedence.Marketplace{{
			Marketplace: agenticrc.Marketplace{
				Name: "acme",
				URL:  "https://git.example.test/acme.git",
			},
			MachineWide: true,
		}}, plan.config.Marketplaces)
	})

	t.Run("a failed tool update stops the run", func(t *testing.T) {
		// Arrange
		req := newResolveRequest(t)
		iostreamstest.StubOut(t)
		u := &fakeToolUpdates{offer: func(ToolUpdate, Prompter) error { return errors.New("update failed") }}

		// Act
		_, err := newUpdatingService(&dockertest.Fake{InspectImageFn: built}, u).Resolve(req, &fakePrompter{})

		// Assert
		require.EqualError(t, err, "update failed")
	})

	t.Run("dry run offers no tool update and creates no tool state", func(t *testing.T) {
		// Arrange
		req := newResolveRequest(t)
		req.Flags.DryRun = true
		iostreamstest.StubOut(t)
		p := &fakePrompter{}

		// Act
		_, err := newUpdatingService(&dockertest.Fake{InspectImageFn: built}, dueUpdate).Resolve(req, p)

		// Assert
		require.NoError(t, err)
		assert.Empty(t, p.updatesOffered)
		assert.NoDirExists(t, filepath.Join(req.Flags.ToolHome, tools.ToolsDirName))
	})

	t.Run("tool setup error is wrapped with the tool name", func(t *testing.T) {
		// Arrange
		req := newResolveRequest(t)
		toolsDir := filepath.Join(req.Flags.ToolHome, tools.ToolsDirName)
		require.NoError(t, os.WriteFile(toolsDir, nil, 0o600))

		// Act
		_, err := newTestService(&dockertest.Fake{InspectImageFn: built}, nil).Resolve(req, &fakePrompter{})

		// Assert
		require.ErrorContains(t, err, "setup claude: ")
	})

	t.Run("refused settings stop before the tool update", func(t *testing.T) {
		// Arrange
		req := newResolveRequest(t)
		iostreamstest.StubOut(t)
		rc := &agenticrc.Config{}
		rc.Run.Mounts = []string{"~/.example:/x:rw"}
		req.Project.Layers = []agenticrc.Layer{{Path: filepath.Join(req.Project.WorkDir, ".agenticrc.toml"), Config: rc}}
		p := &fakePrompter{Approver: agentichometest.Approver{ApproveErr: errors.New("settings not approved")}}

		// Act
		_, err := newUpdatingService(&dockertest.Fake{InspectImageFn: built}, dueUpdate).Resolve(req, p)

		// Assert
		require.EqualError(t, err, "settings not approved")
		assert.Empty(t, p.updatesOffered)
	})

	t.Run("refused trust stops before the settings prompt", func(t *testing.T) {
		// Arrange
		req := newResolveRequest(t)
		layer := credentialLayer(t, "/example.test/key")
		req.Project.Layers = []agenticrc.Layer{layer}
		p := &fakePrompter{Approver: agentichometest.Approver{TrustErr: errors.New("directory not trusted")}}

		// Act
		_, err := newTestService(&dockertest.Fake{InspectImageFn: built}, nil).Resolve(req, p)

		// Assert
		require.EqualError(t, err, "directory not trusted")
		assert.Empty(t, p.SettingsAsked)
	})

	t.Run("--no-proxy with credentials fails after the approvals", func(t *testing.T) {
		// Arrange
		req := newResolveRequest(t)
		layer := credentialLayer(t, "/example.test/key")
		req.Project.Layers = []agenticrc.Layer{layer}
		req.Project.Config.Run.Proxy.Credentials = layer.Config.Run.Proxy.Credentials
		req.Flags.Proxy = precedence.ProxyInput{NoProxy: true}
		p := &fakePrompter{}

		// Act
		_, err := newTestService(&dockertest.Fake{InspectImageFn: built}, nil).Resolve(req, p)

		// Assert
		require.ErrorContains(t, err, "--no-proxy cannot be used")
		assert.Equal(t, [][]string{{agenticrc.CredentialsSetting}}, p.SettingsAsked)
	})

	t.Run("approved credentials reach the run config with an injection notice", func(t *testing.T) {
		// Arrange
		stderr := iostreamstest.StubErr(t)
		req := newCredentialRequest(t)

		// Act
		plan, err := newTestService(&dockertest.Fake{InspectImageFn: built}, nil).Resolve(req, &fakePrompter{})

		// Assert
		require.NoError(t, err)
		require.Len(t, plan.config.Egress.Credentials, 1)
		assert.Equal(t, []string{"api.example.test"}, plan.config.Egress.Credentials[0].Credential.Hosts)
		assert.Contains(t, stderr.String(), "injecting credentials for api.example.test")
	})

	t.Run("credentials for another tool don't reach the run", func(t *testing.T) {
		// Arrange
		req := newCredentialRequest(t)
		req.Project.Config.Run.Proxy.Credentials[0].Tools = []string{"opencode"}

		// Act
		plan, err := newTestService(&dockertest.Fake{InspectImageFn: built}, nil).Resolve(req, &fakePrompter{})

		// Assert
		require.NoError(t, err)
		assert.Empty(t, plan.config.Egress.Credentials)
		assert.Equal(t, sandbox.EgressEnforce, plan.config.Egress.Mode)
	})

	t.Run("a registry login is inactive without dind", func(t *testing.T) {
		// Arrange
		req := newRegistryRequest(t)
		p := &fakePrompter{}

		// Act
		plan, err := newTestService(&dockertest.Fake{InspectImageFn: built}, nil).Resolve(req, p)

		// Assert
		require.NoError(t, err, "the missing secret isn't read")
		assert.Empty(t, plan.config.Egress.Credentials)
		assert.Equal(t, sandbox.EgressEnforce, plan.config.Egress.Mode)
		assert.Equal(t, [][]string{{agenticrc.CredentialsSetting}}, p.SettingsAsked, "it still needs approval")
	})

	t.Run("a registry login's secret is read with dind", func(t *testing.T) {
		// Arrange
		req := newRegistryRequest(t)
		req.Flags.Dind = precedence.DindInput{DindFlag: true}
		info := &docker.ImageInfo{Image: "agentic-claude", Base: "docker@29", ProxyTrust: true}
		d := &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(info, nil)}

		// Act
		_, err := newTestService(d, nil).Resolve(req, &fakePrompter{})

		// Assert
		assert.ErrorContains(t, err, "/missing/secret")
	})

	t.Run("a project tool runs as approved, not as last built", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		defined := projectTool()
		built := defined
		built.Run.CredentialPresets = []string{"anthropic"}
		req := newCredentialRequest(t)
		req.Target.ToolName = "testtool"
		req.Tool = tools.FromConfig(built)
		req.Project.Config.Tools = []agenticrc.Tool{defined}
		req.Project.Config.Run.Proxy.Credentials[0].Preset = "anthropic"
		svc := newTestService(&dockertest.Fake{InspectImageFn: inspectImageID()}, nil)
		require.NoError(t, svc.tools.Know("testtool"))

		// Act
		plan, err := svc.Resolve(req, &fakePrompter{})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, tools.FromConfig(defined), plan.config.Tool)
		assert.Empty(t, plan.config.Egress.Credentials)
	})

	t.Run("a built project tool without a stored definition runs", func(t *testing.T) {
		// Arrange
		defined := projectTool()
		info := &docker.ImageInfo{DefinitionHash: agentichome.CustomToolHash(defined)}
		req := newResolveRequest(t)
		req.Target.ToolName = "testtool"
		req.Project.Config.Tools = []agenticrc.Tool{defined}
		svc := newTestService(&dockertest.Fake{InspectImageFn: dockertest.InspectReturns(info, nil)}, nil)

		// Act
		plan, err := svc.Resolve(req, &fakePrompter{})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "agentic-testtool", plan.config.Target.ImageName)
		assert.Equal(t, tools.FromConfig(defined), plan.config.Tool)
	})

	t.Run("dry run with approved credentials prints no injection notice", func(t *testing.T) {
		// Arrange
		stderr := iostreamstest.StubErr(t)
		req := newCredentialRequest(t)
		req.Flags.DryRun = true

		// Act
		_, err := newTestService(&dockertest.Fake{InspectImageFn: built}, nil).Resolve(req, &fakePrompter{})

		// Assert
		require.NoError(t, err)
		assert.NotContains(t, stderr.String(), "injecting credentials")
	})
}

func TestService_Resolve_imageDefinitionCredentials(t *testing.T) {
	// Arrange
	iostreamstest.StubErr(t)
	recorded := projectTool()
	recorded.Run.CredentialPresets = []string{agenticrc.PresetAnthropic}
	req := newCredentialRequest(t)
	req.Target = Target{ToolName: "testtool"}
	credential := &req.Project.Config.Run.Proxy.Credentials[0]
	*credential = agenticrc.Credential{Preset: agenticrc.PresetAnthropic, Secret: credential.Secret}
	require.NoError(t, agentichome.SaveCustomTool(req.Flags.ToolHome, recorded))
	info := &docker.ImageInfo{DefinitionHash: agentichome.CustomToolHash(recorded), ProxyTrust: true}
	svc := newTestService(&dockertest.Fake{InspectImageFn: dockertest.InspectReturns(info, nil)}, nil)
	require.NoError(t, svc.tools.Know("testtool"))

	// Act
	plan, err := svc.Resolve(req, &fakePrompter{})

	// Assert
	require.NoError(t, err)
	assert.Len(t, plan.config.Egress.Credentials, 1, "the definition the image records has the preset")
}

func Test_Service_resolveRequested(t *testing.T) {
	// Arrange
	defined := projectTool()
	used := agenticrc.Credential{Hosts: []string{"api.example.test"}}
	unused := agenticrc.Credential{
		Hosts: []string{"other.example.test"},
		Tools: []string{"claude"},
	}
	req := newResolveRequest(t)
	req.Target.ToolName = "testtool"
	req.Project.Config.Namespace = "example"
	req.Project.Config.Tools = []agenticrc.Tool{defined}
	req.Project.Config.Run.Proxy.Credentials = []agenticrc.Credential{used, unused}

	// Act
	requested, err := newTestService(&dockertest.Fake{}, nil).resolveRequested(req)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, tools.FromConfig(defined), requested.Tool)
	assert.Equal(t, "example-testtool", requested.Target.ImageName)
	assert.Equal(t, []agenticrc.Credential{used}, requested.Project.Config.Run.Proxy.Credentials)
}

func Test_Service_resolveFinal(t *testing.T) {
	// Arrange
	defined := projectTool()
	requested := newResolveRequest(t)
	requested.Target = Target{
		ToolName:  "testtool",
		ImageName: "unapproved-testtool",
	}
	project := agenticrc.Project{Config: &agenticrc.Config{
		Namespace: "example",
		Tools:     []agenticrc.Tool{defined},
	}}
	approved := approvedProject(t, project)

	// Act
	final, err := newTestService(&dockertest.Fake{}, nil).resolveFinal(requested, approved)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, tools.FromConfig(defined), final.Tool)
	assert.Equal(t, "example-testtool", final.Target.ImageName)
}

func Test_Service_approvedTool(t *testing.T) {
	defined := projectTool()
	recorded := projectTool()
	recorded.Install.VersionCommand = "testtool -v"
	definedHash := agentichome.CustomToolHash(defined)
	recordedHash := agentichome.CustomToolHash(recorded)

	for _, tc := range []struct {
		name    string
		tool    string
		rc      agenticrc.Config
		hash    string
		want    tools.Tool
		wantErr string
	}{
		{
			name: "a built-in tool runs as agentic defines it",
			tool: "claude",
			want: toolConfig("claude"),
		},
		{
			name: "a project tool runs as the project defines it",
			tool: "testtool",
			rc:   agenticrc.Config{Tools: []agenticrc.Tool{defined}},
			hash: definedHash,
			want: tools.FromConfig(defined),
		},
		{
			name: "any other tool runs as its image records it",
			tool: "testtool",
			hash: recordedHash,
			want: tools.FromConfig(recorded),
		},
		{
			name: "an image without a definition is refused",
			tool: "testtool",
			wantErr: "no stored definition of testtool for this image: " +
				"run agentic build testtool in the project that defines it",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			logs := iostreamstest.StubErr(t)
			home := t.TempDir()
			require.NoError(t, agentichome.SaveCustomTool(home, recorded))
			require.NoError(t, agentichome.SaveCustomTool(home, defined))
			info := &docker.ImageInfo{DefinitionHash: tc.hash}
			svc := newTestService(&dockertest.Fake{InspectImageFn: dockertest.InspectReturns(info, nil)}, nil)
			require.NoError(t, svc.tools.Know("testtool"))
			req := Request{
				Target: Target{ToolName: tc.tool},
				Flags:  Flags{ToolHome: home},
			}

			// Act
			tool, err := svc.approvedTool(req, &tc.rc)

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, tool)
			assert.Empty(t, logs.String())
		})
	}

	t.Run("another project tool under a built-in name is ignored with a warning", func(t *testing.T) {
		// Arrange
		logs := iostreamstest.StubErr(t)
		redefined := defined
		redefined.Name = "copilot"
		req := Request{Target: Target{ToolName: "claude"}}
		rc := &agenticrc.Config{Tools: []agenticrc.Tool{redefined}}
		svc := newTestService(&dockertest.Fake{}, nil)

		// Act
		tool, err := svc.approvedTool(req, rc)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "claude", tool.Name)
		want := "agentic: warning: project tools skipped: tool \"copilot\" is built in and can't be redefined\n"
		assert.Equal(t, want, logs.String())
	})
}

func Test_Service_approvedRun_changedDefinition(t *testing.T) {
	defined := projectTool()
	project := tools.FromConfig(defined)

	for _, tc := range []struct {
		name     string
		tool     tools.Tool
		hash     string
		wantWarn string
	}{
		{
			name: "a built-in tool on its own image doesn't warn",
			tool: toolConfig("claude"),
		},
		{
			name:     "a built-in tool on a custom tool's image warns",
			tool:     toolConfig("claude"),
			hash:     "test-hash",
			wantWarn: "agentic: warning: claude changed since it was built: run agentic build claude\n",
		},
		{
			name: "a project tool on an image of its definition doesn't warn",
			tool: project,
			hash: project.DefinitionHash,
		},
		{
			name:     "a project tool whose image has another definition warns",
			tool:     project,
			hash:     "test-hash",
			wantWarn: "agentic: warning: testtool changed since it was built: run agentic build testtool\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			logs := iostreamstest.StubErr(t)
			info := &docker.ImageInfo{DefinitionHash: tc.hash}
			svc := newTestService(&dockertest.Fake{InspectImageFn: dockertest.InspectReturns(info, nil)}, nil)
			req := newResolveRequest(t)
			req.Target = Target{
				ToolName:  tc.tool.Name,
				ImageName: "agentic-" + tc.tool.Name,
			}
			req.Tool = tc.tool
			approved := approvedProject(t, req.Project)
			choice := chooseRuntime(req.Flags, approved.Config())
			r, err := svc.runner(choice.name, choice.backend)
			require.NoError(t, err)

			// Act
			_, err = svc.approvedRun(req, approved, choice, r)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.wantWarn, logs.String())
		})
	}
}

func Test_Service_approvedRun_openNetwork(t *testing.T) {
	for _, tc := range []struct {
		name   string
		dryRun bool
		want   string
	}{
		{
			name: "a real run says the network is open",
			want: "agentic: the network is open, as the egress proxy is off (--no-proxy)\n",
		},
		{
			name:   "a dry run doesn't",
			dryRun: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			logs := iostreamstest.StubErr(t)
			svc := newTestService(&dockertest.Fake{}, nil)
			req := newResolveRequest(t)
			req.Flags.DryRun = tc.dryRun
			req.Flags.Proxy = precedence.ProxyInput{NoProxy: true}
			approved := approvedProject(t, req.Project)
			choice := chooseRuntime(req.Flags, approved.Config())
			r, err := svc.runner(choice.name, choice.backend)
			require.NoError(t, err)

			// Act
			_, err = svc.approvedRun(req, approved, choice, r)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, logs.String())
		})
	}
}

func Test_Service_offerToolUpdate(t *testing.T) {
	// Arrange
	req := newResolveRequest(t)
	req.Flags.Registry = "registry.example.test"
	project := agenticrc.Project{
		Config:   &agenticrc.Config{},
		BareDirs: []string{"/example.test/project"},
	}
	approved := approvedProject(t, project)
	var got ToolUpdate
	u := &fakeToolUpdates{offer: func(update ToolUpdate, _ Prompter) error {
		got = update
		return nil
	}}
	svc := newUpdatingService(&dockertest.Fake{}, u)

	// Act
	err := svc.offerToolUpdate(req, approved, &fakePrompter{})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, project, got.Project)
	assert.Equal(t, "registry.example.test", got.Registry)
}

func TestCheckProjectDir(t *testing.T) {
	t.Run("network share is refused", func(t *testing.T) {
		// Act
		err := CheckProjectDir("//server.example.test/share/project", t.TempDir())

		// Assert
		require.ErrorContains(t, err, "is on a network share")
	})

	t.Run("risky workspace is refused", func(t *testing.T) {
		// Act
		err := CheckProjectDir("/etc", t.TempDir())

		// Assert
		require.ErrorContains(t, err, "can't use /etc as the workspace")
	})

	t.Run("blocked workspace is refused", func(t *testing.T) {
		// Arrange
		dir, home := t.TempDir(), t.TempDir()
		configFile := blockWorkspace(t, home, dir)

		// Act
		err := CheckProjectDir(dir, home)

		// Assert
		require.EqualError(t, err, "can't use "+dir+" as the workspace: it overlaps "+dir+", which blocked_workspaces in "+configFile+" lists; run agentic in a project directory instead")
	})

	t.Run("local dir is allowed", func(t *testing.T) {
		// Act
		err := CheckProjectDir(t.TempDir(), t.TempDir())

		// Assert
		require.NoError(t, err)
	})
}

func Test_resolveMounts(t *testing.T) {
	// Arrange
	cwd := t.TempDir()
	t.Chdir(cwd)
	rc := &agenticrc.Config{Run: agenticrc.Run{
		SandboxDirs:        []string{".venv", ".cache"},
		SandboxDirsStorage: agenticrc.StorageDisk,
	}}
	req := Request{Flags: Flags{Volumes: []string{"mine:/workspace/.cache"}}}

	// Act
	mounts, err := resolveMounts(req, rc, "/home/agent")

	// Assert
	require.NoError(t, err)
	volume := sandbox.Mount{
		Source: "mine",
		Target: "/workspace/.cache",
		Named:  true,
		User:   true,
	}
	assert.Equal(t, []sandbox.Mount{volume}, mounts.Base)
	require.Len(t, mounts.SandboxDirs, 1)
	assert.Equal(t, "/workspace/.venv", mounts.SandboxDirs[0].Target)
	assert.True(t, mounts.SandboxDirs[0].Disk)
	assert.NoDirExists(t, filepath.Join(cwd, ".venv"), "resolving writes nothing")
}

func Test_Service_resolveRun(t *testing.T) {
	proxyCaps := sandbox.Capabilities{
		Isolation: sandbox.Isolation{CredentialsViaProxy: true},
	}
	image := &docker.ImageInfo{ContainerHome: "/home/agent"}
	// newSvc returns a Service whose runtimes both offer caps, over image
	newSvc := func(caps sandbox.Capabilities) *Service {
		d := &dockertest.Fake{
			CapabilitiesFn: func() sandbox.Capabilities { return caps },
			InspectImageFn: func(string) (*docker.ImageInfo, error) { return image, nil },
		}
		m := &microsandboxtest.Fake{CapabilitiesFn: func(bool) sandbox.Capabilities { return caps }}
		return newTestService(d, m)
	}
	target := Target{
		ToolName:  "claude",
		ImageName: "agentic-claude",
	}

	t.Run("copies the flags and resolves them against the config", func(t *testing.T) {
		// Arrange
		rc := &agenticrc.Config{Run: agenticrc.Run{
			Args:  map[string][]string{"claude": {"--from-rc"}},
			Env:   []string{"FROM=rc"},
			Proxy: agenticrc.Proxy{AllowedHosts: []string{"extra.example.test"}},
		}}
		tool := tools.Tool{Runtime: tools.Runtime{
			WebSearchTool: "WebSearch",
			Mounts:        []string{"$TOOL_HOME/data:$CONTAINER_HOME/.data"},
		}}
		req := Request{
			Target: target,
			Tool:   tool,
			Flags: Flags{
				ToolHome:   "/example.test/home",
				DryRun:     true,
				Registry:   "registry.example.test",
				Proxy:      precedence.ProxyInput{MonitorFlag: true},
				Dind:       precedence.DindInput{DindFlag: true},
				Volumes:    []string{"/example.test/a:/a"},
				Env:        []string{"FOO=bar"},
				Ports:      []string{"3000"},
				Limits:     sandbox.ResourceLimits{CPUs: "2"},
				DindLimits: sandbox.ResourceLimits{Memory: "1g"},
				Runtime:    sandbox.RuntimeMicrosandbox,
			},
		}

		// Act
		c, err := resolveWith(t, newSvc(proxyCaps), req, rc)

		// Assert
		require.NoError(t, err)
		c.Tool.Runtime.Mounts = nil // funcs never compare equal
		limits := sandbox.ResourceLimits{CPUs: "2"}.Or(sandbox.DefaultLimits)
		assert.Equal(t, runConfig{
			Target: target,
			Tool:   tools.Tool{Runtime: tools.Runtime{WebSearchTool: "WebSearch"}},
			RC:     rc,
			Image:  image,
			Runtime: runtimeConfig{
				Name: sandbox.RuntimeMicrosandbox,
				Caps: proxyCaps,
			},
			Homes: homes{
				Tool:      "/example.test/home",
				Container: "/home/agent",
			},
			Egress: egressConfig{
				Mode: sandbox.EgressMonitor,
				Rules: []sandbox.AllowRule{
					{Host: "registry-1.docker.io"},
					{Host: "auth.docker.io"},
					{Host: "production.cloudflare.docker.com"},
					{Host: "production.cloudfront.docker.com"},
					{Host: "extra.example.test"},
				},
			},
			Limits: limits,
			Dind: sandbox.DindSpec{
				Enabled: true,
				Limits:  sandbox.ResourceLimits{Memory: "1g"}.Or(limits),
			},
			Mounts: runMounts{Base: []sandbox.Mount{
				{Source: "/example.test/home/data", Target: "/home/agent/.data"},
				{
					Source:   "/example.test/a",
					Target:   "/a",
					ReadOnly: true,
					User:     true,
				},
			}},
			Env:      []string{"FROM=rc", "FOO=bar"},
			ToolArgs: []string{"--from-rc"},
			Ports:    []sandbox.PortMapping{{Host: 3000, Guest: 3000}},
			Registry: "registry.example.test",
			DryRun:   true,
		}, c)
	})

	t.Run("a proxy conflict is an error", func(t *testing.T) {
		// Arrange
		rc := &agenticrc.Config{}
		rc.Run.Proxy.Credentials = []agenticrc.Credential{
			{Hosts: []string{"api.example.test"}, Header: "X-Api-Key", Secret: "/example.test/key"},
		}
		req := Request{
			Target: target,
			Tool:   toolConfig("claude"),
			Flags:  Flags{Proxy: precedence.ProxyInput{NoProxy: true}},
		}

		// Act
		_, err := resolveWith(t, newSvc(proxyCaps), req, rc)

		// Assert
		require.ErrorContains(t, err, "--no-proxy cannot be used")
	})

	t.Run("an invalid port is an error", func(t *testing.T) {
		// Arrange
		req := Request{
			Target: target,
			Tool:   toolConfig("claude"),
			Flags:  Flags{Ports: []string{"http"}},
		}

		// Act
		_, err := resolveWith(t, newSvc(proxyCaps), req, &agenticrc.Config{})

		// Assert
		require.EqualError(t, err, `port "http": "http" must be a number from 1 to 65535`)
	})

	t.Run("an image inspect error is an error", func(t *testing.T) {
		// Arrange
		svc := newTestService(&dockertest.Fake{
			InspectImageFn: func(string) (*docker.ImageInfo, error) { return nil, errors.New("docker daemon unreachable") },
		}, nil)

		// Act
		_, err := resolveWith(t, svc, Request{Target: target, Tool: toolConfig("claude")}, &agenticrc.Config{})

		// Assert
		require.EqualError(t, err, "inspect agentic-claude: docker daemon unreachable")
	})

	t.Run("an unknown proxy integration is an error", func(t *testing.T) {
		// Arrange
		req := Request{
			Target: target,
			Tool:   toolConfig("claude"),
			Flags:  Flags{Proxy: precedence.ProxyInput{Integrations: []string{"bogus"}}},
		}

		// Act
		_, err := resolveWith(t, newSvc(proxyCaps), req, &agenticrc.Config{})

		// Assert
		require.ErrorContains(t, err, `--proxy-integration: unknown integration "bogus"`)
	})

	t.Run("the proxy may be off when the runtime injects the credentials", func(t *testing.T) {
		// Arrange
		rc := &agenticrc.Config{}
		rc.Run.Proxy.Credentials = []agenticrc.Credential{
			{Hosts: []string{"api.example.test"}, Header: "X-Api-Key", Secret: "/example.test/key"},
		}
		req := Request{
			Target: target,
			Tool:   toolConfig("claude"),
			Flags:  Flags{Proxy: precedence.ProxyInput{NoProxy: true}},
		}

		// Act
		c, err := resolveWith(t, newSvc(sandbox.Capabilities{}), req, rc)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, sandbox.EgressOff, c.Egress.Mode)
	})
}

func Test_requireSameRuntime(t *testing.T) {
	checked := runtimeChoice{name: sandbox.RuntimeDocker}
	wantErr := "the approved config picks a different runtime than the one checked"
	for _, tc := range []struct {
		name    string
		rc      agenticrc.Run
		wantErr string
	}{
		{
			name: "passes the checked runtime and backend",
		},
		{
			name:    "refuses another runtime",
			rc:      agenticrc.Run{Runtime: string(sandbox.RuntimeMicrosandbox)},
			wantErr: wantErr,
		},
		{
			name:    "refuses another backend",
			rc:      agenticrc.Run{Proxy: agenticrc.Proxy{Backend: agenticrc.BackendNative}},
			wantErr: wantErr,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			err := requireSameRuntime(checked, Flags{}, &agenticrc.Config{Run: tc.rc})

			// Assert
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tc.wantErr)
		})
	}
}
