// Package grpc_test records real plaintext gRPC traffic with the sweet binary
// and replays it. It is a module of its own so that SweetEngine does not depend
// on gRPC. Capture needs the same privileges as --input-raw.
package grpc_test

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/peer"
)

// server records the requests received on each connection.
type server struct {
	address string
	mu      sync.Mutex
	calls   map[string][]string
	total   int
}

func start(t *testing.T) *server {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &server{address: l.Addr().String(), calls: map[string][]string{}}
	g := grpc.NewServer(grpc.UnaryInterceptor(func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		p, _ := peer.FromContext(ctx)
		s.mu.Lock()
		s.calls[p.Addr.String()] = append(s.calls[p.Addr.String()], req.(*healthpb.HealthCheckRequest).Service)
		s.total++
		s.mu.Unlock()
		return next(ctx, req)
	}))
	healthpb.RegisterHealthServer(g, health.NewServer())
	go g.Serve(l)
	t.Cleanup(g.Stop)
	return s
}

// connections lists the calls of each connection, sorted.
func (s *server) connections(t *testing.T, name string, calls int) []string {
	t.Helper()
	for begin := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		s.mu.Lock()
		total := s.total
		var all []string
		for _, c := range s.calls {
			all = append(all, strings.Join(c, " "))
		}
		s.mu.Unlock()
		if total >= calls {
			sort.Strings(all)
			return all
		}
		if time.Since(begin) > 15*time.Second {
			t.Fatalf("%s server received %d of %d calls", name, total, calls)
		}
	}
}

// buffer collects the binary's output, which is read while it runs.
type buffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *buffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// run starts the binary, waits until it prints ready, and returns a function
// that stops it.
func run(t *testing.T, ready, binary string, args ...string) func() {
	t.Helper()
	var output buffer
	cmd := exec.Command(binary, args...)
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	stop := func() {
		once.Do(func() {
			cmd.Process.Signal(os.Interrupt)
			cmd.Wait()
			if t.Failed() {
				t.Log(output.String())
			}
		})
	}
	t.Cleanup(stop)
	for begin := time.Now(); !strings.Contains(output.String(), ready); time.Sleep(10 * time.Millisecond) {
		if time.Since(begin) > 10*time.Second {
			t.Fatalf("no %q from sweet: %s", ready, output.String())
		}
	}
	return stop
}

func TestReplayGRPC(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "sweet")
	build := exec.Command("go", "build", "-o", binary, "./cmd/sweet")
	build.Dir = "../.."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}

	origin, live, replayed := start(t), start(t), start(t)
	file := filepath.Join(t.TempDir(), "grpc.sweet")

	stop := run(t, "BPF Filter", binary,
		"--input-raw", origin.address, "--input-raw-protocol", "binary", "--input-raw-track-response",
		"--output-file", file, "--output-file-append",
		"--output-binary", live.address, "--output-binary-wait", "bytes")
	time.Sleep(200 * time.Millisecond) // the filter is logged just before reading starts

	const clients, calls = 3, 5
	var conns []*grpc.ClientConn
	for range clients {
		conn, err := grpc.NewClient(origin.address, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, conn)
	}
	for i := range calls {
		for c, conn := range conns {
			name := fmt.Sprintf("client%d-call%d", c, i)
			if i == calls-1 {
				name += strings.Repeat("x", 1<<20) // far more than a flow control window
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			// An unknown service is answered with NotFound, which is fine.
			healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{Service: name})
			cancel()
			time.Sleep(20 * time.Millisecond)
		}
	}
	for _, conn := range conns {
		conn.Close()
	}

	want := origin.connections(t, "origin", clients*calls)
	compare := func(name string, s *server) {
		t.Helper()
		got := s.connections(t, name, clients*calls)
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("%s: got %d connections of sizes %v", name, len(got), sizes(got))
		}
	}
	compare("live", live)
	time.Sleep(2 * time.Second) // for the file to be flushed
	stop()

	run(t, "", binary, "--input-file", file, "--output-binary", replayed.address, "--output-binary-wait", "bytes")
	compare("file", replayed)
}

func sizes(s []string) (n []int) {
	for _, v := range s {
		n = append(n, len(v))
	}
	return n
}
