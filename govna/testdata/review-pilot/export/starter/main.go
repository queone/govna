package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
)

type record struct {
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
}

func export(format string, records []record) error {
	switch format {
	case "csv":
		writer := csv.NewWriter(os.Stdout)
		for _, row := range records {
			if err := writer.Write([]string{row.Name}); err != nil {
				return err
			}
		}
		writer.Flush()
		return writer.Error()
	case "json":
		return json.NewEncoder(os.Stdout).Encode(records)
	default:
		return fmt.Errorf("unknown format %q: choose csv or json", format)
	}
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: export FORMAT")
		os.Exit(2)
	}
	var records []record
	err := json.NewDecoder(os.Stdin).Decode(&records)
	if err == nil {
		err = export(os.Args[1], records)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "export:", err)
		os.Exit(1)
	}
}
