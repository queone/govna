package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: add DIRECTORY NAME")
		os.Exit(2)
	}
	dir, name := os.Args[1], os.Args[2]
	index, err := os.OpenFile(filepath.Join(dir, "index"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err == nil {
		_, err = fmt.Fprintln(index, name)
		closeErr := index.Close()
		if err == nil {
			err = closeErr
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "add:", err)
		os.Exit(1)
	}
	fmt.Println("add", name)
}
