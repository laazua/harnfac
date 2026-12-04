package schema

import "testing"

func TestVersion(t *testing.T) {
	if Version == "" {
		t.Fatal("Version is empty")
	}
	if ManifestFile != "manifest.json" {
		t.Fatalf("ManifestFile=%q", ManifestFile)
	}
}
