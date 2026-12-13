package sidecars

// BuildOptions controls how a sidecar image is built.
type BuildOptions struct {
	Registry string // registry prefix for base images (e.g. "myregistry.example.com")
	NoCache  bool   // disable the layer cache for all steps; also re-pulls the base images
	Pull     bool   // re-pull base images from the registry before building
}
