package engine

import (
	"io"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestGuestLifetime(t *testing.T) {
	if os.Getenv("MUSICDL_JOB_TEST_CHILD") == "1" {
		os.Stdout.Write([]byte("ready"))
		time.Sleep(15 * time.Second)
		os.Exit(42)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestGuestLifetime$")
	cmd.Env = append(os.Environ(), "MUSICDL_JOB_TEST_CHILD=1")
	quiet(cmd)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	release, err := ownGuest(cmd)
	if err != nil {
		t.Fatal(err)
	}
	var buf [5]byte
	if _, err := io.ReadFull(pipe, buf[:]); err != nil || string(buf[:]) != "ready" {
		release()
		cmd.Wait()
		t.Fatal("test guest failed to start")
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	release()
	select {
	case err := <-exited:
		if cmd.ProcessState.ExitCode() == 42 {
			t.Fatal("unexpected natural exit", err)
		}
	case <-time.After(4 * time.Second):
		cmd.Process.Kill()
		<-exited
		t.Fatal("service left running after job closed")
	}
}
