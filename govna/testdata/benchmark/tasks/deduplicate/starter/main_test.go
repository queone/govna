package main

import (
	"os/exec"
	"testing"
)

func TestList(t *testing.T) {
	output, err := exec.Command("go", "run", ".", "a", "a", "b").CombinedOutput()
	if err != nil || string(output) != "a,a,b\n" {
		t.Fatalf("list: %q (%v)", output, err)
	}
}
