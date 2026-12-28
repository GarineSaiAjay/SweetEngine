// Command load measures how much of a live HTTP load sweet captures and
// replays. It runs the server being captured, the replay target and the load
// generator in one process, and sweet beside them:
//
//	go build -o sweet ./cmd/sweet
//	sudo go run ./test/load -sweet ./sweet -rate 5000
//
// Arguments after -- are passed to sweet.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

func serve(count *atomic.Int64, body []byte) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	go http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		w.Write(body)
	}))
	return l.Addr().String()
}

func main() {
	binary := flag.String("sweet", "./sweet", "the sweet binary")
	rate := flag.Int("rate", 1000, "requests a second")
	duration := flag.Duration("duration", 10*time.Second, "how long to send")
	clients := flag.Int("clients", 50, "keep-alive connections")
	sessions := flag.Bool("sessions", false, "replay with --recognize-tcp-sessions")
	flag.Parse()

	var served, replayed atomic.Int64
	body := make([]byte, 1024)
	origin, target := serve(&served, body), serve(&replayed, body)

	args := []string{"--input-raw", origin, "--output-http", "http://" + target}
	if *sessions {
		args = append(args, "--recognize-tcp-sessions")
	}
	args = append(args, flag.Args()...)
	cmd := exec.Command(*binary, args...)
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err := cmd.Start(); err != nil {
		log.Fatal(err)
	}
	time.Sleep(2 * time.Second) // for capture to start

	var sent atomic.Int64
	var wg sync.WaitGroup
	interval := time.Duration(*clients) * time.Second / time.Duration(*rate)
	begin := time.Now()
	for range *clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			client := &http.Client{Transport: &http.Transport{MaxConnsPerHost: 1}}
			for next := begin; time.Since(begin) < *duration; next = next.Add(interval) {
				time.Sleep(time.Until(next))
				resp, err := client.Get("http://" + origin + "/")
				if err != nil {
					log.Fatal(err)
				}
				io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				sent.Add(1)
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(begin)

	// Wait until replay stops making progress.
	for last := int64(-1); last != replayed.Load() && replayed.Load() < sent.Load(); {
		last = replayed.Load()
		time.Sleep(3 * time.Second)
	}
	cmd.Process.Signal(os.Interrupt)
	cmd.Wait()

	usage := cmd.ProcessState.SysUsage().(*syscall.Rusage)
	memory := usage.Maxrss // bytes on macOS, kilobytes on Linux
	if runtime.GOOS == "linux" {
		memory *= 1024
	}
	cpu := cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
	fmt.Printf("sent %d (%.0f/s), replayed %d (%.2f%%), sweet used %.2f cores, %d MB\n",
		sent.Load(), float64(sent.Load())/elapsed.Seconds(), replayed.Load(),
		100*float64(replayed.Load())/float64(sent.Load()), cpu.Seconds()/elapsed.Seconds(), memory>>20)
}
