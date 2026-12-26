package docker

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrDaemonNotRunning is returned when the Docker daemon is not reachable.
var ErrDaemonNotRunning = errors.New("docker is not running. Start Docker and try again")

// CheckDaemon returns ErrDaemonNotRunning if `docker info` shows the daemon is unreachable.
func (c *Client) CheckDaemon() error {
	if _, err := c.run("info"); err != nil {
		return ErrDaemonNotRunning
	}
	return nil
}

// CPUs returns the daemon's CPU count, the highest limit it accepts.
func (c *Client) CPUs() (int, error) {
	out, err := c.output("info", arg("format", "{{.NCPU}}"))
	if err != nil {
		return 0, fmt.Errorf("read Docker's CPU count: %w", err)
	}

	count := strings.TrimSpace(out)
	cpus, err := strconv.Atoi(count)
	if err != nil {
		return 0, fmt.Errorf("unexpected Docker CPU count %q", count)
	}
	return cpus, nil
}
