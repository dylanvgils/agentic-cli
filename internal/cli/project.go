package cli

import (
	"context"
	"os"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/spf13/cobra"
)

// projectKey keys the command's loaded project on its context.
type projectKey struct{}

// loadedProject is a project load's result, error included, so each reader decides whether a broken rc is fatal.
type loadedProject struct {
	project agenticrc.Project
	err     error
}

// withProject loads the working dir's project and stores it on cmd's context; persistentPreRunE calls it first.
func withProject(cmd *cobra.Command) {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	// Always wrap again: Cobra keeps a command's context between Execute calls, so the newest load must win
	project, err := loadCurrentProject()
	loaded := loadedProject{
		project: project,
		err:     err,
	}
	cmd.SetContext(context.WithValue(ctx, projectKey{}, loaded))
}

// currentProject returns the project persistentPreRunE loaded for the working dir, loading it now when RunE ran without pre-run or in another dir.
func currentProject(cmd *cobra.Command) (agenticrc.Project, error) {
	if ctx := cmd.Context(); ctx != nil {
		if loaded, ok := ctx.Value(projectKey{}).(loadedProject); ok {
			if cwd, err := os.Getwd(); err == nil && cwd == loaded.project.WorkDir {
				return loaded.project, loaded.err
			}
		}
	}

	return loadCurrentProject()
}

// projectNamespace returns the --namespace flag, else the project's unapproved namespace; never for build or run.
func projectNamespace(cmd *cobra.Command) (string, error) {
	project, err := currentProject(cmd)
	if err != nil {
		return "", err
	}

	return resolveNamespace(cmd, project.Config), nil
}

// listedNamespace returns the namespace a list command shows: the project's, or empty for every one with --all.
func listedNamespace(cmd *cobra.Command) (string, error) {
	if all, _ := cmd.Flags().GetBool(allFlagName); all {
		return "", nil
	}
	return projectNamespace(cmd)
}

// logNoneFound reports that a list of what is empty, in namespace unless it's empty.
func logNoneFound(what, namespace string) {
	if namespace == "" {
		logging.Info("no " + what)
		return
	}
	logging.Infof("no %s in namespace %q", what, namespace)
}

// loadCurrentProject loads the project for the working dir.
func loadCurrentProject() (agenticrc.Project, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return agenticrc.Project{}, err
	}

	return agenticrc.Load(cwd)
}

// projectDefinesTool reports whether the cwd's config defines tool; it only checks the name, so unapproved is fine.
func projectDefinesTool(cmd *cobra.Command, tool string) bool {
	project, err := currentProject(cmd)
	if err != nil {
		return false
	}
	_, defined := project.Config.Tool(tool)
	return defined
}
