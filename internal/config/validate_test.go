package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFaultConfig_Validation(t *testing.T) {
	cases := map[string]struct {
		yaml string
		ok   bool
	}{
		"empty file":        {"", true},
		"misspelled field":  {"drop_probabilty: 0.5", false},
		"loss above 1":      {"drop_probability: 1.5", false},
		"loss not a number": {"drop_probability: .nan", false},
		"delay overflows":   {"max_delay_ticks: 18446744073709551615", false},
		"skew overflows":    {"clock_skew: {n1: 9223372036854775807}", false},
		"recovers too soon": {"crash_schedule: [{node: n1, crash_time: 5, recover_time: 5}]", false},
		"outages overlap":   {"crash_schedule: [{node: n1, crash_time: 1, recover_time: 9}, {node: n1, crash_time: 3, recover_time: 5}]", false},
		"down for good":     {"crash_schedule: [{node: n1, crash_time: 1}, {node: n1, crash_time: 3, recover_time: 5}]", false},
		"outages in a row":  {"crash_schedule: [{node: n1, crash_time: 1, recover_time: 3}, {node: n1, crash_time: 3, recover_time: 5}, {node: n2, crash_time: 2}]", true},
	}
	for name, c := range cases {
		path := filepath.Join(t.TempDir(), "f.yaml")
		if err := os.WriteFile(path, []byte(c.yaml), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadFaultConfig(path); (err == nil) != c.ok {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestShippedConfigsLoad(t *testing.T) {
	paths, _ := filepath.Glob("../../configs/*.yaml")
	if len(paths) == 0 {
		t.Fatal("no configs found")
	}
	for _, p := range paths {
		if _, err := LoadFaultConfig(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
}
