package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveRemovesPartialExportAndNeverReplacesAnExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "comments.jsonl")
	failure := errors.New("interrupted")
	_, err := save(path, func(out io.Writer) (int, error) { _, _ = io.WriteString(out, "partial"); return 0, failure })
	if !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial export left behind: %v", err)
	}
	n, err := save(path, func(out io.Writer) (int, error) { _, err := io.WriteString(out, "{}\n"); return 1, err })
	if n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if _, err := save(path, nil); !errors.Is(err, os.ErrExist) {
		t.Fatalf("existing file overwritten: %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "{}\n" {
		t.Fatal("lost first export")
	}
}
