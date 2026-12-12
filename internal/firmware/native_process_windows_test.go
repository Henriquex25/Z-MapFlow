package firmware

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestNativeWindowsJobHelper(t *testing.T) {
	switch os.Getenv("ZMAPFLOW_NATIVE_JOB_HELPER") {
	case "parent":
		child := exec.Command(os.Args[0], "-test.run=^TestNativeWindowsJobHelper$")
		child.Env = append(os.Environ(), "ZMAPFLOW_NATIVE_JOB_HELPER=child")
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			os.Exit(2)
		}
		fmt.Printf("child:%d\n", child.Process.Pid)
		time.Sleep(time.Hour)
	case "child":
		time.Sleep(time.Hour)
	}
}

func TestNativeWindowsJobCancellationKillsDescendants(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestNativeWindowsJobHelper$")
	cmd.Env = append(os.Environ(), "ZMAPFLOW_NATIVE_JOB_HELPER=parent")
	cmd.WaitDelay = 5 * time.Second
	started := make(chan int, 1)
	done := make(chan error, 1)
	go func() {
		done <- nativeStream(cmd, func(line string) {
			if strings.HasPrefix(line, "child:") {
				pid, _ := strconv.Atoi(strings.TrimPrefix(line, "child:"))
				started <- pid
			}
		})
	}()
	var pid int
	select {
	case pid = <-started:
	case err := <-done:
		t.Fatalf("helper exited before creating its child: %v", err)
	case <-time.After(15 * time.Second):
		t.Fatal("job helper did not start")
	}
	child, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(child)
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("native job cancellation did not finish")
	}
	result, err := windows.WaitForSingleObject(child, 5000)
	if err != nil || result != windows.WAIT_OBJECT_0 {
		t.Fatalf("compiler descendant survived cancellation: result=%d error=%v", result, err)
	}
}
