# Changelog

## v0.1.3 (2026-12-25)

### Added

- `xcodebuild` tests on a simulator now take two lane slots per simulator
  (destinations or parallel workers, whichever is more), up to the lane's
  `max_weight`.
  Four test runs started together in a four-slot lane now run two at a
  time. An explicit `--weight` still wins.
- `baton hold` accepts `--weight N`. The Claude hook uses it for simulator
  tests and adds up those a command starts with `&`.

### Fixed

- The Claude hook wraps a command that uses `&` in `{ ...; }`, so all of
  it waits for the hold. Before, a later part could queue behind the hold
  while the hold waited for the shell to exit.
- A run whose memory samples failed no longer lowers the learned memory
  budget, since it may have missed its peak.
- On macOS, headless Chrome no longer leaves a copy of its app bundle
  behind on each launch.

### Changed

- On macOS, memory sampling reads the kernel directly instead of starting
  `ps` each time. A 10-second job used about 0.2 s of CPU for sampling
  instead of about 3 s. Trees with another user's processes still use `ps`.

## v0.1.2 (2026-11-13)

### Fixed

- Executable names use the same normalization through wrappers,
  dispatchers, and read-only checks. Backslash paths and `.exe` names
  retain their build/install lanes; read-only queries and `BATON=off`
  assignments keep their bypass behavior. Custom matchers still see the
  original argv.

### Changed

- Process-tree RSS sampling indexes process IDs once instead of scanning
  the process list for each descendant, reducing work for large trees.
- Reap and shim matching reuse the regexes compiled during config loading.
- The MCP handshake uses one explicit phase while preserving message
  ordering and error behavior.

## v0.1.1 (2026-10-29)

### Fixed

- `max_wait` counts only time blocked by memory. Waiting for a busy slot
  no longer spends it, and memory is checked again when the slot frees.
  A slow probe no longer stretches the wait past `max_wait`.
- Built-in lane matchers see executables and dispatcher operations,
  never arguments: `grep -r llama notes` no longer queues in the ml lane.
  Matchers you write still see the full argv. `baton run`, shims, MCP
  `explain_lane`, and the Claude hook share these rules.
- Tools started through `nohup`, `caffeinate`, `timeout`, `xvfb-run`,
  `cross-env`, `stdbuf`, `ionice`, `arch`, `exec`, `bunx`, scoped
  packages such as `npx @playwright/test`, `yarn run`, `yarn`/`pnpm`/`bun`
  package binaries, `yarn workspaces foreach`, `uv run`, `uvx`,
  `pipx run`, `poetry run`, `conda run`, or `python -m` get their tool's
  lane, also after global or npm config options (`uv --directory . run`,
  `npx --cache DIR`) and through nested wrappers (`uv run nice whisper`).
- A command that runs baton, even through a launcher or under a renamed
  or aliased binary, takes no outer lane, so an inner `baton run` keeps
  its own lane's slots.
- A config that fails to load no longer breaks shimmed tools or
  hook-held commands; they warn and run unqueued.

### Changed

- `baton version` and `--version` print the installed release.
- Plain `status` and `history` use binary units, repo names, and local
  time. Wait notices say whether a job waits for a slot or for memory.
- Cache hits print the restored output instead of finishing silently.
- Shimmed commands that match no lane exec the real tool directly;
  a shimmed `go version` takes about 15 ms instead of 45-57 ms.
- The Claude hook entry follows `settings.json` indentation.
- `run`, `status`, `history`, and `hold` print baton usage text, with an
  example for `run`; a bad flag is reported once. `init` says update or
  restore for existing files. `cache` and `shim` accept `list` and `ls`.

## v0.1.0 (2026-10-29)

### Scheduling and observation

- Weighted, crash-released lane locks; priority/FIFO tickets with aging.
- Memory pressure admission on macOS/Linux and best-effort Windows,
  hysteresis, memory-wait timeout, and learned process-tree RSS.
- Foreground execution, Unix process-group signals, exit-code passthrough,
  live status, and rotated JSONL history.

### Integration and maintenance

- Hardware-derived TOML policy, XDG paths, command shims, and bypass rules.
- Orphan discovery/termination and rooted intermediate-file collection.
- Single-file output cache with restoration and size-based eviction.
- Shared headless-browser supervisor with CDP connection counting.
- Reversible agent setup, optional Claude Bash hooks, and read-only MCP.

### Documentation and validation

- Source installation, quick start, recipes, generated defaults, and a VHS
  demo tape; contribution, conduct, and security-reporting guidance.
- Hosted CI on Linux (amd64, arm64), macOS 26, and Windows core tests,
  plus five cgo-free cross-build targets. The Claude Code hook is
  macOS/Linux only. Stress benchmarks and the recorded demo remain
  pending.
