package cli

import (
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/usecase/run"
	"github.com/dylanvgils/agentic-cli/internal/usecase/sidecar"
	"github.com/dylanvgils/agentic-cli/internal/usecase/toolupdate"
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
	imageName      string
	toolArgs       []string
	skipEntrypoint bool
}

// invocation is an `agentic run` call resolved against the working dir's config.
type invocation struct {
	parsedArgs
	project    agenticrc.Project
	toolConfig tools.ToolConfig
}

// toolUpdates offers a run's due tool update through toolupdate and applies it through update.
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
	apply := func(tool, image string) error {
		return update.New(u.docker, u.upstream, req.Home).ApplyRecovered(tool, image, project, prompter)
	}
	check := toolupdate.Request{
		Home:  req.Home,
		RC:    req.RC,
		Tool:  req.Tool,
		Image: req.Image,
	}
	return toolupdate.New(u.docker, u.upstream).Check(check, prompter.OfferToolUpdate, apply)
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
	return newRunServiceFor(dockerClient)
}

// newRunServiceFor returns the run usecase over d and the cli's other clients.
func newRunServiceFor(d dockerAPI) *run.Service {
	return run.New(
		d,
		msbClient,
		toolUpdates{docker: d, upstream: upstreamClient},
		sidecar.New(d),
		watchdogs.For(d.Context()),
		commandLog,
	)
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

	parsed, err := parseArgs(args, resolveNamespace(cmd, project.Config))
	if err != nil {
		return invocation{}, err
	}

	return invocation{
		parsedArgs: parsed,
		project:    project,
		toolConfig: tools.Configs[parsed.toolName],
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
	flags.Volumes = flagVolumes
	flags.Env = flagEnv

	return run.Request{
		Target: run.Target{
			ToolName:       inv.toolName,
			ImageName:      inv.imageName,
			SkipEntrypoint: inv.skipEntrypoint,
			ToolArgs:       inv.toolArgs,
		},
		Tool:    inv.toolConfig,
		Project: inv.project,
		Flags:   flags,
	}, nil
}

// parseArgs splits args into the tool, its image in namespace and the tool args; a leading "--" skips the entrypoint.
func parseArgs(args []string, namespace string) (parsedArgs, error) {
	toolName := args[0]
	imageName, err := tools.ImageName(toolName, namespace)
	if err != nil {
		return parsedArgs{}, err
	}

	toolArgs := args[1:]
	skipEntrypoint := len(toolArgs) > 0 && toolArgs[0] == "--"
	if skipEntrypoint {
		toolArgs = toolArgs[1:]
	}

	return parsedArgs{
		toolName:       toolName,
		imageName:      imageName,
		toolArgs:       toolArgs,
		skipEntrypoint: skipEntrypoint,
	}, nil
}
