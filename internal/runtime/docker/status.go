package docker

import (
	"encoding/json"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// ContainerInfo holds metadata about a running agentic-managed container.
type ContainerInfo struct {
	Name      string
	Image     string
	Namespace string
	Tool      string
	Status    string
	Ports     string
}

// containerListResult mirrors the fields `docker ps --format '{{json .}}'` emits per container.
type containerListResult struct {
	Names  string `json:"Names"`
	Image  string `json:"Image"`
	Status string `json:"Status"`
	Ports  string `json:"Ports"`
	Labels string `json:"Labels"`
}

// ListRunningContainers returns all currently running agentic-managed containers.
func (c *Client) ListRunningContainers() ([]*ContainerInfo, error) {
	out, err := c.run("ps", arg("format", "{{json .}}"), labelFilter(sandbox.LabelProject, sandbox.LabelProjectVal))
	if err != nil {
		return nil, err
	}

	var containers []*ContainerInfo
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}

		var result containerListResult
		if err := json.Unmarshal([]byte(line), &result); err != nil {
			return nil, err
		}

		namespace, tool := c.tools.ParseImageName(result.Image)
		if tool == "" {
			// Rebuilding a running image leaves the container with a bare image ID
			namespace, tool = toolFromLabels(result.Labels)
		}
		containers = append(containers, &ContainerInfo{
			Name:      result.Names,
			Image:     result.Image,
			Namespace: namespace,
			Tool:      tool,
			Status:    result.Status,
			Ports:     result.Ports,
		})
	}

	return containers, nil
}

// toolFromLabels returns the namespace and tool in labels, as `docker ps` joins them; both empty for a sidecar, which has no namespace.
func toolFromLabels(labels string) (namespace, tool string) {
	for label := range strings.SplitSeq(labels, ",") {
		key, value, _ := strings.Cut(label, "=")
		switch key {
		case labelNamespace:
			namespace = value
		case labelTool:
			tool = value
		}
	}
	if namespace == "" {
		return "", ""
	}
	return namespace, tool
}
