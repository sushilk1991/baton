package runner

import (
	"errors"
	"syscall"
	"unsafe"
)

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

// treeRSS walks root -> children -> grandchildren through the kernel. It
// starts no process: `ps` cost a fork and a full process table per sample,
// and timed out exactly when the machine was busiest.
func treeRSS(root int) (uint64, error) {
	rss, err := residentBytes(root)
	if err != nil {
		return 0, err
	}
	rows := []processRow{{pid: root, rss: rss}}
	seen := map[int]bool{root: true}
	for index := 0; index < len(rows); index++ {
		parent := rows[index].pid
		children, err := childPIDs(parent)
		if err != nil {
			return 0, err
		}
		for _, pid := range children {
			if seen[pid] {
				continue // A reused PID can appear under two parents in one walk.
			}
			seen[pid] = true
			// A child that exited, or another user's (sudo), counts as zero;
			// its own children are still walked.
			rss, _ := residentBytes(pid)
			rows = append(rows, processRow{pid: pid, parent: parent, rss: rss})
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
