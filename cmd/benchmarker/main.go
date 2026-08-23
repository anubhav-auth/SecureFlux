package main

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type BenchResult struct {
	Name        string
	Source      string
	Destination string
	NsPerOp     float64
	BytesPerOp  int64
	AllocsPerOp int64
	RowsPerSec  float64
}

func main() {
	fmt.Println("🚀 Starting Synq Benchmark Suite...")

	// 1. Run Benchmarks
	// We run the benchmark/ folder. "-run=^$" ensures we don't run unit tests, only benchmarks.
	cmd := exec.Command("go", "test", "-v", "-bench=.", "-benchmem", "./tests/benchmark/", "-run=^$")
	
	// Create pipes to capture output.
	// AUDIT FIX #27: errors were previously discarded — a failed pipe setup
	// would nil-dereference in the MultiReader below.
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		log.Fatalf("stdout pipe: %v", err)
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		log.Fatalf("stderr pipe: %v", err)
	}
	
	// File to save raw logs (useful for debugging)
	logFile, err := os.Create("benchmark_results.log")
	if err != nil {
		log.Fatal(err)
	}
	defer logFile.Close()

	// Multi-writer: Print to screen AND write to file
	multiWriter := io.MultiWriter(os.Stdout, logFile)

	if err := cmd.Start(); err != nil {
		log.Fatal(err)
	}

	// Capture output in real-time
	scanner := bufio.NewScanner(io.TeeReader(io.MultiReader(stdoutPipe, stderrPipe), multiWriter))
	
	var memResults []BenchResult
	var tputResults []BenchResult

	// Regex Parsers
	// Example: BenchmarkFullMeshMemory/sqlite_to_mongodb-16         	       1	1982883844 ns/op	307030576 B/op	 5305312 allocs/op
	memRegex := regexp.MustCompile(`BenchmarkFullMeshMemory/(\w+)_to_(\w+)-\d+\s+\d+\s+(\d+) ns/op\s+(\d+) B/op\s+(\d+) allocs/op`)
	
	// Example: BenchmarkFullMeshThroughput/mongodb_to_postgres-16   	       1	1171364036 ns/op	    172031 rows/sec	262900744 B/op	 7968233 allocs/op
	tputRegex := regexp.MustCompile(`BenchmarkFullMeshThroughput/(\w+)_to_(\w+)-\d+\s+\d+\s+(\d+) ns/op\s+([0-9.]+) rows/sec\s+(\d+) B/op\s+(\d+) allocs/op`)

	for scanner.Scan() {
		line := scanner.Text()

		// Parse Memory Tests
		if matches := memRegex.FindStringSubmatch(line); len(matches) > 0 {
			ns, _ := strconv.ParseFloat(matches[3], 64)
			bytes, _ := strconv.ParseInt(matches[4], 10, 64)
			allocs, _ := strconv.ParseInt(matches[5], 10, 64)

			memResults = append(memResults, BenchResult{
				Name:        matches[1] + "_to_" + matches[2],
				Source:      casesTitle(matches[1]),
				Destination: casesTitle(matches[2]),
				NsPerOp:     ns,
				BytesPerOp:  bytes,
				AllocsPerOp: allocs,
			})
		}

		// Parse Throughput Tests
		if matches := tputRegex.FindStringSubmatch(line); len(matches) > 0 {
			ns, _ := strconv.ParseFloat(matches[3], 64)
			rps, _ := strconv.ParseFloat(matches[4], 64)
			bytes, _ := strconv.ParseInt(matches[5], 10, 64)
			allocs, _ := strconv.ParseInt(matches[6], 10, 64)

			tputResults = append(tputResults, BenchResult{
				Name:        matches[1] + "_to_" + matches[2],
				Source:      casesTitle(matches[1]),
				Destination: casesTitle(matches[2]),
				NsPerOp:     ns,
				RowsPerSec:  rps,
				BytesPerOp:  bytes,
				AllocsPerOp: allocs,
			})
		}
	}

	// AUDIT FIX #26: report benchmark run failures instead of discarding.
	if err := cmd.Wait(); err != nil {
		fmt.Fprintf(os.Stderr, "\n⚠️  Benchmark suite exited with error: %v (partial results may be incomplete)\n", err)
	}

	fmt.Println("\n📝 Generating BENCHMARKS.md...")
	generateMarkdown(memResults, tputResults)
	fmt.Println("✅ Done! Created BENCHMARKS.md")
}

func generateMarkdown(mem []BenchResult, tput []BenchResult) {
	f, err := os.Create("BENCHMARKS.md")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	w := bufio.NewWriter(f)

	w.WriteString("# Synq Performance Benchmarks\n\n")
	w.WriteString(fmt.Sprintf("> Generated on %s\n\n", strings.Split(time.Now().String(), " ")[0]))

	// --- Memory Table ---
	w.WriteString("## Memory Benchmarks\n\n")
	w.WriteString("Performance metrics for a full migration cycle measuring memory allocation and execution time.\n\n")
	w.WriteString("| Source | Destination | Time/Op | Memory/Op | Allocations/Op | Notes |\n")
	w.WriteString("|--------|-------------|---------|-----------|----------------|-------|\n")

	// Sort Memory results by Time (fastest first)
	sort.Slice(mem, func(i, j int) bool { return mem[i].NsPerOp < mem[j].NsPerOp })
	
	var fastestTime float64
	if len(mem) > 0 {
		fastestTime = mem[0].NsPerOp
	}

	for _, r := range mem {
		timeStr := fmt.Sprintf("%.2fs", r.NsPerOp/1_000_000_000)
		memStr := fmt.Sprintf("%.2f MB", float64(r.BytesPerOp)/1024/1024)
		allocStr := fmt.Sprintf("%s", formatCommas(r.AllocsPerOp))
		
		note := getNote(r, fastestTime, true)
		
		w.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s | %s |\n", 
			r.Source, r.Destination, timeStr, memStr, allocStr, note))
	}

	// --- Throughput Table ---
	w.WriteString("\n## Throughput Benchmarks\n\n")
	w.WriteString("Processing speed measured in rows per second.\n\n")
	w.WriteString("| Source | Destination | Time/Op | Throughput | Memory/Op | Allocations/Op |\n")
	w.WriteString("|--------|-------------|---------|------------|-----------|----------------|\n")

	// Sort Throughput results by Rows/Sec (highest first)
	sort.Slice(tput, func(i, j int) bool { return tput[i].RowsPerSec > tput[j].RowsPerSec })
	
	var fastestRPS float64
	if len(tput) > 0 {
		fastestRPS = tput[0].RowsPerSec
	}

	for _, r := range tput {
		timeStr := fmt.Sprintf("%.2fs", r.NsPerOp/1_000_000_000)
		rpsStr := fmt.Sprintf("%s rows/sec", formatCommas(int64(r.RowsPerSec)))
		memStr := fmt.Sprintf("%.2f MB", float64(r.BytesPerOp)/1024/1024)
		allocStr := fmt.Sprintf("%s", formatCommas(r.AllocsPerOp))
		
		if r.RowsPerSec == fastestRPS {
			rpsStr += " ⚡"
		}

		w.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s | %s |\n", 
			r.Source, r.Destination, timeStr, rpsStr, memStr, allocStr))
	}

	w.Flush()
}

func getNote(r BenchResult, bestTime float64, isMem bool) string {
	if r.NsPerOp == bestTime {
		return "🏆 Fastest"
	}
	if strings.ToLower(r.Destination) == "mongodb" && strings.ToLower(r.Source) != "sqlite" {
		return "NoSQL target"
	}
	if strings.ToLower(r.Source) == "sqlite" {
		if strings.ToLower(r.Destination) == "postgres" {
			return "Lightweight source"
		}
		if r.NsPerOp > bestTime * 2 {
			return "Embedded source"
		}
	}
	if strings.ToLower(r.Destination) == "sqlite" {
		if r.NsPerOp > bestTime * 3 {
			return "SQLite bottleneck"
		}
		return "SQLite write limits"
	}
	if r.BytesPerOp > 350*1024*1024 {
		return "Memory intensive"
	}
	if r.AllocsPerOp > 7_000_000 {
		return "High allocations"
	}
	if strings.ToLower(r.Source) == "postgres" && strings.ToLower(r.Destination) == "mysql" {
		return "Balanced"
	}
	return ""
}

func casesTitle(s string) string {
	if s == "mysql" { return "MySQL" }
	if s == "postgres" { return "Postgres" }
	if s == "sqlite" { return "SQLite" }
	if s == "mongodb" { return "MongoDB" }
	return strings.Title(s)
}

func formatCommas(n int64) string {
	in := strconv.FormatInt(n, 10)
	numOfDigits := len(in)
	if n < 0 {
		numOfDigits-- 
	}
	numOfCommas := (numOfDigits - 1) / 3

	out := make([]byte, len(in)+numOfCommas)
	if n < 0 {
		in, out[0] = in[1:], '-'
	}

	for i, j, k := len(in)-1, len(out)-1, 0; ; i, j = i-1, j-1 {
		out[j] = in[i]
		if i == 0 {
			return string(out)
		}
		if k++; k == 3 {
			j, k = j-1, 0
			out[j] = ','
		}
	}
}