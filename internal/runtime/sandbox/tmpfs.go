package sandbox

import "strings"

// TmpfsOptions configures a tmpfs mount.
type TmpfsOptions struct {
	Exec bool
	Size string
	// Mode is the mount's permissions, e.g. "1777"; empty copies those of the image's dir
	Mode string
}

// TmpfsMount builds a Docker tmpfs spec: path[:options]
func TmpfsMount(path string, opts TmpfsOptions) string {
	var parts []string
	if opts.Exec {
		parts = append(parts, "exec")
	}

	if opts.Size != "" {
		parts = append(parts, "size="+opts.Size)
	}

	if opts.Mode != "" {
		parts = append(parts, "mode="+opts.Mode)
	}

	if len(parts) == 0 {
		return path
	}

	return path + ":" + strings.Join(parts, ",")
}
