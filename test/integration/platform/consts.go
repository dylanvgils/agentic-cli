//go:build integration

package platform

// Shared constants of the package.

const (
	// Namespace keeps test images apart from the user's own.
	Namespace = "agentic-itest"

	// Tool is the tool every test runs.
	Tool = "claude"

	// ToolImage is the test tool's image.
	ToolImage = Namespace + "-" + Tool

	// LayersNamespace holds the test tool's image with every extra base layer, apart from the plain one the other tests run.
	LayersNamespace = Namespace + "-layers"

	// DockerNamespace holds the test tool's image with the docker layer, for the --dind runs.
	DockerNamespace = Namespace + "-docker"

	// Differ from the defaults, so a limit inherited from the host can't pass as applied
	PidsLimit = "321"
	Memory    = "300m"
	CPUs      = "1.5"
)

// Mirrors internal/runtime/docker labels; duplicated so the tests stay black-box
const (
	labelProject    = "project=agentic-cli"
	labelOwner      = "agentic.owner"
	labelStarted    = "agentic.started"
	labelTimeFormat = "2006-01-02T15:04:05Z"
)

// runtimeMicrosandbox is the --runtime value of the microsandbox runtime.
const runtimeMicrosandbox = "microsandbox"

// Fake resource label.
const (
	// labelRun marks the fakes of one package run, so the end-of-run cleanup catches the ones a test's cleanup missed.
	labelRun = "agentic.itest.run"
)
