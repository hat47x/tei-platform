// Command probe counts how often /proc/<pid>/exe still names the parent right
// after exec.Cmd.Start returned. Synthetic; it touches no product code.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func read(pid int, name string) string {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/" + name)
	if err != nil {
		return err.Error()
	}
	return strings.TrimSpace(strings.ReplaceAll(string(b), "\x00", " "))
}

func image(pid int) string {
	s, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/exe")
	if err != nil {
		return "error: " + err.Error()
	}
	return s
}

func main() {
	self, _ := os.Readlink("/proc/self/exe")
	child := os.Args[1]
	seconds, _ := strconv.Atoi(os.Args[2])
	for _, load := range []int{0, 2 * runtime.NumCPU()} {
		for _, workers := range []int{1, 4} {
			stop := make(chan struct{})
			for i := 0; i < load; i++ {
				go func() {
					for {
						select {
						case <-stop:
							return
						default:
						}
					}
				}()
			}
			var starts, parent, unread atomic.Int64
			var wg sync.WaitGroup
			end := time.Now().Add(time.Duration(seconds) * time.Second)
			for w := 0; w < workers; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for time.Now().Before(end) {
						var out, errs strings.Builder
						cmd := exec.Command(child)
						cmd.Stdout, cmd.Stderr = &out, &errs
						if err := cmd.Start(); err != nil {
							fmt.Println("start:", err)
							continue
						}
						pid := cmd.Process.Pid
						first := image(pid)
						if first == self {
							stat, cmdline := read(pid, "stat"), read(pid, "cmdline")
							again := []string{image(pid)}
							for i := 0; i < 4; i++ {
								time.Sleep(200 * time.Microsecond)
								again = append(again, image(pid))
							}
							if parent.Add(1) <= 5 {
								fmt.Printf("PARENT IMAGE pid=%d stat=%q cmdline=%q again=%q\n", pid, stat, cmdline, again)
							}
						} else if strings.HasPrefix(first, "error") {
							unread.Add(1)
						}
						starts.Add(1)
						_ = cmd.Wait()
					}
				}()
			}
			wg.Wait()
			close(stop)
			fmt.Printf("load=%d workers=%d starts=%d parent=%d unread=%d\n", load, workers, starts.Load(), parent.Load(), unread.Load())
		}
	}
}
