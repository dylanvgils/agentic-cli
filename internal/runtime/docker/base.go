package docker

import (
	"fmt"
	"slices"
)

// PullBase pulls base and reports whether image is built on it.
func (c *Client) PullBase(image, base string) (bool, error) {
	if _, err := c.run("pull", arg("quiet"), base); err != nil {
		return false, fmt.Errorf("pull %s: %w", base, err)
	}

	baseLayers, err := c.imageLayers(base)
	if err != nil {
		return false, err
	}

	layers, err := c.imageLayers(image)
	if err != nil {
		return false, err
	}

	return hasBaseLayers(layers, baseLayers), nil
}

// imageLayers returns the layer digests of image, none when it is missing.
func (c *Client) imageLayers(image string) ([]string, error) {
	result, err := c.inspectImage(image)
	if err != nil || result == nil {
		return nil, err
	}

	return result.RootFS.Layers, nil
}

// hasBaseLayers reports whether layers start with base; an empty base never matches.
func hasBaseLayers(layers, base []string) bool {
	if len(base) == 0 || len(layers) < len(base) {
		return false
	}

	return slices.Equal(layers[:len(base)], base)
}
