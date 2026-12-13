package sidecars

// BuildOptions controls how a sidecar image is built.
type BuildOptions struct {
	Registry string // registry prefix for base images
	NoCache  bool   // disable the layer cache; implies Pull
	Pull     bool   // re-pull the base images
}
