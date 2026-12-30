//go:build integration

// Command fakeregistry is the tests' private registry, with one image and Harbor-style token auth.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
)

const (
	// certFile and keyFile are the HTTPS leaf, mounted by platform.FakeResource.ServingRegistry.
	certFile = "/certs/upstream.pem"
	keyFile  = "/certs/upstream-key.pem"

	// hostEnv is the registry's own hostname, for the token service's URL.
	hostEnv = "REGISTRY_HOST"

	// userEnv and passwordEnv are the only login that may pull.
	userEnv     = "REGISTRY_USER"
	passwordEnv = "REGISTRY_PASSWORD"

	tokenPath = "/service/token"

	// imageTag is the only tag, so a push of another one has something to send.
	imageTag = "latest"

	// Bearer tokens the token service issues.
	pullToken      = "pull-token"
	anonymousToken = "anonymous-token"

	manifestType = "application/vnd.oci.image.manifest.v1+json"
	configType   = "application/vnd.oci.image.config.v1+json"
	layerType    = "application/vnd.oci.image.layer.v1.tar+gzip"
)

// descriptor points at a blob.
type descriptor struct {
	MediaType string `json:"mediaType"`
	Digest    string `json:"digest"`
	Size      int    `json:"size"`
}

// image is the registry's only image, served under every name.
type image struct {
	manifest []byte
	blobs    map[string][]byte // by digest
}

func main() {
	img, err := newImage()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	http.HandleFunc(tokenPath, issueToken)
	http.HandleFunc("/v2/", img.serve)

	fmt.Println(http.ListenAndServeTLS(":443", certFile, keyFile, nil))
	os.Exit(1)
}

// newImage builds an image with one file.
func newImage() (image, error) {
	layer, diffID, err := newLayer()
	if err != nil {
		return image{}, err
	}

	config, err := json.Marshal(map[string]any{
		"architecture": runtime.GOARCH,
		"os":           "linux",
		"config":       map[string]any{},
		"rootfs": map[string]any{
			"type":     "layers",
			"diff_ids": []string{diffID},
		},
	})
	if err != nil {
		return image{}, err
	}

	manifest, err := json.Marshal(map[string]any{
		"schemaVersion": 2,
		"mediaType":     manifestType,
		"config":        describe(configType, config),
		"layers":        []descriptor{describe(layerType, layer)},
	})
	if err != nil {
		return image{}, err
	}

	return image{
		manifest: manifest,
		blobs: map[string][]byte{
			digest(config): config,
			digest(layer):  layer,
		},
	}, nil
}

// newLayer returns a gzipped tar with one file and the digest of the plain tar.
func newLayer() (layer []byte, diffID string, err error) {
	content := []byte("private\n")

	var plain bytes.Buffer
	tw := tar.NewWriter(&plain)
	header := &tar.Header{
		Name: "private.txt",
		Mode: 0o644,
		Size: int64(len(content)),
	}
	if err := tw.WriteHeader(header); err != nil {
		return nil, "", err
	}

	if _, err := tw.Write(content); err != nil {
		return nil, "", err
	}

	if err := tw.Close(); err != nil {
		return nil, "", err
	}

	var zipped bytes.Buffer
	gz := gzip.NewWriter(&zipped)
	if _, err := gz.Write(plain.Bytes()); err != nil {
		return nil, "", err
	}

	if err := gz.Close(); err != nil {
		return nil, "", err
	}

	return zipped.Bytes(), digest(plain.Bytes()), nil
}

// issueToken gives a login a pull token and, like Harbor, an anonymous request one that can't pull.
func issueToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	token := anonymousToken
	if user, password, ok := r.BasicAuth(); ok {
		if user != os.Getenv(userEnv) || password != os.Getenv(passwordEnv) {
			http.Error(w, "wrong login", http.StatusUnauthorized)
			return
		}
		token = pullToken
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
}

// serve answers the pull API, asking for a token first.
func (i image) serve(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+pullToken {
		challenge := fmt.Sprintf(`Bearer realm="https://%s%s",service="fakeregistry"`, os.Getenv(hostEnv), tokenPath)
		w.Header().Set("WWW-Authenticate", challenge)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	ref := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	isManifest := strings.Contains(r.URL.Path, "/manifests/")
	switch {
	case r.URL.Path == "/v2/":
		w.WriteHeader(http.StatusOK)
	case isManifest && (ref == imageTag || ref == digest(i.manifest)):
		write(w, manifestType, i.manifest)
	case i.blobs[ref] != nil:
		write(w, "application/octet-stream", i.blobs[ref])
	default:
		http.NotFound(w, r)
	}
}

// write sends content with its type, length and digest.
func write(w http.ResponseWriter, contentType string, content []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(content)))
	w.Header().Set("Docker-Content-Digest", digest(content))
	_, _ = w.Write(content)
}

// describe returns content's descriptor.
func describe(mediaType string, content []byte) descriptor {
	return descriptor{
		MediaType: mediaType,
		Digest:    digest(content),
		Size:      len(content),
	}
}

// digest returns content's sha256 digest.
func digest(content []byte) string {
	sum := sha256.Sum256(content)
	return "sha256:" + hex.EncodeToString(sum[:])
}
