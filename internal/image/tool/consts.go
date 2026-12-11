package tool

const (
	// ToolsDirName is the subdirectory under $TOOL_HOME where each tool's persistent state lives.
	ToolsDirName = "tools"

	// toolHomeVar is the host-side mount placeholder for the agentic data directory.
	toolHomeVar = "$TOOL_HOME"
)
