//go:build integration

package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/builtin"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
)

const (
	// dockerInfoFormat summarizes the daemon, incl. whether it can enforce resource limits
	dockerInfoFormat = "server {{.ServerVersion}}, cgroup driver {{.CgroupDriver}}, cgroup v{{.CgroupVersion}}"

	// imagesBuiltEnv tells Main buildimages already built the package's images, as make test-integration does.
	imagesBuiltEnv = "AGENTIC_ITEST_IMAGES_BUILT"

	// microsandboxEnv makes a missing msb fail instead of skipping its runs, as make test-integration MSB=1 does.
	microsandboxEnv = "AGENTIC_ITEST_MICROSANDBOX"

	// buildCacheEnv makes the tool image builds import the GitHub Actions build cache ("read"), and also export it ("write").
	buildCacheEnv = "AGENTIC_ITEST_BUILD_CACHE"

	// progressInterval is how often runningSteps.report prints the steps still running.
	progressInterval = 30 * time.Second
)

// ImageSet is the images a package needs built.
type ImageSet string

const (
	// BaseImages are the proxy and test tool images.
	BaseImages ImageSet = "base"

	// DindImages adds the test tool's image with the docker layer.
	DindImages ImageSet = "dind"

	// AllImages adds every tool's image and the test tool's with every extra layer, for the smoke tests.
	AllImages ImageSet = "all"
)

// smokePackages need AllImages (SmokeMain, MicrosandboxMain).
var smokePackages = []string{"images", "microsandbox"}

// dindPackage needs DindImages (DindMain).
const dindPackage = "dind"

// step is one setup phase, timed in the output.
type step struct {
	name string
	run  func() error
}

// runningSteps tracks the names of the parallel steps that haven't finished yet.
type runningSteps struct {
	mu    sync.Mutex
	names map[string]bool
}

// newRunningSteps returns steps' names, all running.
func newRunningSteps(steps []step) *runningSteps {
	names := make(map[string]bool, len(steps))
	for _, s := range steps {
		names[s.name] = true
	}
	return &runningSteps{names: names}
}

// done marks the named step finished.
func (r *runningSteps) done(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.names, name)
}

// report prints the steps still running every progressInterval, until the returned stop is called.
func (r *runningSteps) report() (stop func()) {
	start := time.Now()
	ticker := time.NewTicker(progressInterval)
	quit := make(chan struct{})
	go func() {
		for {
			select {
			case <-quit:
				return
			case <-ticker.C:
				r.mu.Lock()
				names := slices.Sorted(maps.Keys(r.names))
				r.mu.Unlock()
				fmt.Printf("   still running after %s: %s\n", time.Since(start).Round(time.Second), strings.Join(names, ", "))
			}
		}
	}()

	return func() {
		ticker.Stop()
		close(quit)
	}
}

// ImagesFor returns the images pkgs need; no pkgs means all.
func ImagesFor(pkgs []string) ImageSet {
	if len(pkgs) == 0 {
		return AllImages
	}
	for _, pkg := range pkgs {
		if slices.Contains(smokePackages, pkg) {
			return AllImages
		}
	}
	if slices.Contains(pkgs, dindPackage) {
		return DindImages
	}
	return BaseImages
}

// BuildImages builds set's images up front, so the packages' Main can skip them.
func BuildImages(set ImageSet) error {
	skip, err := checkDocker()
	if skip || err != nil {
		return err
	}

	root, err := newRootDir()
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(root) }()

	setPaths(root)
	return runSteps(append(envSteps(), imageSteps(set)...))
}

// RemoveLeftovers removes what every package run left behind, also one whose test binary died.
func RemoveLeftovers() error {
	return runSteps(leftoverSteps())
}

// RemoveTestResources removes every run's leftovers and the test images; shared agentic-net and proxy image stay.
func RemoveTestResources() error {
	skip, err := checkDocker()
	if skip || err != nil {
		return err
	}

	root, err := newRootDir()
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(root) }()

	setPaths(root)
	steps := append(envSteps(), leftoverSteps()...)
	return runSteps(append(steps, step{"removing the test images", removeTestImages}))
}

// Main runs a package's tests in a fresh env with BaseImages.
func Main(m *testing.M) int {
	return runPackage(m, toolRunSteps(BaseImages))
}

// SmokeMain is Main with AllImages.
func SmokeMain(m *testing.M) int {
	return runPackage(m, toolRunSteps(AllImages))
}

// DindMain is Main with DindImages.
func DindMain(m *testing.M) int {
	return runPackage(m, toolRunSteps(DindImages))
}

// RuntimesMain is Main that adds microsandbox to Runtimes when msb is available.
func RuntimesMain(m *testing.M) int {
	ok, err := microsandboxAvailable()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	if !ok {
		return Main(m)
	}

	runtimes = append(runtimes, microsandboxRuntime)
	return Main(m)
}

// ProxyMain is Main without an agentic run, for the standalone proxy tests.
func ProxyMain(m *testing.M) int {
	steps := append(envSteps(), imageSteps(BaseImages)...)
	return runPackage(m, append(steps, step{"first proxy start", warmUpProxy}))
}

// MicrosandboxMain is SmokeMain for a package that runs tools in microsandbox: it skips without msb unless
// microsandboxEnv is set and loads the test tool's images into msb up front.
func MicrosandboxMain(m *testing.M) int {
	ok, err := microsandboxAvailable()
	if err != nil || !ok {
		if err != nil {
			fmt.Println(err)
			return 1
		}
		fmt.Println("msb unavailable, skipping microsandbox integration tests")
		return 0
	}
	steps := append(toolRunSteps(AllImages), microsandboxLoadStep())
	return runPackage(m, steps)
}

// checkDocker prints the daemon summary; without a daemon it skips, except on CI where skipping would hide that nothing ran.
func checkDocker() (skip bool, err error) {
	info, err := dockerRun("info", "--format", dockerInfoFormat)
	if err != nil {
		if os.Getenv("CI") != "" {
			return false, fmt.Errorf("docker unavailable: %w", err)
		}
		fmt.Printf("docker unavailable, skipping integration tests: %v\n", err)
		return true, nil
	}

	fmt.Printf("=> docker: %s\n", info)
	return false, nil
}

// setPaths points the env at root.
func setPaths(root string) {
	rootDir = root
	runID = filepath.Base(root)
	agenticBin = filepath.Join(rootDir, "agentic")
	fakeUpstreamBin = filepath.Join(rootDir, "fakeupstream")
	fakeRegistryBin = filepath.Join(rootDir, "fakeregistry")
	workDir = filepath.Join(rootDir, "work")
	agenticHome = filepath.Join(rootDir, "agentic-home")
	tmpDir = filepath.Join(rootDir, "tmp")
}

// runPackage sets up the env with steps, runs the package's tests and removes the env and this run's fakes again.
func runPackage(m *testing.M, steps []step) int {
	skip, err := checkDocker()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	if skip {
		return 0
	}

	root, err := newRootDir()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	defer func() { _ = os.RemoveAll(root) }()

	setPaths(root)
	if err := runSteps(steps); err != nil {
		fmt.Println(err)
		return 1
	}

	code := m.Run()
	if err := runSteps([]step{{"removing this run's fakes", removeRunFakes}}); err != nil {
		fmt.Println(err)
	}
	return code
}

// envSteps build the binaries and write and approve the work dir every agentic call needs.
func envSteps() []step {
	return []step{
		{"building agentic binary", buildBinary},
		{"building fake upstream and registry", buildFakeServers},
		{"writing work dir config", writeWorkDir},
		{"approving work dir settings", approveWorkDir},
	}
}

// toolRunSteps set up the env, set's images and a first agentic run.
func toolRunSteps(set ImageSet) []step {
	steps := append(envSteps(), imageSteps(set)...)
	return append(steps,
		// With --proxy so it also creates agentic-net, the proxy's egress network the tests attach fakes to
		step{"first agentic run", func() error { return runAgentic("run", "--trust-dir", "--proxy", Tool, "--", "true") }},
	)
}

// imageSteps build set's images in parallel, unless imagesBuiltEnv is set.
func imageSteps(set ImageSet) []step {
	if os.Getenv(imagesBuiltEnv) != "" {
		return nil
	}

	images := [][2]string{{Namespace, Tool}}
	if set != BaseImages {
		images = append(images, [2]string{DockerNamespace, Tool})
	}
	if set == AllImages {
		images = append(images, [2]string{LayersNamespace, Tool})
		for _, builtinTool := range builtin.Tools() {
			if builtinTool.Name != Tool {
				images = append(images, [2]string{Namespace, builtinTool.Name})
			}
		}
	}

	builds := []step{proxyImageStep()}
	updates := make([]step, 0, len(images))
	for _, image := range images {
		builds = append(builds, toolImageStep(image[0], image[1]))
		updates = append(updates, toolUpdateStep(image[0], image[1]))
	}

	steps := []step{
		{"migrating agentic home", migrateHome},
		{"building images", func() error { return runParallel(builds) }},
	}
	if os.Getenv(buildCacheEnv) != "" {
		// The cache holds the tool installs of its first build that week, so update them when upstream has a newer one
		steps = append(steps, step{"updating cached tools", func() error { return runParallel(updates) }})
	}
	return steps
}

// microsandboxLoadStep loads the test tool's plain and layers images into msb with a first run each, so the tests running
// them in parallel find them loaded instead of racing to load the same image.
func microsandboxLoadStep() step {
	run := func(namespace string) step {
		return step{namespace + "-" + Tool, func() error {
			return runAgentic("run", "--trust-dir", "--runtime", runtimeMicrosandbox, "--namespace", namespace, Tool, "--", "true")
		}}
	}
	loads := []step{
		run(Namespace),
		run(LayersNamespace),
	}
	return step{"loading images into msb", func() error { return runParallel(loads) }}
}

// leftoverSteps remove every run's fakes and, with msb, killed runs' sandboxes and the test images' msb copies, which packages share.
func leftoverSteps() []step {
	steps := []step{
		{"removing leftover fakes of every run", func() error { return removeFakes("label=" + labelRun) }},
	}
	if _, err := exec.LookPath("msb"); err == nil {
		steps = append(
			steps,
			step{"removing leftover msb sandboxes of every run", removeMicrosandboxSandboxes},
			step{"removing the test images from msb", removeMicrosandboxImages},
		)
	}
	return steps
}

// proxyImageStep builds the proxy image, so no image from older source runs the proxy tests.
func proxyImageStep() step {
	return step{"agentic-proxy", func() error { return runAgentic("proxy", "build") }}
}

// toolImageStep builds tool's test image in namespace, with the extra layers of that namespace, cached after the first run.
func toolImageStep(namespace, tool string) step {
	image := namespace + "-" + tool
	args := []string{"build", "--namespace", namespace}
	switch namespace {
	case LayersNamespace:
		set := layers.Builtin()
		extras := strings.Join(set.Extras(), ",")
		args = append(args, "--base", extras)
	case DockerNamespace:
		args = append(args, "--base", layers.DockerName)
	}
	args = append(args, buildCacheArgs(image)...)
	return step{image, func() error { return runAgentic(append(args, tool)...) }}
}

// toolUpdateStep updates tool's test image in namespace to the latest upstream tool version, without pulling base images.
func toolUpdateStep(namespace, tool string) step {
	return step{namespace + "-" + tool, func() error {
		return runAgentic("update", "--pull=false", "--namespace", namespace, tool)
	}}
}

// buildCacheArgs returns image's --cache-from and, under "write", --cache-to flags for the buildCacheEnv cache, scoped per
// ISO week so the cached layers pick up upstream patches weekly.
func buildCacheArgs(image string) []string {
	mode := os.Getenv(buildCacheEnv)
	if mode == "" {
		return nil
	}

	year, week := time.Now().ISOWeek()
	cache := fmt.Sprintf("type=gha,scope=%s-%dw%02d", image, year, week)
	args := []string{"--cache-from", cache}
	if mode == "write" {
		args = append(args, "--cache-to", cache+",mode=max,ignore-error=true")
	}
	return args
}

// migrateHome migrates the fresh AGENTIC_HOME once, or parallel builds would race through it.
func migrateHome() error {
	return runAgentic("migrate")
}

// runSteps runs steps in order, printing how long each took.
func runSteps(steps []step) error {
	for _, s := range steps {
		fmt.Printf("=> %s...\n", s.name)
		start := time.Now()
		if err := s.run(); err != nil {
			return err
		}
		fmt.Printf("   done in %s\n", time.Since(start).Round(time.Millisecond))
	}

	return nil
}

// runParallel runs steps concurrently, printing how long each took and, while they run, the ones still running, and
// returns their errors joined.
func runParallel(steps []step) error {
	running := newRunningSteps(steps)
	stop := running.report()
	defer stop()

	errs := make([]error, len(steps))
	var wg sync.WaitGroup
	for i, s := range steps {
		wg.Go(func() {
			start := time.Now()
			errs[i] = s.run()
			running.done(s.name)
			if errs[i] == nil {
				fmt.Printf("   %s done in %s\n", s.name, time.Since(start).Round(time.Millisecond))
			}
		})
	}

	wg.Wait()
	return errors.Join(errs...)
}

// buildBinary builds the agentic binary from this checkout.
func buildBinary() error {
	out, err := exec.Command("go", "build", "-o", agenticBin, "github.com/dylanvgils/agentic-cli/cmd/cli").CombinedOutput()
	if err != nil {
		return fmt.Errorf("build agentic: %w\n%s", err, out)
	}
	return nil
}

// buildFakeServers builds the fake upstream and registry for the daemon's platform, not the host's.
func buildFakeServers() error {
	platform, err := dockerRun("version", "--format", "{{.Server.Os}} {{.Server.Arch}}")
	if err != nil {
		return fmt.Errorf("read the daemon platform: %w", err)
	}
	goos, goarch, _ := strings.Cut(platform, " ")

	for _, bin := range []string{fakeUpstreamBin, fakeRegistryBin} {
		pkg := "github.com/dylanvgils/agentic-cli/test/integration/cmd/" + filepath.Base(bin)

		cmd := exec.Command("go", "build", "-tags", "integration", "-o", bin, pkg)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+goarch)

		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("build %s: %w\n%s", filepath.Base(bin), err, out)
		}
	}

	return nil
}

// writeWorkDir creates the env's dirs and writes the work dir's .agenticrc.toml.
func writeWorkDir() error {
	// AGENTIC_HOME too, since with prebuilt images no build creates it before the approval
	for _, dir := range []string{workDir, tmpDir, agenticHome} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(workDir, ".agenticrc.toml"), []byte(rcContents), 0o644)
}

// approveWorkDir approves the work dir's .agenticrc.toml settings.
func approveWorkDir() error {
	if err := approveSettings(filepath.Join(workDir, ".agenticrc.toml")); err != nil {
		return fmt.Errorf("approve work dir settings: %w", err)
	}
	return nil
}

// runAgentic runs agentic in the shared work dir, returning its output with the error.
func runAgentic(args ...string) error {
	if out, err := AgenticCmd(args...).CombinedOutput(); err != nil {
		return fmt.Errorf("agentic %s: %w\n%s", strings.Join(args, " "), err, out)
	}
	return nil
}

// warmUpProxy starts the proxy once before the tests, as the first hardened start can stall on a fresh daemon.
func warmUpProxy() error {
	_, _ = dockerRun("run", "--rm", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", sidecars.ProxyImage)
	return nil
}

// microsandboxAvailable reports whether msb is installed; an error when microsandboxEnv requires it.
func microsandboxAvailable() (bool, error) {
	version, err := exec.Command("msb", "--version").CombinedOutput()
	if err != nil {
		if os.Getenv(microsandboxEnv) != "" {
			return false, fmt.Errorf("msb unavailable: %w\n%s", err, version)
		}
		return false, nil
	}

	fmt.Printf("=> msb: %s\n", strings.TrimSpace(string(version)))
	return true, nil
}

// removeTestImages removes the test namespaces' images and their msb copies.
func removeTestImages() error {
	for _, builtinTool := range builtin.Tools() {
		if err := runAgentic("clean", builtinTool.Name, "--namespace", Namespace); err != nil {
			return err
		}
	}

	for _, namespace := range []string{LayersNamespace, DockerNamespace} {
		if err := runAgentic("clean", Tool, "--namespace", namespace); err != nil {
			return err
		}
	}

	return nil
}

// removeMicrosandboxImages removes the msb copies of the test images, which agentic loads on the first msb run.
func removeMicrosandboxImages() error {
	out, err := exec.Command("msb", "images", "--quiet").Output()
	if err != nil {
		return fmt.Errorf("list msb images: %w", err)
	}

	var errs []error
	for ref := range strings.FieldsSeq(string(out)) {
		if !isTestImage(ref) {
			continue
		}
		if out, err := exec.Command("msb", "rmi", ref).CombinedOutput(); err != nil {
			errs = append(errs, fmt.Errorf("msb rmi %s: %w\n%s", ref, err, out))
		}
	}
	return errors.Join(errs...)
}

// removeMicrosandboxSandboxes force-removes the msb sandboxes of the test images; a finished run removes its own, but a
// killed one can leave a crashed or incomplete one behind.
func removeMicrosandboxSandboxes() error {
	out, err := exec.Command("msb", "ls", "--format", "json").Output()
	if err != nil {
		return fmt.Errorf("list msb sandboxes: %w", err)
	}

	var sandboxes []struct {
		Name  string `json:"name"`
		Image string `json:"image"`
	}
	if err := json.Unmarshal(out, &sandboxes); err != nil {
		return fmt.Errorf("parse msb sandbox list: %w", err)
	}

	var names []string
	for _, sb := range sandboxes {
		if isTestImage(sb.Image) {
			names = append(names, sb.Name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	if out, err := exec.Command("msb", append([]string{"rm", "--force"}, names...)...).CombinedOutput(); err != nil {
		return fmt.Errorf("msb rm %s: %w\n%s", strings.Join(names, " "), err, out)
	}
	return nil
}

// isTestImage reports whether ref names one of the test namespaces' images, which no real run uses.
func isTestImage(ref string) bool {
	repo, _ := microsandbox.SplitRef(ref)
	return strings.HasPrefix(repo, Namespace+"-")
}

// newRootDir creates the env's root dir under test/integration in this checkout, the same parent for every package's
// test binary, since a sidecar daemon only sees /workspace bind-mount sources.
func newRootDir() (string, error) {
	gomod, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		return "", fmt.Errorf("find module root: %w", err)
	}
	parent := filepath.Join(filepath.Dir(strings.TrimSpace(string(gomod))), "test", "integration")
	return os.MkdirTemp(parent, ".home-")
}
