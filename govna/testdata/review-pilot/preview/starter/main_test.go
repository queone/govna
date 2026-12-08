package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestAdd(t *testing.T) {
	dir := t.TempDir()
	output, err := exec.Command("go", "run", ".", dir, "apple").CombinedOutput()
	if err != nil || string(output) != "add apple\n" {
		t.Fatalf("add: %q (%v)", output, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "index"))
	if err != nil || string(data) != "apple\n" {
		t.Fatalf("index: %q (%v)", data, err)
	}
}
