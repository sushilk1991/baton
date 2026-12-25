package config

import (
	"regexp"
	"strconv"
	"strings"
)

// simulatorWeight is the build slots one booted simulator takes. Each runs
// its own iOS userland (about 250 processes and several GB), so it costs
// far more than the compile the build lane's slots are sized for.
const simulatorWeight = 2

// simulatorTarget matches a destination naming a simulator, or a bare
// simulator UUID. Phones have shorter IDs and need no slot of their own.
var simulatorTarget = regexp.MustCompile(`(?i)simulator|^id=[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// AutoWeight returns the slots a command needs when --weight is omitted.
// Only xcodebuild tests on simulators need more than one:
//
//	(destinations or parallel workers, whichever is more) * simulatorWeight
//
// The result never exceeds limit, so a large run waits for the whole lane
// instead of failing.
func AutoWeight(args []string, limit int) int {
	words := unwrapCommand(args)
	if len(words) == 0 || programName(words[0]) != "xcodebuild" || readOnlyCommand(words) {
		return 1
	}
	testing, parallel := false, true
	simulators, workers := 0, 1
	for index, word := range words[1:] {
		value := ""
		if index+2 < len(words) {
			value = words[index+2]
		}
		switch word {
		case "test", "test-without-building":
			testing = true
		case "-destination":
			if simulatorTarget.MatchString(value) {
				simulators++
			}
		case "-parallel-testing-enabled":
			parallel = !strings.EqualFold(value, "NO")
		case "-parallel-testing-worker-count", "-maximum-parallel-testing-workers":
			if count, err := strconv.Atoi(value); err == nil && count > workers {
				workers = min(count, limit)
			}
		}
	}
	if !testing || simulators == 0 {
		return 1
	}
	if parallel {
		simulators = max(simulators, workers)
	}
	return max(1, min(simulators*simulatorWeight, limit))
}
