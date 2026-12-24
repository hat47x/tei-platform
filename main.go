// Command probe asks what a started child looks like while /proc/<pid>/exe still
// names the parent, and how long that lasts. Synthetic; it touches no product code.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

func image(pid int) string {
	s, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/exe")
	if err != nil {
		return "error"
	}
	return s
}

func fds(pid int) string {
	dir := "/proc/" + strconv.Itoa(pid) + "/fd"
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err.Error()
	}
	pipes := 0
	for _, entry := range entries {
		if target, _ := os.Readlink(dir + "/" + entry.Name()); strings.HasPrefix(target, "pipe:") {
			pipes++
		}
	}
	return fmt.Sprintf("open=%d pipes=%d", len(entries), pipes)
}

func main() {
	self, _ := os.Readlink("/proc/self/exe")
	child := os.Args[1]
	for _, workers := range []int{1, 2, 4, 8} {
		var mu sync.Mutex
		var wg sync.WaitGroup
		starts, shown, failed := 0, 0, 0
		ended := map[string]int{}
		var lasted []time.Duration
		end := time.Now().Add(20 * time.Second)
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for time.Now().Before(end) {
					var out, errs strings.Builder
					cmd := exec.Command(child)
					cmd.Stdout, cmd.Stderr = &out, &errs
					if err := cmd.Start(); err != nil {
						mu.Lock()
						failed++
						mu.Unlock()
						continue
					}
					began := time.Now()
					pid := cmd.Process.Pid
					seen := image(pid)
					parent := seen == self
					open := ""
					if parent {
						open = fds(pid)
						for seen == self && time.Since(began) < time.Second {
							seen = image(pid)
						}
					}
					took := time.Since(began)
					mu.Lock()
					starts++
					if parent {
						lasted = append(lasted, took)
						kind := "child"
						if seen != child {
							kind = seen
						}
						ended[kind]++
						if shown++; shown <= 6 {
							fmt.Printf("  parent image: child %s, then %s after %v\n", open, kind, took)
						}
					}
					mu.Unlock()
					_ = cmd.Wait()
				}
			}()
		}
		wg.Wait()
		sort.Slice(lasted, func(i, j int) bool { return lasted[i] < lasted[j] })
		fmt.Printf("RESULT workers=%d starts=%d startErrors=%d parent=%d then=%v", workers, starts, failed, len(lasted), ended)
		if n := len(lasted); n > 0 {
			fmt.Printf(" median=%v max=%v", lasted[n/2], lasted[n-1])
		}
		fmt.Println()
	}
}
