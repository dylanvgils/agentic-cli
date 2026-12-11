package toolimage

import (
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// cacheBustInstructions declares CACHEBUST and references it in a no-op RUN, so --build-arg CACHEBUST=<value> busts the rest of the stage's cache.
func cacheBustInstructions() []df.Instruction {
	return []df.Instruction{
		df.Arg{Key: "CACHEBUST", Default: ""},
		df.Run{Command: `: "${CACHEBUST}"`},
	}
}

// skipInstallChecksumArg declares SKIP_INSTALL_CHECKSUM, so --build-arg SKIP_INSTALL_CHECKSUM=true bypasses installer script checksum verification for tools that check it.
func skipInstallChecksumArg() df.Instruction {
	return df.Arg{Key: "SKIP_INSTALL_CHECKSUM", Default: "false"}
}
