package main

import (
	"encoding/json"
	"fmt"
	"os"
)

type BatchResult struct {
	Seed       uint64   `json:"seed"`
	Passed     bool     `json:"passed"`
	Violations []string `json:"violations"`
	TracePath  string   `json:"trace_path"`
	EventsRun  uint64   `json:"events_run"`
}

func main() {
	data1, _ := os.ReadFile("results1.json")
	data2, _ := os.ReadFile("results2.json")

	var r1 []BatchResult
	var r2 []BatchResult
	json.Unmarshal(data1, &r1)
	json.Unmarshal(data2, &r2)

	if len(r1) != len(r2) {
		fmt.Println("Length mismatch")
		os.Exit(1)
	}

	for i := range r1 {
		if r1[i].Seed != r2[i].Seed || r1[i].Passed != r2[i].Passed {
			fmt.Printf("Mismatch at index %d: seed1=%d passed1=%v seed2=%d passed2=%v\n",
				i, r1[i].Seed, r1[i].Passed, r2[i].Seed, r2[i].Passed)
		}
	}
	fmt.Println("Comparison complete")
}