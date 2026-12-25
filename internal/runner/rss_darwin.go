package runner

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const rssKiB = 1024

const (
	procListPIDs    = 1 // PROC_INFO_CALL_LISTPIDS
	procPIDInfo     = 2 // PROC_INFO_CALL_PIDINFO
	procByParent    = 6 // PROC_PPID_ONLY
	procPIDTaskInfo = 4 // PROC_PIDTASKINFO
	pidBytes        = unsafe.Sizeof(int32(0))
	childBatch      = 64
)

// taskInfo follows XNU proc_taskinfo's fixed-width ABI on amd64 and arm64.
type taskInfo struct {
	virtual, resident                            uint64
	userTotal, systemTotal, userLive, systemLive uint64
	policy, faults, pageins, cowFaults           int32
	messagesSent, messagesReceived               int32
	machCalls, unixCalls, switches               int32
	threads, running, priority                   int32
}

// treeRSS reads the tree from the kernel, which starts no process: ps costs a
// fork and a full process table per sample, and times out on a busy machine.
// Only setuid ps may read another user's process, so a tree with a sudo child
// still uses it: a partial total would teach admission too small a budget.
func treeRSS(root int) (uint64, error) {
	rss, err := kernelTreeRSS(root)
	if errors.Is(err, syscall.EPERM) {
		return psTreeRSS(root)
	}
	return rss, err
}

// kernelTreeRSS walks root -> children -> grandchildren.
func kernelTreeRSS(root int) (uint64, error) {
	rows := []processRow{{pid: root}}
	seen := map[int]bool{root: true}
	for index := 0; index < len(rows); index++ {
		parent := rows[index].pid
		rss, err := residentBytes(parent)
		if err != nil {
			return 0, err
		}
		rows[index].rss = rss
		children, err := childPIDs(parent)
		if err != nil {
			return 0, err
		}
		for _, pid := range children {
			if !seen[pid] { // A reused PID can appear under two parents in one walk.
				seen[pid] = true
				rows = append(rows, processRow{pid: pid, parent: parent})
			}
		}
	}
	return sumTree(rows, root), nil
}

func residentBytes(pid int) (uint64, error) {
	var info taskInfo
	size := unsafe.Sizeof(info)
	count, _, errno := syscall.Syscall6(syscall.SYS_PROC_INFO, procPIDInfo, uintptr(pid), procPIDTaskInfo, 0, uintptr(unsafe.Pointer(&info)), size)
	if errno == syscall.ESRCH {
		return 0, nil // Exited between two samples: nothing is resident.
	}
	if errno != 0 {
		return 0, errno
	}
	if count != size {
		return 0, errors.New("short proc_taskinfo")
	}
	return info.resident, nil
}

func childPIDs(parent int) ([]int, error) {
	for capacity := childBatch; ; capacity *= 2 {
		buffer := make([]int32, capacity)
		size := uintptr(capacity) * pidBytes
		count, _, errno := syscall.Syscall6(syscall.SYS_PROC_INFO, procListPIDs, procByParent, uintptr(parent), 0, uintptr(unsafe.Pointer(&buffer[0])), size)
		if errno != 0 {
			return nil, errno
		}
		if count >= size {
			continue // A full buffer may be truncated: retry with more room.
		}
		pids := make([]int, 0, count/pidBytes)
		for _, pid := range buffer[:count/pidBytes] {
			if pid > 0 {
				pids = append(pids, int(pid))
			}
		}
		return pids, nil
	}
}

func psTreeRSS(pid int) (uint64, error) {
	// ps exposes all parent/RSS pairs without cgo. Fix locale and deadline;
	// its own process is a child of baton, not of the measured command.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "/bin/ps", "-axo", "pid=,ppid=,rss=")
	command.Env = append(os.Environ(), "LC_ALL=C")
	data, err := command.Output()
	if err != nil {
		return 0, err
	}
	return sumTree(parsePS(string(data)), pid), nil
}

func parsePS(data string) []processRow {
	var rows []processRow
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			continue
		}
		pid, firstErr := strconv.Atoi(fields[0])
		parent, secondErr := strconv.Atoi(fields[1])
		rss, thirdErr := strconv.ParseUint(fields[2], 10, 64)
		if firstErr != nil || secondErr != nil || thirdErr != nil || rss > ^uint64(0)/rssKiB {
			continue
		}
		rows = append(rows, processRow{pid: pid, parent: parent, rss: rss * rssKiB})
	}
	return rows
}
