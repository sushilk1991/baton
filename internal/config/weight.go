package config

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	// simulatorWeight is the build slots one booted simulator takes. Each runs
	// its own iOS userland (about 250 processes and several GB), so it costs
	// far more than the compile the build lane's slots are sized for.
	simulatorWeight = 2
	// xcodebuildOptions take the next word as their value (xcodebuild -help),
	// so -scheme test is a name and not the test action.
	xcodebuildOptions = "-project -target -workspace -scheme -configuration -xcconfig -arch -sdk -toolchain -destination -destination-timeout -jobs " +
		"-enableAddressSanitizer -enableThreadSanitizer -enableUndefinedBehaviorSanitizer -enableCodeCoverage -enablePerformanceTestsDiagnostics " +
		"-resultBundlePath -resultStreamPath -resultBundleVersion -clonedSourcePackagesDirPath -derivedDataPath -packageCachePath -defaultPackageRegistryURL " +
		"-archivePath -exportPath -exportOptionsPlist -xctestrun -testPlan -testProductsPath -testLanguage -testRegion -test-iterations " +
		"-test-timeouts-enabled -default-test-execution-time-allowance -maximum-test-execution-time-allowance -test-repetition-relaunch-enabled " +
		"-collect-test-diagnostics -only-testing -skip-testing -only-test-configuration -skip-test-configuration -test-enumeration-style " +
		"-test-enumeration-format -test-enumeration-output-path -maximum-concurrent-test-device-destinations " +
		"-maximum-concurrent-test-simulator-destinations -parallel-testing-enabled -parallel-testing-worker-count -maximum-parallel-testing-workers " +
		"-enableCodesizeProfile -codesizeProfileOutputDir -defaultLanguage -packageAuthorizationProvider -packageDependencySCMToRegistryTransformation " +
		"-packageFingerprintPolicy -packageSigningEntityPolicy -authenticationKeyPath -authenticationKeyID -authenticationKeyIssuerID"
)

// simulatorID is a UUID. Phones have shorter IDs.
var simulatorID = regexp.MustCompile(`(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// AutoWeight returns the slots a command needs when --weight is omitted.
// Only xcodebuild tests on simulators need more than one:
//
//	(destinations or parallel workers, whichever is more) * simulatorWeight
//
// The result never exceeds limit, the lane's max_weight, so a large run
// waits for that many slots instead of failing.
func AutoWeight(args []string, limit int) int {
	// The head names the tool that runs, also behind a launcher such as
	// pnpm exec, and is empty for read-only commands.
	words := unwrapCommand(args)
	start := slices.IndexFunc(words, isXcodebuild)
	if start < 0 || !slices.Contains(commandHead(words), "xcodebuild") {
		return 1
	}
	words = words[start:]
	testing, parallel := false, true
	simulators, exact, most := 0, 0, 0
	for index := 1; index < len(words); index++ {
		option, value := words[index], ""
		if listed(xcodebuildOptions, option) && index+1 < len(words) {
			index++
			value = words[index]
		}
		switch option {
		case "test", "test-without-building":
			testing = true
		case "-destination":
			if simulatorDestination(value) {
				simulators++
			}
		case "-parallel-testing-enabled":
			parallel = !strings.EqualFold(value, "NO")
		case "-parallel-testing-worker-count":
			exact = workerCount(value, limit)
		case "-maximum-parallel-testing-workers":
			most = workerCount(value, limit)
		}
	}
	if !testing || simulators == 0 {
		return 1
	}
	// xcodebuild lets the exact count override the maximum.
	workers := exact
	if workers == 0 {
		workers = most
	}
	if parallel {
		simulators = max(simulators, workers)
	}
	return max(1, min(simulators*simulatorWeight, limit))
}

func isXcodebuild(word string) bool { return programName(word) == "xcodebuild" }

// workerCount caps at limit so the later multiplication cannot overflow.
func workerCount(value string, limit int) int {
	count, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return max(0, min(count, limit))
}

// simulatorDestination reads "platform=iOS Simulator,name=X". Without a
// platform, as in "id=UUID", the kind of ID tells simulators from phones.
func simulatorDestination(destination string) bool {
	platform, id := "", ""
	for _, field := range strings.Split(destination, ",") {
		key, value, _ := strings.Cut(field, "=")
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "platform":
			platform = strings.ToLower(value)
		case "id":
			id = strings.TrimSpace(value)
		}
	}
	if platform != "" {
		return strings.Contains(platform, "simulator")
	}
	return simulatorID.MatchString(id)
}
