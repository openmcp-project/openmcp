// update-digests recalculates the digests of all component references in the component constructor.
//
// The constructor pins every referenced component version with a digest. When a version is bumped
// (e.g. by Renovate) its digest is stale and `ocm add cv` fails with a digest mismatch.
// This tool lets the OCM CLI calculate the current digests (using a copy of the constructor without
// digests) and writes them back into the constructor. Everything else in the file stays untouched.
//
// Requires the `ocm` CLI in the PATH. The default paths are relative to the repository root,
// so run it from there:
//
//	go build -C hack/update-digests -o /tmp/update-digests . && /tmp/update-digests
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// version of the temporary component version, it is never published
const tmpVersion = "v0.0.0-update-digests"

func main() {
	constructorPath := flag.String("constructor", "component-constructor.yaml", "path to the component constructor")
	ocmConfig := flag.String("ocm-config", "ocm-config.yaml", "path to the OCM config (resolvers for the referenced components)")
	component := flag.String("component", "github.com/openmcp-project/openmcp", "name of the component defined in the constructor")
	flag.Parse()

	if err := run(*constructorPath, *ocmConfig, *component); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(constructorPath, ocmConfig, component string) error {
	constructor, err := os.ReadFile(constructorPath)
	if err != nil {
		return err
	}

	tmpDir, err := os.MkdirTemp("", "update-digests-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	// 1. Let OCM calculate the digests: build the component from a constructor without digests.
	noDigests, err := withoutDigests(constructor)
	if err != nil {
		return err
	}
	tmpConstructor := filepath.Join(tmpDir, "component-constructor.yaml")
	if err := os.WriteFile(tmpConstructor, noDigests, 0o600); err != nil {
		return err
	}
	ctf := "ctf::" + filepath.Join(tmpDir, "ctf")

	fmt.Fprintln(os.Stderr, "Calculating digests of the referenced components ...")
	if _, err := ocm("add", "cv", "--config", ocmConfig, "--constructor", tmpConstructor, "--repository", ctf); err != nil {
		return err
	}

	// 2. Read the calculated digests of the references.
	out, err := ocm("get", "cv", ctf+"//"+component+":"+tmpVersion, "-o", "json")
	if err != nil {
		return err
	}
	digests, err := parseDigests(out)
	if err != nil {
		return err
	}

	// 3. Write them to the real constructor.
	updated, err := withDigests(constructor, digests)
	if err != nil {
		return err
	}
	if bytes.Equal(updated, constructor) {
		fmt.Fprintln(os.Stderr, "Digests are up to date.")
		return nil
	}
	if err := os.WriteFile(constructorPath, updated, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Updated digests in %s.\n", constructorPath)
	return nil
}

// parseDigests extracts the digests of the component references from the output of `ocm get cv -o json`.
func parseDigests(ocmOutput []byte) (map[string]digest, error) {
	var versions []struct {
		Component struct {
			ComponentReferences []struct {
				Name   string `json:"name"`
				Digest digest `json:"digest"`
			} `json:"componentReferences"`
		} `json:"component"`
	}
	if err := json.Unmarshal(ocmOutput, &versions); err != nil {
		return nil, fmt.Errorf("parse ocm output: %w", err)
	}
	if len(versions) != 1 {
		return nil, fmt.Errorf("expected exactly one component version, got %d", len(versions))
	}

	digests := map[string]digest{}
	for _, ref := range versions[0].Component.ComponentReferences {
		if ref.Digest.Value == "" {
			return nil, fmt.Errorf("ocm did not calculate a digest for component reference %q", ref.Name)
		}
		digests[ref.Name] = ref.Digest
	}
	return digests, nil
}

// ocm runs the OCM CLI and returns its stdout.
func ocm(args ...string) ([]byte, error) {
	cmd := exec.Command("ocm", args...)
	cmd.Env = append(os.Environ(), "OPENMCP_VERSION="+tmpVersion) // used by the constructor
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ocm %v failed: %w\n%s", args[:2], err, stderr.String())
	}
	return stdout.Bytes(), nil
}
