package sandbox

import "cmp"

// DefaultLimits groups the default resource limits.
var DefaultLimits = ResourceLimits{PidsLimit: DefaultPidsLimit, CPUs: DefaultCPUs, Memory: DefaultMemory}

// ResourceLimits holds a container's PID, CPU and memory limits; empty means unset.
type ResourceLimits struct {
	PidsLimit string
	CPUs      string
	Memory    string
}

// Or returns l with each empty limit filled from fallback.
func (l ResourceLimits) Or(fallback ResourceLimits) ResourceLimits {
	return ResourceLimits{
		PidsLimit: cmp.Or(l.PidsLimit, fallback.PidsLimit),
		CPUs:      cmp.Or(l.CPUs, fallback.CPUs),
		Memory:    cmp.Or(l.Memory, fallback.Memory),
	}
}
