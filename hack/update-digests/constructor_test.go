package main

import (
	"strings"
	"testing"
)

const constructor = `components:
  - name: github.com/openmcp-project/openmcp
    labels:
    - name: "some-label"
      value: "some-value"
    version: "${OPENMCP_VERSION}"
    componentReferences:
      # a comment that must survive
      - componentName: github.com/openmcp-project/first
        name: first
        # renovate: datasource=github-releases depName=openmcp-project/first
        version: "v1.0.0"

      - componentName: github.com/openmcp-project/second
        name: second
        version: "v2.0.0"
        digest:
          hashAlgorithm: SHA-256
          normalisationAlgorithm: jsonNormalisation/v4alpha3
          value: stale
    resources: []
`

var digests = map[string]digest{
	"first":  {HashAlgorithm: "SHA-256", NormalisationAlgorithm: "jsonNormalisation/v4alpha3", Value: "aaa"},
	"second": {HashAlgorithm: "SHA-256", NormalisationAlgorithm: "jsonNormalisation/v4alpha3", Value: "bbb"},
}

// first gets a new digest, the stale digest of second is replaced. Comments and blank lines stay as they are.
const expected = `components:
  - name: github.com/openmcp-project/openmcp
    labels:
    - name: "some-label"
      value: "some-value"
    version: "${OPENMCP_VERSION}"
    componentReferences:
      # a comment that must survive
      - componentName: github.com/openmcp-project/first
        name: first
        # renovate: datasource=github-releases depName=openmcp-project/first
        version: "v1.0.0"
        digest:
          hashAlgorithm: SHA-256
          normalisationAlgorithm: jsonNormalisation/v4alpha3
          value: aaa

      - componentName: github.com/openmcp-project/second
        name: second
        version: "v2.0.0"
        digest:
          hashAlgorithm: SHA-256
          normalisationAlgorithm: jsonNormalisation/v4alpha3
          value: bbb
    resources: []
`

func TestWithDigests(t *testing.T) {
	got, err := withDigests([]byte(constructor), digests)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != expected {
		t.Errorf("unexpected result:\n%s", got)
	}
}

func TestWithDigestsIsIdempotent(t *testing.T) {
	got, err := withDigests([]byte(expected), digests)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != expected {
		t.Errorf("file changed although the digests are up to date:\n%s", got)
	}
}

func TestWithDigestsFailsForMissingDigest(t *testing.T) {
	_, err := withDigests([]byte(constructor), map[string]digest{"first": digests["first"]})
	if err == nil || !strings.Contains(err.Error(), `"second"`) {
		t.Errorf("expected an error about reference second, got: %v", err)
	}
}

func TestWithoutDigests(t *testing.T) {
	got, err := withoutDigests([]byte(expected))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(got), "digest:") || strings.Contains(string(got), "hashAlgorithm") {
		t.Errorf("digest was not removed:\n%s", got)
	}
	// everything else must still be there, otherwise OCM would not build the same component
	for _, want := range []string{"componentName: github.com/openmcp-project/second", `version: "v2.0.0"`, "${OPENMCP_VERSION}"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("%q is missing:\n%s", want, got)
		}
	}
}
