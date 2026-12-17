package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore/secretstoretest"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox/microsandboxtest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/dylanvgils/agentic-cli/internal/usecase/run"
	"github.com/dylanvgils/agentic-cli/internal/usecase/watch"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubDocker installs a dockertest.Fake as dockerClient if the test has none yet, and overlays d's set fields on it until the test ends.
func stubDocker(t *testing.T, d *dockertest.Fake) {
	t.Helper()

	f, ok := dockerClient.(*dockertest.Fake)
	if !ok {
		orig := dockerClient
		f = &dockertest.Fake{}
		dockerClient = f
		t.Cleanup(func() { dockerClient = orig })
	}

	prev := *f
	overlay(f, d)
	t.Cleanup(func() { *f = prev })
}

// overlay copies o's set (non-zero) fields onto f.
func overlay(f, o *dockertest.Fake) {
	dst := reflect.ValueOf(f).Elem()
	src := reflect.ValueOf(o).Elem()
	for i := range src.NumField() {
		if !src.Field(i).IsZero() {
			dst.Field(i).Set(src.Field(i))
		}
	}
}

// restoreDockerContext puts dockerClient's context back when the test ends, for code under test that changes it.
func restoreDockerContext(t *testing.T) {
	t.Helper()
	orig := dockerClient.Context()
	t.Cleanup(func() { dockerClient.UseContext(orig) })
}

// captureToolRun stubs StartSidecars and InspectImage, returning a getter for the captured RunSpec.
func captureToolRun(t *testing.T) func() sandbox.RunSpec {
	t.Helper()
	var capturedSpec sandbox.RunSpec

	stubDocker(t, &dockertest.Fake{
		StartSidecarsFn: func(rs sandbox.RunSpec, _ string) (docker.Sidecars, error) {
			capturedSpec = rs
			return docker.Sidecars{}, nil
		},
		InspectImageFn: func(name string) (*docker.ImageInfo, error) {
			return &docker.ImageInfo{Image: name}, nil
		},
	})

	return func() sandbox.RunSpec { return capturedSpec }
}

// stubMicrosandbox installs f as msbClient until the test ends.
func stubMicrosandbox(t *testing.T, f *microsandboxtest.Fake) {
	t.Helper()
	orig := msbClient
	msbClient = f
	t.Cleanup(func() { msbClient = orig })
}

// writeProxyLog writes a proxy access log in a run log dir under the current toolHome and returns its path.
func writeProxyLog(t *testing.T) string {
	t.Helper()
	dir := logging.Dir(toolHome, "0123456789ab", time.Now())
	require.NoError(t, os.MkdirAll(dir, 0o750))
	path := filepath.Join(dir, proxy.LogFileName)
	require.NoError(t, os.WriteFile(path, []byte("{}\n"), 0o600))
	return path
}

// withTempToolHome sets toolHome to a temp dir and pre-trusts the dirs tests run in (os.TempDir() for t.Chdir, cwd otherwise).
func withTempToolHome(t *testing.T) {
	t.Helper()
	homeDir := t.TempDir()
	cwd, err := os.Getwd()
	require.NoError(t, err)
	var trusted []string
	for _, dir := range []string{os.TempDir(), cwd} {
		// Real paths, since trusted entries compare as stored (macOS's /var is a link)
		resolved, err := filepath.EvalSymlinks(dir)
		require.NoError(t, err)
		trusted = append(trusted, resolved)
	}
	cfg := &agentichome.State{TrustedDirs: trusted}
	require.NoError(t, cfg.Save(homeDir))
	orig := toolHome
	toolHome = homeDir
	t.Cleanup(func() { toolHome = orig })
}

// stubUpstream makes upstreamClient return latest; an empty one fails.
func stubUpstream(t *testing.T, latest string) {
	t.Helper()
	orig := upstreamClient
	upstreamClient = fakeUpstream{latest: latest}
	t.Cleanup(func() { upstreamClient = orig })
}

// fakeUpstream implements update.Upstream; an empty latest fails.
type fakeUpstream struct {
	latest string
}

func (f fakeUpstream) Latest(version.Source) (string, error) {
	if f.latest == "" {
		return "", errors.New("test: no latest version")
	}
	return f.latest, nil
}

// stubFlag sets cmd's flag name to value for the duration of the test, then restores its default and Changed state.
func stubFlag(t *testing.T, cmd *cobra.Command, name, value string) {
	t.Helper()
	flag := cmd.Flags().Lookup(name)
	require.NotNil(t, flag, "unknown flag %q", name)
	require.NoError(t, cmd.Flags().Set(name, value))

	t.Cleanup(func() {
		// A slice flag appends on every Set after the first, so replace its value instead
		if slice, ok := flag.Value.(interface{ Replace([]string) error }); ok {
			slice.Replace(sliceDefault(flag.DefValue)) //nolint:errcheck
		} else {
			flag.Value.Set(flag.DefValue) //nolint:errcheck
		}
		flag.Changed = false
	})
}

// sliceDefault parses a slice flag's DefValue, e.g. "[a,b]", back into its values.
func sliceDefault(defValue string) []string {
	inner := strings.Trim(defValue, "[]")
	if inner == "" {
		return nil
	}
	return strings.Split(inner, ",")
}

func newTestCleanCmd() *cobra.Command {
	cmd := &cobra.Command{}
	cmd.Flags().Bool(dataFlagName, false, "")
	cmd.Flags().Bool("force", false, "")
	addNamespaceFlag(cmd)
	addAllFlag(cmd, "")
	return cmd
}

// newTestAquaSearchCmd returns a command with aqua search's flags.
func newTestAquaSearchCmd() *cobra.Command {
	cmd := &cobra.Command{}
	addRegistryFlag(cmd)
	return cmd
}

// newTestAquaUpdateCmd returns a command with aqua update's flags set.
func newTestAquaUpdateCmd(yes, dryRun bool) *cobra.Command {
	cmd := &cobra.Command{}
	cmd.Flags().Bool("yes", yes, "")
	cmd.Flags().Bool(dryRunFlagName, dryRun, "")
	addRegistryFlag(cmd)
	return cmd
}

func newTestPruneCmd(force, logs bool) *cobra.Command {
	cmd := &cobra.Command{}
	cmd.Flags().Bool("force", force, "")
	cmd.Flags().Bool("logs", logs, "")
	return cmd
}

// stubBuildTool stubs Docker with info as the built image and returns the options BuildTool last got.
func stubBuildTool(t *testing.T, info *docker.ImageInfo) *toolimage.BuildOptions {
	t.Helper()
	var opts toolimage.BuildOptions
	stubDocker(t, &dockertest.Fake{
		BuildToolFn: func(_ tools.Tool, _ string, o toolimage.BuildOptions) error {
			opts = o
			return nil
		},
		InspectImageFn: dockertest.InspectReturns(info, nil),
	})
	return &opts
}

// newTestAllCmd returns a cmd with the --all flag, set when all.
func newTestAllCmd(t *testing.T, all bool) *cobra.Command {
	t.Helper()
	cmd := &cobra.Command{}
	addAllFlag(cmd, "")
	if all {
		require.NoError(t, cmd.Flags().Set(allFlagName, "true"))
	}
	return cmd
}

// writeRC writes content as dir's .agenticrc.toml.
func writeRC(t *testing.T, dir, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".agenticrc.toml"), []byte(content), 0o644))
}

// writeProjectTool writes a valid tool file for name in dir's .agentic/tools.
func writeProjectTool(t *testing.T, dir, name string) {
	t.Helper()
	tools := filepath.Join(dir, ".agentic", "tools")
	require.NoError(t, os.MkdirAll(tools, 0o755))
	checksum := strings.Repeat("a", 64)
	content := fmt.Sprintf(`[install]
url = "https://example.test/install.sh"
checksum = %q
version_command = "%s --version"
`, checksum, name)
	require.NoError(t, os.WriteFile(filepath.Join(tools, name+".toml"), []byte(content), 0o644))
}

// writeApprovedRC writes dir's .agenticrc.toml, approved in toolHome.
func writeApprovedRC(t *testing.T, dir, content string) {
	t.Helper()
	writeRC(t, dir, content)
	project, err := agenticrc.Load(dir)
	require.NoError(t, err)
	for _, phase := range []agenticrc.Phase{agenticrc.PhaseBuild, agenticrc.PhaseRun} {
		_, err := agentichome.CheckSettings(project, toolHome, phase, acceptingPrompter{})
		require.NoError(t, err)
	}
}

// newTestPsCmd returns a cmd with ps's flags, set to args.
func newTestPsCmd(t *testing.T, args ...string) *cobra.Command {
	t.Helper()
	cmd := &cobra.Command{}
	addNamespaceFlag(cmd)
	addAllFlag(cmd, "")
	require.NoError(t, cmd.ParseFlags(args))
	return cmd
}

// newTestWatchCmd returns a cmd with the watchdog's flags and the root's --docker-context, set to args.
func newTestWatchCmd(t *testing.T, args ...string) *cobra.Command {
	t.Helper()
	cmd := &cobra.Command{}
	cmd.Flags().String(watch.FlagRun, "", "")
	cmd.Flags().String(watch.FlagRuntime, "", "")
	cmd.Flags().String(watch.FlagInstructions, "", "")
	cmd.Flags().String(dockerContextFlagName, "", "")
	cmd.Flags().Int(watch.FlagPID, 0, "")
	require.NoError(t, cmd.ParseFlags(args))
	return cmd
}

// stubReleases makes releasesClient f for the duration of the test.
func stubReleases(t *testing.T, f *fakeReleases) {
	t.Helper()
	orig := releasesClient
	releasesClient = f
	t.Cleanup(func() { releasesClient = orig })
}

// fakeReleases implements upgradecheck.Releases, returning latest/latestErr and updateErr and recording the calls.
type fakeReleases struct {
	latest    string
	latestErr error
	updateErr error

	fetched     bool
	updatedWith string
}

func (f *fakeReleases) LatestVersion() (string, error) {
	f.fetched = true
	return f.latest, f.latestErr
}

func (f *fakeReleases) Update(version string) error {
	f.updatedWith = version
	return f.updateErr
}

// stubToolRegistry gives the test its own toolRegistry.
func stubToolRegistry(t *testing.T) {
	t.Helper()
	orig := toolRegistry
	toolRegistry = newToolRegistry()
	t.Cleanup(func() { toolRegistry = orig })
}

// storeCustomTool stores a valid custom tool in a stubbed toolHome and toolRegistry, returning its hash.
func storeCustomTool(t *testing.T, name string) string {
	t.Helper()
	stubToolRegistry(t)
	home := t.TempDir()
	stubToolHome(t, home)
	cfg := agenticrc.Tool{
		Name: name,
		Install: agenticrc.ToolInstall{
			URL:            "https://example.test/install.sh",
			Checksum:       strings.Repeat("a", 64),
			VersionCommand: name + " --version",
		},
	}
	require.NoError(t, agentichome.SaveCustomTool(home, cfg))
	return agentichome.CustomToolHash(cfg)
}

// stubToolHome points toolHome at dir.
func stubToolHome(t *testing.T, dir string) {
	t.Helper()
	orig := toolHome
	toolHome = dir
	t.Cleanup(func() { toolHome = orig })
}

// fakeWatchdogs implements watchdogStarter, recording each Docker context and spawned run instead of starting a process.
type fakeWatchdogs struct {
	contexts []string
	spawned  []sandbox.RunRef
}

func (f *fakeWatchdogs) For(dockerContext string) run.Watchdog {
	f.contexts = append(f.contexts, dockerContext)
	return f
}

func (f *fakeWatchdogs) Spawn(r sandbox.RunRef) error {
	f.spawned = append(f.spawned, r)
	return nil
}

// stubWatchdogs makes watchdogs a fresh fakeWatchdogs for the duration of the test.
func stubWatchdogs(t *testing.T) *fakeWatchdogs {
	t.Helper()
	orig := watchdogs
	f := &fakeWatchdogs{}
	watchdogs = f
	t.Cleanup(func() { watchdogs = orig })
	return f
}

// acceptingPrompter says yes to everything.
type acceptingPrompter struct{}

func (acceptingPrompter) TrustDir(string) error { return nil }

func (acceptingPrompter) ApproveSettings(agenticrc.Layer, []agenticrc.GuardedSetting) error {
	return nil
}

func (acceptingPrompter) OfferToolUpdate(string, string, string) bool { return true }

// assertStoredSecret asserts secretStore holds want under name.
func assertStoredSecret(t *testing.T, name, want string) {
	t.Helper()
	value, _, err := secretStore.Get(name)
	require.NoError(t, err)
	assert.Equal(t, []byte(want), value)
}

// stubSecretStore points secretStore at a temp home over a fresh in-memory keychain.
func stubSecretStore(t *testing.T) {
	t.Helper()
	secretstoretest.StubKeychain(t)
	orig := secretStore
	secretStore = secretstore.New(t.TempDir())
	t.Cleanup(func() { secretStore = orig })
}

// loadLayers loads an outer and an inner layer from temp dirs.
func loadLayers(t *testing.T, outer, inner string) agenticrc.Project {
	t.Helper()
	outerDir := t.TempDir()
	innerDir := filepath.Join(outerDir, "project")
	require.NoError(t, os.Mkdir(innerDir, 0o755))
	writeRC(t, outerDir, "root = true\n"+outer)
	writeRC(t, innerDir, inner)

	project, err := agenticrc.Load(innerDir)
	require.NoError(t, err)
	return project
}

// shownByKey returns the values sections show, by dotted key.
func shownByKey(sections []section) map[string][]string {
	shown := map[string][]string{}
	for _, s := range sections {
		for _, f := range s.fields {
			key := strings.TrimPrefix(s.header+"."+f.key, ".")
			for _, e := range f.entries {
				shown[key] = append(shown[key], e.value)
			}
		}
	}
	return shown
}
