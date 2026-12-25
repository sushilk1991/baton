package runner

import (
	"os"
	"os/exec"
	"testing"
	"time"
	"unsafe"
)

func TestTaskInfoABI(t *testing.T) {
	if size := unsafe.Sizeof(taskInfo{}); size != 96 {
		t.Fatalf("proc_taskinfo is 96 bytes, got %d", size)
	}
}

// The walk must count grandchildren: builds hold their memory in them.
func TestTreeRSSCountsDescendants(t *testing.T) {
	// sh stays the parent of a second sh, which stays the parent of sleep.
	command := exec.Command("/bin/sh", "-c", `/bin/sh -c "sleep 30; :"; :`)
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	root := command.Process.Pid
	defer func() {
		children, _ := childPIDs(root)
		for _, child := range children {
			grandchildren, _ := childPIDs(child)
			for _, pid := range append(grandchildren, child) {
				if process, err := os.FindProcess(pid); err == nil {
					_ = process.Kill()
				}
			}
		}
		_ = command.Process.Kill()
		_ = command.Wait()
	}()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		children, err := childPIDs(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(children) == 1 {
			grandchildren, err := childPIDs(children[0])
			if err != nil {
				t.Fatal(err)
			}
			if len(grandchildren) == 1 {
				var want uint64
				for _, pid := range []int{root, children[0], grandchildren[0]} {
					rss, err := residentBytes(pid)
					if err != nil || rss == 0 {
						t.Fatalf("resident bytes of %d: %d, %v", pid, rss, err)
					}
					want += rss
				}
				got, err := treeRSS(root)
				if err != nil {
					t.Fatal(err)
				}
				if got < want*9/10 || got > want*11/10 {
					t.Fatalf("tree RSS %d, want about %d", got, want)
				}
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("process tree did not appear")
}

func TestTreeRSSOfExitedProcessIsZero(t *testing.T) {
	command := exec.Command("/usr/bin/true")
	if err := command.Run(); err != nil {
		t.Fatal(err)
	}
	if got, err := treeRSS(command.Process.Pid); got != 0 || err != nil {
		t.Fatalf("exited tree RSS %d, %v", got, err)
	}
}
