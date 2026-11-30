package apispec

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteCandidateReplacesHardLinkWithoutChangingSource(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.json")
	candidate := filepath.Join(dir, "generated-api", "openapi.json")
	if err := os.MkdirAll(filepath.Dir(candidate), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("source snapshot"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(source, candidate); err != nil {
		t.Skipf("hard links are unavailable: %v", err)
	}

	if err := writeCandidate(candidate, []byte("candidate document")); err != nil {
		t.Fatalf("writeCandidate() error = %v", err)
	}

	sourceContent, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if string(sourceContent) != "source snapshot" {
		t.Fatalf("source snapshot changed to %q", sourceContent)
	}
	candidateContent, err := os.ReadFile(candidate)
	if err != nil {
		t.Fatal(err)
	}
	if string(candidateContent) != "candidate document" {
		t.Fatalf("candidate content = %q", candidateContent)
	}
}
