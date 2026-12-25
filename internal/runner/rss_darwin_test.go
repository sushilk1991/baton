package runner

import (
	"os"
	"os/exec"
	"syscall"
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
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	root := command.Process.Pid
	defer func() {
		// Kill our own group, never PIDs reported by the code under test.
		_ = syscall.Kill(-root, syscall.SIGKILL)
		_ = command.Wait()
	}()

	// A new process shows up before its memory does, so wait for the kernel
	// walk to agree with ps on a tree of three.
	var kernel, ps uint64
	var psErr error
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if treeSize(t, root) != 3 {
			continue
		}
		var kernelErr error
		kernel, kernelErr = kernelTreeRSS(root)
		if kernelErr != nil {
			t.Fatal(kernelErr)
		}
		if ps, psErr = psTreeRSS(root); psErr != nil {
			continue // ps can time out on a busy machine.
		}
		alone, err := residentBytes(root)
		if err != nil {
			t.Fatal(err)
		}
		if kernel > alone && kernel >= ps*9/10 && kernel <= ps*11/10 {
			return
		}
	}
	t.Fatalf("tree RSS: kernel %d, ps %d, %v", kernel, ps, psErr)
}

func treeSize(t *testing.T, root int) int {
	t.Helper()
	children, err := childPIDs(root)
	if err != nil {
		t.Fatal(err)
	}
	size := 1
	for _, child := range children {
		size += treeSize(t, child)
	}
	return size
}

// launchd belongs to root: only ps can read it, and its size must not be lost.
func TestTreeRSSReadsOtherUsers(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read every process")
	}
	if _, err := residentBytes(1); err != syscall.EPERM {
		t.Fatalf("launchd RSS error %v, want EPERM", err)
	}
	var got uint64
	var err error
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if got, err = treeRSS(1); err == nil && got > 0 {
			return
		}
	}
	t.Fatalf("tree of another user: %d, %v", got, err)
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

func TestParsePS(t *testing.T) {
	rows := parsePS(" 12 1 100\n13 12 200\n14 1 9000\nbad row\n15 12 -1\n16 12 18446744073709551615\n")
	if got := sumTree(rows, 12); got != 300*rssKiB {
		t.Fatalf("parsed tree RSS %d, want %d", got, 300*rssKiB)
	}
}
