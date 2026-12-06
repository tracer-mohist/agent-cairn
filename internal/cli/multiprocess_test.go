package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/cli"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

func TestMultiProcessCreateSameID(t *testing.T) {
	dir := t.TempDir()
	if code := cli.Main([]string{"--json", "init", dir}); code != schema.ExitOK {
		t.Fatalf("init=%d", code)
	}
	bin := buildTestBinary(t)
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := exec.Command(bin, "--json", "--root", dir, "task", "create", "RACE-ID")
			err := cmd.Run()
			if err == nil {
				codes <- 0
				return
			}
			if ee, ok := err.(*exec.ExitError); ok {
				codes <- ee.ExitCode()
				return
			}
			codes <- -1
		}()
	}
	wg.Wait()
	close(codes)
	var ok, conflict, other int
	for c := range codes {
		switch c {
		case 0:
			ok++
		case schema.ExitConflict:
			conflict++
		default:
			other++
		}
	}
	if ok != 1 || conflict != 1 || other != 0 {
		t.Fatalf("ok=%d conflict=%d other=%d", ok, conflict, other)
	}
	if _, err := os.Stat(filepath.Join(dir, "work", "RACE-ID", "task.toml")); err != nil {
		t.Fatal(err)
	}
}
