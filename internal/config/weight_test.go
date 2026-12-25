package config

import (
	"strings"
	"testing"
)

func TestAutoWeight(t *testing.T) {
	const uuid = "id=4465C260-B27C-4E1F-9378-1E8A5ED74FE8"
	for _, test := range []struct {
		command string
		limit   int
		want    int
	}{
		{"go build ./...", 4, 1},
		{"xcodebuild build -destination " + uuid, 4, 1},
		{"xcodebuild build-for-testing -destination " + uuid, 4, 1},
		{"xcodebuild test -destination platform=macOS", 4, 1},
		{"xcodebuild test -destination id=00008140-001A2B3C4D5E6F70", 4, 1},
		{"xcodebuild test -showdestinations -destination " + uuid, 4, 1},
		{"grep xcodebuild test -destination " + uuid, 4, 1},
		{"xcodebuild test -destination " + uuid, 4, 2},
		{"env A=1 nice xcodebuild test-without-building -destination platform=iOS\u00a0Simulator,name=X", 4, 2},
		{"xcodebuild test -destination " + uuid + " -destination platform=iOS\u00a0Simulator,name=X", 8, 4},
		{"xcodebuild test -destination " + uuid + " -parallel-testing-enabled YES -parallel-testing-worker-count 3", 8, 6},
		{"xcodebuild test -destination " + uuid + " -maximum-parallel-testing-workers 5", 4, 4},
		{"xcodebuild test -destination " + uuid + " -parallel-testing-enabled NO -parallel-testing-worker-count 5", 4, 2},
		{"pnpm exec xcodebuild test -destination " + uuid, 4, 2},
		{"uv run -- nice xcodebuild test -destination " + uuid, 4, 2},
		{"npm run build xcodebuild test -destination " + uuid, 4, 1},
		// Option values are names, not actions.
		{"xcodebuild build-for-testing -scheme test -configuration test -destination " + uuid, 4, 1},
		{"xcodebuild -scheme test test -destination " + uuid, 4, 2},
		// The exact worker count beats the maximum in either order.
		{"xcodebuild test -destination " + uuid + " -parallel-testing-worker-count 1 -maximum-parallel-testing-workers 5", 4, 2},
		{"xcodebuild test -destination " + uuid + " -maximum-parallel-testing-workers 5 -parallel-testing-worker-count 1", 4, 2},
		// The platform decides; a phone may be named after a simulator.
		{"xcodebuild test -destination platform=iOS,name=Simulator", 4, 1},
		{"xcodebuild test -destination platform=macOS," + uuid, 4, 1},
		{"xcodebuild test -destination OS=27.3," + uuid, 4, 2},
		// A one-slot lane still admits the run.
		{"xcodebuild test -destination " + uuid, 1, 1},
		{"xcodebuild test -destination", 4, 1},
	} {
		if got := AutoWeight(strings.Split(test.command, " "), test.limit); got != test.want {
			t.Errorf("AutoWeight(%q, %d) = %d, want %d", test.command, test.limit, got, test.want)
		}
	}
}
