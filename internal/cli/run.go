package cli

import (
	"fmt"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/usecase/run"
	"github.com/dylanvgils/agentic-cli/internal/usecase/sidecar"
	"github.com/dylanvgils/agentic-cli/internal/usecase/update"
	"github.com/spf13/cobra"
)

var (
	flagVolumes  []string
	flagEnv      []string
	flagTrustDir bool
)

var runToolCmd = &cobra.Command{
	Use:               "run [flags] <tool> [args...]",
	Short:             "Run a tool container",
	Long:              `Run a tool container in the current directory.`,
	Args:              cobra.ArbitraryArgs,
	ValidArgsFunction: builtToolNamesFunc,
	RunE:              runTool,
}

type parsedArgs struct {
	toolName       string
	toolArgs       []string
	skipEntrypoint bool
}

// invocation is an `agentic run` call resolved against the working dir's config.
type invocation struct {
	parsedArgs
	project    agenticrc.Project
	toolConfig tools.Tool
}

// toolUpdates offers a run's due tool update through update.
type toolUpdates struct {
	docker   dockerAPI
	upstream update.Upstream
}

// Offer implements run.ToolUpdates.
func (u toolUpdates) Offer(req run.ToolUpdate, prompter run.Prompter) error {
	project := agenticrc.Project{
		Layers: req.Layers,
		Config: req.RC,
	}
	svc := update.New(u.docker, u.upstream, toolRegistry, layerSet, req.Home)
	return svc.Offer(req.Tool, req.Image, project, prompter)
}

func init() {
	rootCmd.AddCommand(runToolCmd)

	runToolCmd.Flags().StringArrayVarP(&flagVolumes, "volume", "v", nil,
		"additional volume mount (format: host:container[:options]); bind mounts are read-only unless options include rw; repeatable")
	runToolCmd.Flags().StringArrayVarP(&flagEnv, "env", "e", nil,
		"environment variable to set in the container (format: KEY=VALUE, or KEY to forward the host value); repeatable")
	runToolCmd.Flags().BoolVar(&flagTrustDir, "trust-dir", false, "trust the current directory and save it to config")
	runToolCmd.Flags().SetInterspersed(false)

	addResourceLimitFlags(runToolCmd)
	addProxyFlags(runToolCmd)
	addDindFlags(runToolCmd)
	addPortFlag(runToolCmd)
	addRuntimeFlag(runToolCmd)
	addNamespaceFlag(runToolCmd)
	addDryRunFlag(runToolCmd, "print the runtime command without running it")
	addRegistryFlag(runToolCmd)
}

func runTool(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return cmd.Help()
	}

	inv, err := parseInvocation(cmd, args)
	if err != nil {
		return err
	}

	req, err := runRequest(cmd, inv)
	if err != nil {
		return err
	}

	svc := newRunService()
	plan, err := svc.Resolve(req, newTTYPrompter())
	if err != nil {
		return err
	}

	if req.Flags.DryRun {
		return svc.DryRun(plan)
	}
	return svc.Apply(plan)
}

// newRunService returns the run usecase wired to the cli's clients; call it at command time, after dockerClient is set up.
func newRunService() *run.Service {
	updates := toolUpdates{
		docker:   dockerClient,
		upstream: upstreamClient,
	}
	sidecars := sidecar.New(dockerClient)
	dockerContext := dockerClient.Context()
	watchdog := watchdogs.For(dockerContext)
	deps := run.Deps{
		Docker:        dockerClient,
		Microsandbox:  msbClient,
		Tools:         toolRegistry,
		ToolUpdates:   updates,
		SidecarImages: sidecars,
		Watchdog:      watchdog,
		CommandLog:    commandLog,
		Secrets:       secretStore,
	}
	return run.New(deps)
}

// parseInvocation checks the working dir's project and parses the tool, image and tool args from args.
func parseInvocation(cmd *cobra.Command, args []string) (invocation, error) {
	// Check the dir before the config, so a refused dir isn't reported as a config error
	project, loadErr := currentProject(cmd)
	if err := run.CheckProjectDir(project.WorkDir); err != nil {
		return invocation{}, err
	}
	if loadErr != nil {
		return invocation{}, loadErr
	}
	if err := requireBuiltTool(project, args[0]); err != nil {
		return invocation{}, err
	}

	parsed, err := parseArgs(args)
	if err != nil {
		return invocation{}, err
	}

	// parseArgs checked the tool
	toolConfig, _ := toolRegistry.Get(parsed.toolName)
	return invocation{
		parsedArgs: parsed,
		project:    project,
		toolConfig: toolConfig,
	}, nil
}

// runRequest collects the run flags for inv; Resolve resolves them against inv's config.
func runRequest(cmd *cobra.Command, inv invocation) (run.Request, error) {
	flags, err := runtimeFlags(cmd)
	if err != nil {
		return run.Request{}, err
	}

	flags.TrustDir = flagTrustDir
	flags.DryRun, _ = cmd.Flags().GetBool(dryRunFlagName)
	flags.Registry = collectRegistry(cmd)
	flags.Namespace = namespaceFlag(cmd)
	flags.Volumes = flagVolumes
	flags.Env = flagEnv

	return run.Request{
		Target: run.Target{
			ToolName:       inv.toolName,
			SkipEntrypoint: inv.skipEntrypoint,
			ToolArgs:       inv.toolArgs,
		},
		Tool:    inv.toolConfig,
		Project: inv.project,
		Flags:   flags,
	}, nil
}

// requireBuiltTool refuses a tool project defines that agentic hasn't built yet, so it doesn't know it.
func requireBuiltTool(project agenticrc.Project, tool string) error {
	_, known := toolRegistry.Get(tool)
	_, defined := project.Config.Tool(tool)
	if defined && !known {
		return fmt.Errorf("%s is defined by this project but not built yet: run agentic build %s", tool, tool)
	}
	return nil
}

// parseArgs splits args into the tool and its args; a leading "--" skips the entrypoint.
func parseArgs(args []string) (parsedArgs, error) {
	toolName := args[0]
	if err := toolRegistry.Check(toolName); err != nil {
		return parsedArgs{}, err
	}

	toolArgs := args[1:]
	skipEntrypoint := len(toolArgs) > 0 && toolArgs[0] == "--"
	if skipEntrypoint {
		toolArgs = toolArgs[1:]
	}

	return parsedArgs{
		toolName:       toolName,
		toolArgs:       toolArgs,
		skipEntrypoint: skipEntrypoint,
	}, nil
}
