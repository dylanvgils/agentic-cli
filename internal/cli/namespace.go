package cli

import (
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/usecase/clean"
	"github.com/spf13/cobra"
)

var namespaceCmd = &cobra.Command{
	Use:     "namespace",
	Aliases: []string{"ns"},
	Short:   "Manage namespaces",
	Long:    "Manage namespaces derived from built agentic images.",
	Args:    cobra.NoArgs,
	RunE:    showHelp,
}

var namespaceListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List all known namespaces",
	Args:    cobra.NoArgs,
	RunE:    runNamespaceList,
}

var namespacePruneCmd = &cobra.Command{
	Use:   "prune",
	Short: "Remove all images in the active or specified namespace",
	Args:  cobra.NoArgs,
	RunE:  runNamespacePrune,
}

var namespacesCmd = &cobra.Command{
	Use:   "namespaces",
	Short: "List all known namespaces (shortcut for namespace list)",
	Args:  cobra.NoArgs,
	RunE:  runNamespaceList,
}

func init() {
	rootCmd.AddCommand(namespaceCmd, namespacesCmd)
	namespaceCmd.AddCommand(namespaceListCmd, namespacePruneCmd)

	addYesFlag(namespacePruneCmd, "remove the images without asking")
	addNamespaceFlag(namespacePruneCmd)
}

func runNamespaceList(_ *cobra.Command, _ []string) error {
	return listNamespaces()
}

func runNamespacePrune(cmd *cobra.Command, _ []string) error {
	namespace, err := projectNamespace(cmd)
	if err != nil {
		return err
	}

	svc := newCleanService()
	plan, err := svc.Resolve(clean.Scope{
		Namespace:      namespace,
		WholeNamespace: true,
	})
	if err != nil {
		return err
	}

	// Only ask when there is something to remove
	if len(plan.Targets) == 0 {
		logging.Infof("no images found in namespace %q", namespace)
		return nil
	}

	prompter := newConfirmPrompter(cmd)
	ok, err := prompter.ConfirmNamespacePrune(namespace)
	if err != nil || !ok {
		return err
	}

	logCleanSummary(plan)
	return svc.Apply(plan)
}

// listNamespaces prints each namespace that has an agentic image, sorted.
func listNamespaces() error {
	images, err := dockerClient.ListAllImages()
	if err != nil {
		return err
	}

	namespaces := uniqueNamespaces(images)
	if len(namespaces) == 0 {
		logging.Info("no agentic images found")
		return nil
	}

	slices.Sort(namespaces)
	for _, namespace := range namespaces {
		iostreams.Println(namespace)
	}

	return nil
}

// uniqueNamespaces returns the namespaces of images once each, in the order first seen.
func uniqueNamespaces(images []*docker.ImageInfo) []string {
	seen := make(map[string]bool)
	var namespaces []string
	for _, image := range images {
		if image.Namespace != "" && !seen[image.Namespace] {
			seen[image.Namespace] = true
			namespaces = append(namespaces, image.Namespace)
		}
	}
	return namespaces
}
