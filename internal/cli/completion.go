package cli

import (
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/spf13/cobra"
)

// builtToolNamesFunc completes the first arg with the built tools.
func builtToolNamesFunc(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	// Reload, as the initializer ran before --home was parsed; skipped tools aren't suggested
	_ = addCustomTools()

	// Complete from the flag or default namespace when the config is broken (nil Config); only lists, so unapproved is fine
	project, _ := currentProject(cmd)
	namespace := resolveNamespace(cmd, project.Config)

	var names []string
	for _, name := range toolRegistry.Names() {
		imageName, _ := toolRegistry.ImageName(namespace, name)
		if info, err := dockerClient.InspectImage(imageName); err == nil && info != nil {
			names = append(names, name)
		}
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

// toolNamesFunc completes the first arg with every known tool, built or not.
func toolNamesFunc(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	// Reload, as the initializer ran before --home was parsed; skipped tools aren't suggested
	_ = addCustomTools()
	return toolRegistry.Names(), cobra.ShellCompDirectiveNoFileComp
}

// buildToolNamesFunc is toolNamesFunc plus the project's tools.
func buildToolNamesFunc(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	names, directive := toolNamesFunc(cmd, args, toComplete)
	if len(args) > 0 {
		return names, directive
	}

	// A broken config has a nil Config; only lists, so unapproved is fine
	project, _ := currentProject(cmd)
	if project.Config != nil {
		names = allToolNames(project.Config)
	}
	return names, directive
}

// namespacesFunc completes --namespace with the namespaces in use.
func namespacesFunc(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
	images, err := dockerClient.ListAllImages()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	return uniqueNamespaces(images), cobra.ShellCompDirectiveNoFileComp
}

// volumeNamesFunc completes the first arg with the volume names.
func volumeNamesFunc(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	all, err := newVolumeService().List()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	var names []string
	for _, v := range all {
		if !slices.Contains(names, v.Name) {
			names = append(names, v.Name)
		}
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

// dockerContextsFunc completes --docker-context with the Docker contexts.
func dockerContextsFunc(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
	names, err := dockerClient.ListContexts()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

// baseLayersFunc completes --base and --base-exact with the known extra layers, after any already listed comma-separated;
// it adds no trailing space so another ",layer" can follow.
func baseLayersFunc(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	prefix := ""
	listed := map[string]bool{}
	if i := strings.LastIndex(toComplete, ","); i >= 0 {
		prefix = toComplete[:i+1]
		for _, name := range strings.Split(toComplete[:i], ",") {
			listed[name] = true
		}
	}

	var names []string
	for _, name := range layerSet.Extras() {
		if !listed[name] {
			names = append(names, prefix+name)
		}
	}
	return names, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
}

// proxyIntegrationsFunc completes --proxy-integration with the known integration names.
func proxyIntegrationsFunc(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
	return sandbox.EgressIntegrations(), cobra.ShellCompDirectiveNoFileComp
}

// proxyBackendsFunc completes --proxy-backend with the backend names.
func proxyBackendsFunc(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
	return []string{agenticrc.BackendNative, agenticrc.BackendAgentic}, cobra.ShellCompDirectiveNoFileComp
}

// configFormatsFunc completes config --format with the output formats.
func configFormatsFunc(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
	return []string{formatText, formatTOML}, cobra.ShellCompDirectiveNoFileComp
}

// runtimesFunc completes --runtime with every runtime's name.
func runtimesFunc(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
	names := make([]string, len(sandbox.Runtimes))
	for i, r := range sandbox.Runtimes {
		names[i] = string(r)
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}
