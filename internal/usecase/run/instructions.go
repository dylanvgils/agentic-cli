package run

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/instructions"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/network/credentials"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// prepareInstructions returns run id's snapshot mount, written unless it's a dry run.
func (s *Service) prepareInstructions(c runConfig, id sandbox.RunID, content string) (string, error) {
	if !c.Tool.Runtime.HasInstructions() {
		return "", nil
	}

	hostPath := c.Tool.Runtime.InstructionsHostPath(c.Homes.Tool)
	path := snapshotPath(id, hostPath)
	if !c.DryRun {
		if err := writeRunInstructions(c, path, content); err != nil {
			return "", err
		}
	}

	if content == "" {
		return "", nil
	}
	return sandbox.VolumeMount(path, c.Tool.Runtime.InstructionsContainerPath), nil
}

// buildInstructions assembles the environment-instructions Markdown for the tool's global instructions file, or "" when disabled via [run.instructions].
func (s *Service) buildInstructions(c runConfig) string {
	if !c.Tool.Runtime.HasInstructions() || !precedence.InstructionsEnabled(c.RC) {
		return ""
	}

	facts := s.instructionsFacts(c)
	return renderInstructions(facts)
}

// PreviewInstructions returns the effective content a run of req would write, without prompting or touching any files.
func (s *Service) PreviewInstructions(req Request) (string, error) {
	// Only previews, so the unapproved config is fine
	tool, err := s.runTool(req, req.Project.Config)
	if err != nil {
		return "", err
	}
	req.Tool = tool
	if !req.Tool.Runtime.HasInstructions() {
		return "", fmt.Errorf("%s has no global instructions file", req.Target.ToolName)
	}

	rc := withRunCredentials(req, tool)
	if req.Target.ImageName, err = s.imageName(req, rc); err != nil {
		return "", err
	}

	choice := chooseRuntime(req.Flags, rc)
	r, err := s.runner(choice.name, choice.backend)
	if err != nil {
		return "", err
	}
	c, err := s.resolveRun(req, rc, choice, r)
	if err != nil {
		return "", err
	}

	content := s.buildInstructions(c)
	if content == "" {
		return "", nil
	}

	toolsDir := filepath.Join(c.Homes.Tool, tools.ToolsDirName)
	hostPath := c.Tool.Runtime.InstructionsHostPath(c.Homes.Tool)
	return instructions.Merged(toolsDir, hostPath, content)
}

// instructionsFacts inspects the image and resolves the run's settings into what the block describes.
func (s *Service) instructionsFacts(c runConfig) instructionsFacts {
	creds := c.RC.Run.Proxy.Credentials

	return instructionsFacts{
		caps:          c.Runtime.Caps,
		image:         c.Image,
		containerHome: c.Homes.Container,
		mounts:        c.Mounts.Base,
		sandboxDirs:   c.Mounts.SandboxDirs,
		ephemeralDirs: c.ephemeralDirs(),
		limits:        c.Limits,
		dindLimits:    c.Dind.Limits,
		proxyMode:     c.Egress.Mode,
		dindEnabled:   c.Dind.Enabled,
		ports:         c.Ports,
		rules:         c.Egress.Rules,
		registries:    credentials.RegistryHosts(creds),
		pullOnly:      credentials.PullOnlyHosts(creds),
		webSearchTool: c.Tool.Runtime.WebSearchTool,
		custom:        c.RC.Run.Instructions.Custom,
	}
}

// saveSnapshot saves run's instructions snapshot back to its tool's instructions file, if it has both.
func (s *Service) saveSnapshot(run sandbox.RunRef) error {
	toolRuntime := tools.Runtime{InstructionsFile: run.InstructionsFile}
	if !toolRuntime.HasInstructions() {
		return nil
	}

	hostPath := toolRuntime.InstructionsHostPath(run.ToolHome)
	path := snapshotPath(run.ID, hostPath)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	toolsDir := filepath.Join(run.ToolHome, tools.ToolsDirName)
	if err := instructions.FinalizeSnapshot(toolsDir, hostPath, path); err != nil {
		return fmt.Errorf("save instructions: %w", err)
	}
	return nil
}

// writeRunInstructions writes content's snapshot to path, or strips a stale block without content.
func writeRunInstructions(c runConfig, path, content string) error {
	if content == "" {
		return writeToolInstructions(c.Tool.Runtime, c.Homes.Tool, "")
	}

	toolsDir := filepath.Join(c.Homes.Tool, tools.ToolsDirName)
	hostPath := c.Tool.Runtime.InstructionsHostPath(c.Homes.Tool)
	return instructions.PrepareSnapshot(toolsDir, hostPath, content, path)
}

// writeToolInstructions writes content as the managed block of rt's global instructions file.
func writeToolInstructions(rt tools.Runtime, toolHome, content string) error {
	return instructions.WriteManaged(filepath.Join(toolHome, tools.ToolsDirName), rt.InstructionsHostPath(toolHome), content)
}

// snapshotPath returns run id's instructions snapshot in its temp dir, keeping hostPath's extension.
func snapshotPath(id sandbox.RunID, hostPath string) string {
	return filepath.Join(sandbox.RunTempDir(id), "instructions"+filepath.Ext(hostPath))
}
