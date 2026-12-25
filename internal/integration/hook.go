package integration

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"

	"github.com/sushilk1991/baton/internal/config"
)

const (
	hookLimit = 1 << 20
)

// holdSupported is false on Windows, where baton hold always exits 1. The
// hook then leaves commands alone, and init refuses to install it.
var holdSupported = runtime.GOOS != "windows"

func hook(in io.Reader, out, diagnostics io.Writer, policy hookPolicy) int {
	if os.Getenv("BATON") == batonDisabled {
		return 0
	}
	if err := rewriteHook(in, out, policy); err != nil {
		var blocked blockedCommand
		if errors.As(err, &blocked) {
			fmt.Fprintln(diagnostics, "baton: use this queued command:\n"+string(blocked))
			return exitUsage
		}
		fmt.Fprintln(diagnostics, "baton hook:", err)
		return exitFailure
	}
	return 0
}

type blockedCommand string

// Error carries the exact command for the exit-2 hook fallback.
func (command blockedCommand) Error() string { return string(command) }

func rewriteHook(in io.Reader, out io.Writer, policy hookPolicy) error {
	data, err := io.ReadAll(io.LimitReader(in, hookLimit+1))
	if err != nil {
		return err
	}
	if len(data) > hookLimit {
		return errors.New("input exceeds 1 MiB")
	}
	var request struct {
		Event string                     `json:"hook_event_name"`
		Tool  string                     `json:"tool_name"`
		Input map[string]json.RawMessage `json:"tool_input"`
	}
	if err := json.Unmarshal(data, &request); err != nil {
		return err
	}
	if request.Event != "PreToolUse" || request.Tool != "Bash" {
		return nil
	}
	if !holdSupported {
		return nil
	}
	var command string
	if err := json.Unmarshal(request.Input["command"], &command); err != nil {
		return err
	}
	settings, err := config.Load()
	if err != nil {
		return err
	}
	// Only executable heads reach matchers; arguments such as grep ffmpeg do not.
	// segments -> unwrap -> executable/verb -> first lane -> whole shell job
	lane, weight, concurrent := hookLane(command, settings)
	if lane == "" {
		return nil
	}
	binary, err := invokedBinary()
	if err != nil {
		return err
	}
	// Keep shell syntax at top level for Claude's shell and permission checks.
	// shell -> hold (waits for capacity) -> original (same shell snapshot)
	hold := shellQuote(binary) + " hold --lane " + shellQuote(lane)
	if weight > 1 {
		hold += " --weight " + strconv.Itoa(weight)
	}
	body := command
	if concurrent {
		// In hold && a & b, the shell backgrounds the hold with a, and b can
		// then queue behind the hold while the hold waits for the shell.
		body = "{ " + command + "\n}"
	}
	wrapped := hold + " --pid $$ && " + body
	if policy == withClaudeBlock {
		return blockedCommand(wrapped)
	}
	request.Input["command"], err = json.Marshal(wrapped)
	if err != nil {
		return err
	}
	// updatedInput alone retains Claude's normal permission evaluation. Never
	// emit "allow": queueing must not grant permission to execute a command.
	return json.NewEncoder(out).Encode(map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "PreToolUse", "updatedInput": request.Input}})
}

// hookLane returns the first matching lane and the slots its segments need:
// one hold covers the whole command, and shims inside it reuse that hold.
// Simulator tests in the background add up; in sequence the largest counts.
func hookLane(command string, settings *config.Config) (first string, weight int, concurrent bool) {
	// Recognize our exact prefix on repeated PreToolUse evaluation. The
	// original remains separate shell syntax; no permission is granted here.
	segments, concurrent := shellSegments(command)
	if len(segments) > 0 && holdPrefix(segments[0]) {
		return "", 0, false
	}
	// An explicit reservation protects its segment, not later bare commands.
	// AutoLane skips baton by name; the invoked binary, even renamed
	// (/opt/tools/baton-dev), is skipped here by its own basename.
	binary, _ := invokedBinary()
	weight = 1
	total := 0
	for _, segment := range segments {
		if executable := config.Executable(segment); binary != "" && executable != "" && filepath.Base(executable) == filepath.Base(binary) {
			continue
		}
		lane := settings.AutoLane(segment)
		if first == "" {
			first = lane
		}
		if lane == "" || lane != first {
			continue
		}
		limit := settings.Lane(lane).MaxWeight
		slots := config.AutoWeight(segment, limit)
		if concurrent && slots > 1 {
			total += slots
		}
		weight = min(max(weight, slots, total), limit)
	}
	return first, weight, concurrent
}

// holdPrefix matches BINARY hold --lane L [--weight N] --pid $$.
func holdPrefix(words []string) bool {
	if len(words) == 8 && words[4] == "--weight" {
		words = slices.Concat(words[:4], words[6:])
	}
	if len(words) != 6 || words[1] != "hold" || words[2] != "--lane" || words[4] != "--pid" || words[5] != "$$" {
		return false
	}
	binary, _ := invokedBinary()
	return words[0] == binary || filepath.Base(words[0]) == "baton"
}
