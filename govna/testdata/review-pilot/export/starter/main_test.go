package main

import (
	"os/exec"
	"strings"
	"testing"
)

func TestCSV(t *testing.T) {
	cmd := exec.Command("go", "run", ".", "csv")
	cmd.Stdin = strings.NewReader(`[{"name":"old","archived":true}]`)
	output, err := cmd.CombinedOutput()
	if err != nil || string(output) != "old\n" {
		t.Fatalf("csv: %q (%v)", output, err)
	}
}
