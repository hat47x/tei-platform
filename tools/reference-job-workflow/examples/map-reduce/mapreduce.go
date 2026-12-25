// Command mapreduce is the single helper program of the generic map/reduce
// reference example. It is deliberately not a business program: one shard mode
// computes a deterministic numeric sum, and the reduce mode reads every shard
// record, refuses an unexpected file count, and writes one total.
//
// MAPREDUCE_FAIL_AFTER_WRITE simulates a shard whose output landed and whose
// process failed afterwards, so the reference runner must not treat a missing
// success receipt as "not applied".
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

type shard struct {
	Seed  int64 `json:"seed"`
	Count int64 `json:"count"`
	Sum   int64 `json:"sum"`
}

func main() {
	mode := flag.String("mode", "", "map or reduce")
	out := flag.String("out", "", "output path")
	seed := flag.Int64("seed", 0, "deterministic shard seed (map)")
	count := flag.Int64("count", 1000, "number of terms to sum (map)")
	dir := flag.String("dir", "", "directory of shard records (reduce)")
	expectedFiles := flag.Int("expect-files", 0, "required number of shard files (reduce)")
	flag.Parse()

	switch *mode {
	case "map":
		runMap(*seed, *count, *out)
	case "reduce":
		runReduce(*dir, *expectedFiles, *out)
	default:
		fmt.Fprintln(os.Stderr, "mapreduce: -mode must be map or reduce")
		os.Exit(2)
	}
}

func runMap(seed, count int64, out string) {
	if out == "" {
		fmt.Fprintln(os.Stderr, "mapreduce: -out is required")
		os.Exit(2)
	}
	var sum int64
	for k := int64(1); k <= count; k++ {
		sum += seed*1009 + k*17 + k%7
	}
	record := map[string]any{"seed": seed, "count": count, "sum": sum}
	encoded, err := json.Marshal(record)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mapreduce: encode the shard: ", err)
		os.Exit(2)
	}
	writeFile(out, append(encoded, '\n'))
	if os.Getenv("MAPREDUCE_FAIL_AFTER_WRITE") == "1" {
		fmt.Fprintln(os.Stderr, "mapreduce: simulated failure after the effect landed")
		os.Exit(1)
	}
}

func runReduce(dir string, expectedFiles int, out string) {
	if dir == "" || out == "" || expectedFiles <= 0 {
		fmt.Fprintln(os.Stderr, "mapreduce: -dir, -expect-files and -out are required for reduce")
		os.Exit(2)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mapreduce: read the shard directory: ", err)
		os.Exit(2)
	}
	var files []string
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".json" {
			files = append(files, filepath.Join(dir, entry.Name()))
		}
	}
	if len(files) != expectedFiles {
		fmt.Fprintf(os.Stderr, "mapreduce: found %d shard files, want %d\n", len(files), expectedFiles)
		os.Exit(1)
	}
	var total, terms int64
	for _, file := range files {
		raw, readErr := os.ReadFile(file)
		if readErr != nil {
			fmt.Fprintln(os.Stderr, "mapreduce: read the shard: ", readErr)
			os.Exit(2)
		}
		var record shard
		if decodeErr := json.Unmarshal(raw, &record); decodeErr != nil {
			fmt.Fprintln(os.Stderr, "mapreduce: decode the shard: ", decodeErr)
			os.Exit(2)
		}
		total += record.Sum
		terms += record.Count
	}
	body := fmt.Sprintf("total=%d\nshards=%d\nterms=%d\n", total, len(files), terms)
	writeFile(out, []byte(body))
}

func writeFile(path string, body []byte) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "mapreduce: create the output directory: ", err)
		os.Exit(2)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "mapreduce: write the output: ", err)
		os.Exit(2)
	}
}
