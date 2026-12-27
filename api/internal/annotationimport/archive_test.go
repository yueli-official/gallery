package annotationimport

import (
	"os"
	"testing"
)

func TestFinalArchive(t *testing.T) {
	filename := os.Getenv("GALLERY_PACKAGE")
	if filename == "" {
		t.Skip("set GALLERY_PACKAGE and GALLERY_PACKAGE_SHA256 to verify a local export")
	}
	a, err := Read(filename, os.Getenv("GALLERY_PACKAGE_SHA256"))
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Entries) == 0 || a.Used == 0 {
		t.Fatal("empty archive")
	}
	t.Logf("images=%d people=%d terms=%d used=%d direct=%d derived=%d", len(a.Entries), a.Subjects, len(a.Vocabulary.Terms), a.Used, a.Direct, a.Inferred)
}
