package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReferenceLocation(t *testing.T) {
	dir := t.TempDir()
	if refs, err := readPackagedReferences(dir); refs != nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("absent optional directory: %v", err)
	}
	subdir := filepath.Join(dir, "hanzi")
	if err := os.Mkdir(subdir, 0755); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(subdir, "medians.txt")
	for _, tc := range []struct {
		text string
		want bool
	}{
		{"三 10,10 50,10 | 15,30 45,30 | 5,50 55,50\r\n", true},
		{"三 10,10 invalid", false},
	} {
		if err := os.WriteFile(name, []byte(tc.text), 0644); err != nil {
			t.Fatal(err)
		}
		refs, err := readPackagedReferences(dir)
		if (refs != nil) != tc.want || (err == nil) != tc.want {
			t.Errorf("expected usable reference file = %v, got %v", tc.want, err)
		}
	}
}
