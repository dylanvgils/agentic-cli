package cli

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/spf13/cobra"
)

const (
	// detailIndent lines detail fields up under a logging.Stepf header.
	detailIndent = "   "

	// unknownValue is shown for image fields that can't be read.
	unknownValue = "(unknown)"
)

var inspectCmd = &cobra.Command{
	Use:   "inspect <tool>",
	Short: "Show full detail for a tool's image",
	Long: "Show full detail for a tool's image in the active namespace.\n" +
		"Use --all to show the tool's image in every namespace.",
	Args:              cobra.ExactArgs(1),
	ValidArgsFunction: builtToolNamesFunc,
	RunE:              runInspect,
}

// imageDetail is one image's lines in the inspect detail view.
type imageDetail struct {
	image      string `field:"image"`
	version    string `field:"version"`
	base       string `field:"base"`
	pinned     string `field:"pinned"`
	apt        string `field:"apt"`
	aqua       string `field:"aqua"`
	installs   string `field:"installs"`
	built      string `field:"built"`
	pulled     string `field:"pulled"`
	cliVersion string `field:"agentic"`
	proxy      string `field:"proxy"`
	size       string `field:"size"`
}

func init() {
	rootCmd.AddCommand(inspectCmd)

	addNamespaceFlag(inspectCmd)
	addAllFlag(inspectCmd, allNamespacesUsage)
}

func runInspect(cmd *cobra.Command, args []string) error {
	namespace, err := projectNamespace(cmd)
	if err != nil {
		return err
	}
	tool := args[0]

	if _, err := toolRegistry.ImageName(namespace, tool); err != nil {
		return err
	}

	if all, _ := cmd.Flags().GetBool(allFlagName); all {
		return printAllNamespaceDetail(tool)
	}

	return printImageDetail(tool, namespace)
}

// printAllNamespaceDetail prints the detail of tool's image in every namespace.
func printAllNamespaceDetail(tool string) error {
	filter := docker.ToolFilter(tool)
	images, err := dockerClient.ListAllImages(filter)
	if err != nil {
		return err
	}

	found := false
	for _, info := range images {
		iostreams.Println("=> " + info.Namespace + "/" + info.Tool)
		if err := printInfoDetail(info); err != nil {
			return err
		}
		found = true
	}

	if !found {
		logging.Infof("no images found for tool %q", tool)
	}

	return nil
}

// printImageDetail prints the detail of tool's image in namespace, under a namespace/tool header.
func printImageDetail(tool, namespace string) error {
	image, err := toolRegistry.ImageName(namespace, tool)
	if err != nil {
		return err
	}
	info, err := dockerClient.InspectImage(image)
	if err != nil {
		return err
	}

	if info == nil {
		logging.Infof("no %s image found in namespace %q", tool, namespace)
		return nil
	}

	iostreams.Println("=> " + namespace + "/" + tool)
	return printInfoDetail(info)
}

// printInfoDetail prints info's labels; an empty one gets a placeholder or no line.
func printInfoDetail(info *docker.ImageInfo) error {
	proxy := "trusts the proxy CA"
	if !info.ProxyTrust {
		proxy = fmt.Sprintf("can't trust the proxy CA - rebuild with \"agentic update %s\"", info.Tool)
	}

	return writeFields(iostreams.Default().Out, detailIndent, imageDetail{
		image:      fmt.Sprintf("%s (%s)", info.Image, info.ID),
		version:    cmp.Or(info.Version, "(unknown - rebuild to capture)"),
		base:       cmp.Or(info.Base, unknownValue),
		pinned:     builtPins(info),
		apt:        info.Apt,
		aqua:       info.Aqua,
		installs:   info.CustomInstalls,
		built:      cmp.Or(info.Built, unknownValue),
		pulled:     cmp.Or(info.Pulled, "never"),
		cliVersion: cmp.Or(info.CLIVersion, unknownValue),
		proxy:      proxy,
		size:       cmp.Or(info.Size, unknownValue),
	})
}

// builtPins returns info's version pins, without those of layers it wasn't built with.
func builtPins(info *docker.ImageInfo) string {
	built := docker.RecoverList(info.VersionArgs)
	pins := docker.RecoverList(info.VersionPins)

	unused := func(pin string) bool { return !slices.Contains(built, pin) }
	used := slices.DeleteFunc(pins, unused)

	return strings.Join(used, ",")
}
