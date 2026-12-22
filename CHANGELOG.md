# Changelog

Each release tag `vX.Y.Z` publishes its `## [X.Y.Z]` section below as the
GitHub release notes, so the section must be committed before the tag. The
release workflow fails without it; a pushed tag stays where it is, since the Go
module proxy may already have cached that version.

## [Unreleased]

## [0.19.1] - 2026-12-22

### Security

- The Pi guard could be bypassed: a call that named its command twice, in different case, was checked under one name while Pi ran the other. Agent Protocol Kit v0.2.1 now reads only the argument name each host uses.

## [0.19.0] - 2026-12-21

### Changed

- **Breaking:** the ledger is now version 4, and ytif no longer loads a version 3 one: the gates fail and name fields such as `skip-push` as unknown until it is migrated. `push: true` or `push: false` on a verification replaces `skip-push`, and `gate.push.default` (`include` or `exclude`) decides for the others.
- **Breaking:** push uses the CI scopes, those of the profile named by `gate.push.ci-profile` or else the common ones, so that both test the same thing. `gate.push.scope` and `scope.push` are gone.
- **Breaking:** ytif needs Go 1.27 or later.
- A push that selects no verification reports that nothing ran and is recorded as skipped, not as passed.
- Agent Protocol Kit reads and answers the hook events of Claude Code, Codex, OpenCode v2 and Pi, and generates the OpenCode v2 and Pi plugins. The OpenCode registration now has a second file, `.opencode/ytif/guard.ts`; commit both. Kilo, OpenCode v1 and Cursor are unchanged.

### Upgrade

1. Raise the pin and run `ytif migrate`. It converts the ledger and its included files, and keeps comments, anchors and explicit push choices. It also reformats them, so review the result with `git diff -w`. Where a verification's push scope would change, it lists it and writes nothing: set the CI scope you want for both, then run it again.
2. Rerun `ytif init` to register the guards with `--host` and to regenerate the plugins. Guards an earlier version registered keep working.

## [0.18.0] - 2026-11-10

### Added

- `git config ytif.jobs N` sets how many processes gates run at once on a machine, below `--jobs` and above the default. `ytif init --jobs N`, or its prompt on a terminal, writes it to the repository's config.

### Changed

- Gates run at most 4 processes at once by default instead of one per CPU. CI keeps this default unless its workflow passes `--jobs`.

### Fixed

- The Claude Code and Codex guard hooks run the pinned tool from the project root (`$CLAUDE_PROJECT_DIR`, the Git top level), so a session that moved into a nested Go module without the tool pin still runs the guard.
- A guard hook that cannot start allows the command with a warning on every host. Go exits 2 when it cannot run the tool, which Claude Code, Codex, and Cursor read as a refusal, so it used to block every shell command, including the one that would recover. The hooks now end in `|| exit 1`.

### Upgrade

Rerun `ytif init` to rewrite the guard hooks an earlier version registered.

## [0.17.0] - 2026-11-09

### Changed

- `affected` scope selects `nx-target` entries by their own task: ytif asks Nx once per target name, so with task-granular affected (Nx 24 unless `affected.legacy` is set) a target whose inputs did not change is skipped even when its project is affected. Legacy Nx keeps project selection. A target the graph no longer has, or whose name Nx cannot receive verbatim, runs full; names that `nx run` aliases (`b`, `e`, `l`, `s`, `t`) keep project selection.

## [0.16.1] - 2026-11-09

### Fixed

- `ytif init` accepts verification entries that use YAML anchors and merge keys when it has no retired `check` fields to remove from them.
- `ytif migrate` keeps each legacy check's own placement when YAML merges or aliases are involved: a merged push or CI check no longer inherits a donor's `commit: true`, and an aliased placement is read by its value.

## [0.16.0] - 2026-11-09

### Added

- Agent-guard duration rule: recognized verification commands are priced from local record elapsed time and refused only when the estimate exceeds `guard.limit` (default 2m). Whole-command elapsed applies first, undivided; otherwise `max(longest, sum/workers)` over identified verifications. Unknown stays allowed. `ytif init` writes a missing `guard:` and `ytif migrate` adds it to migrated ledgers.
- The guard reads a bounded recent portion of local timing records without waiting for record maintenance.
- `nx-target` runner: Nx targets marked `metadata.ytif` are discovered from the resolved project graph and run as one verdict per project and target, placed by project root for gate scope and held to the usual contract. Enroll with `nx-targets: true` at the root of the ledger; without it, discovery never reads the project graph for this runner.

### Changed

- **Breaking:** `ytif check` was removed. Run `commit`, `push`, or `ci` instead; `gate.check`, `check: true`, and `scope.check` are rejected by strict decoding, `ytif init` removes them from the root and its included fragments and fills a missing `guard: {limit: 2m}`, `ytif migrate` outputs no check fields and includes `guard:`, and the board excludes `check` records from its statistics and display.
- The agent guard no longer refuses verification categories outright; it refuses only estimates above the guard limit and records the estimate basis with the refusal.

## [0.15.0] - 2026-11-03

### Added

- Mandatory `gate:` ledger policy: per-gate scope (`file`, `affected`, `full`) with optional named CI profiles carrying scope and comparison target. `push` maps to one profile with `ci-profile` to preview that profile's CI selection, and entries override the policy per gate or per CI profile with `scope:`.
- First native file targeting: ESLint 10 with literal operands and simple JavaScript configs runs on changed files. Static relative helpers are tracked; Node builtins and installed packages are left to Node. Workspace imports, TS configs, URL references, symlinks and other unmodeled forms run full with a reason. Config, ignore, manifest and lockfile changes widen repository-wide; a valid empty target set skips.
- Records carry the requested and resolved scope, reason, comparison, profile, and verifier-reported scope per verification; board means and hits are unchanged.

### Changed

- **Breaking:** a ledger without `gate:` fails to load. `ytif init` writes the defaults (`file` for check and commit, `full` for push and CI) and fills missing gate settings while preserving existing ledger settings.
- `--base` (with `--head` and `--target-branch` on CI) only chooses the comparison diff; scope comes from the ledger, so `--base` alone no longer selects Nx-affected verifications.
- **Breaking:** Node verifiers receive `gate`, `profile`, `selection`, and optional `report()` instead of `mode`/`base`/`head`. Process metadata uses `YTIF_GATE`, `YTIF_PROFILE`, `YTIF_SCOPE`, and `YTIF_COMPARE_KIND/BASE/HEAD`; local index/worktree comparisons have no commit head. Node calls preserve key order but separate module state across contiguous process-context boundaries.

### Fixed

- Node verifier cancellation no longer records abort-triggered passes or failures as completed outcomes.

### Upgrade

Rerun `ytif init` to add the missing `gate:` section, then set CI profile targets and any entry `scope:` overrides the project needs. Init never rewrites an existing workflow; keep `fetch-depth: 0` where narrowing should apply.
A post-merge CI whose target equals HEAD compares nothing, so keep that profile full or pass an explicit comparison naming the intended range.
Update self-targeting verifiers to consume the resolved context and report their actual scope; a full policy requires their full-domain execution rather than an independent affected command. Shared workspace ESLint configs may run full under the conservative targeting subset. Static imports do not establish rule locality or reveal arbitrary runtime file reads.

## [0.14.0] - 2026-10-26

### Added

- `board.half_life_percent` sets how fast a result's weight fades in a board mean: it halves every that percent of the gate's `average` window (default 50).

### Changed

- Board means weight each gate's last N timed results toward the newest instead of weighing them equally.
- Time bars draw the ticks under their fill on top of it. The gate summary card's bars share a time scale with ticks instead of filling the width.

### Fixed

- The verification table's "more" button sits centered below the table.
- Choosing a verification in the diagram rail keeps the rail's scroll position.

## [0.13.1] - 2026-10-26

### Fixed

- ytif builds on Windows again, and record retention there renames and deletes files other ytif processes hold open, as on unix.

## [0.13.0] - 2026-10-26

### Added

- `board.scales` sets the time bars' ticks in milliseconds, `verification` for single verifications and `unit` for unit, file, and process totals; each interval takes an equal width. The verification page's execution-unit rows extend the verification ticks tenfold until they cover the largest total.
- Recording and `ytif board` delete closed local record files and dated CI artifacts older than 400 days or beyond 1 GiB, counted separately for local and CI records; the open file and undated artifacts can exceed these limits. `<git-common-dir>/ytif/storage.json` overrides the limits.

### Changed

- Local records move to `<git-common-dir>/ytif/records/`. The previous `records.jsonl` still feeds statistics but is excluded from the limits and never deleted; remove it by hand once no older ytif writes it and its history is no longer needed.
- The verification table and the diagram's cost bar use the diagram rail's time scales, and the table shows each verification's impact, runner, and short name above its bar; the full key moves to the expanded row.
- The diagram rail labels execution units by file name and verifications by their short name.

## [0.12.0] - 2026-10-25

### Added

- `board:` takes `recent_fail_days`, how far back a fail marks a verification as recently failed (default 30).
- A ledger `ytif init` creates lists the `board:` keys and their defaults as a comment.

## [0.11.0] - 2026-10-23

### Added

- `ytif board` syncs the `ytif-records` CI artifacts of a GitHub origin into `<git-common-dir>/ytif/ci-cache/`, so CI records appear without downloading them manually. It authenticates with `GH_TOKEN`, `GITHUB_TOKEN`, or `gh auth token`, and renders from the cache when credentials, the network, or artifacts are missing.
- A root-only `board:` section in `ytif-verifications.yaml` sets the statistics windows: the timed results per mean for each gate and the hit window.
- Gate records carry the current branch, and the board shows each gate's latest run on that branch.
- Run inside ytif's own module, `ytif init` registers the checkout's `cmd/ytif` as a tool instead of pinning a release, and its agent guards run the installed ytif on PATH.

### Changed

- Board statistics use the mean of each verification's last N timed results per gate (100, or 10 for ci) instead of totals over every record. A gate's time is the sum of its members' means, and hits count within the last 365 days by default.
- The cost and hit page merges into the verification page, with a ledger file tree, gate totals, a time-per-gate table on a log scale, a process-time view, and one filter card.
- The diagram page groups verifications in a collapsible rail by file or runner, with search and a tag filter.
- **Breaking:** gates record only from their designed triggers: `ytif check` runs, `ytif commit` and `ytif push` with `--hook`, and `ytif ci` with an explicit `--records` path. Other invocations run and report as before without writing records.
- The board takes ci records only from the synced artifact cache; local records and `--records` files supply check, commit, and push. A CI record file passed with `--records` no longer shows.

### Removed

- **Breaking:** `ytif stats`. The board computes costs and hits from the records.

### Upgrade

```sh
go get -tool github.com/undervoke/ytif/cmd/ytif@v0.11.0
```

Hooks wired by an earlier `ytif init` run `go tool ytif commit` and `go tool ytif push` without `--hook`, and rerunning init leaves them unchanged. Append `--hook` to both lefthook commands, or those gates keep passing without writing records. Keep the CI step's explicit `--records` path.

## [0.10.0] - 2026-10-21

### Changed

- **Breaking:** the ledger moves from `ytif-inventory.yaml` (version 2) to `ytif-verifications.yaml` (version 3). Entries declare gate membership with `check`, `commit`, and `skip-push` instead of a cumulative `placement`: every entry runs at ci, and every entry not marked `skip-push` runs at push. `commands:` entries become `runner: command` entries, and `ytif check` runs the entries marked `check: true` that its admission accepts. The root ledger can include fragments.
- `--base` selects Nx-affected verifications at every gate, falling back to every member without a usable Nx graph.
- Local gates and affected CI prepare and discover only the runners their selection needs; `ytif list` and full CI still discover every runner.
- Each gate run, including a rejected admission, records its eligible and selected verifications and the omission reasons; the board shows them with gate filters and membership badges.
- Child processes receive `YTIF_MODE`, `YTIF_BASE`, and `YTIF_HEAD`, and node verify functions receive mode, base, and head.

### Added

- `ytif migrate` converts a version-2 ledger.
- `ytif init` formats generated files with the project's Prettier when `node_modules/.bin/prettier` exists and Biome does not.

### Upgrade

```sh
go get -tool github.com/undervoke/ytif/cmd/ytif@v0.10.0
go tool ytif migrate
```

`placement` and `commands` are no longer accepted, and a legacy `ytif-inventory.yaml` alone or beside the new root fails to load. Migrated entries that ran only at ci now also run at push; mark them `skip-push` where that is not wanted.

## [0.9.0] - 2026-10-19

### Added

- Select agent integrations with `ytif init --hosts claude-code,codex,opencode,kilo,cursor,pi`, or choose hosts interactively.
- Use `ytif init --hosts none` to install only the gates. Unselected host files remain untouched.
- Support OpenCode v1 (1.18.29+) and the v2 2.0.32 plugin API in one plugin, with per-session directory resolution.
- Add the current OpenCode-based Kilo integration at `.kilo/plugin/ytif-guard.ts`.
- Add Cursor's native `beforeShellExecution` hook and `ytif guard --host cursor`, sharing the existing refusal policy, allowances, and records.
- Document Orca adoption through the agent hosts it launches.

### Upgrade

```sh
go install github.com/undervoke/ytif/cmd/ytif@v0.9.0
ytif init --hosts claude-code,codex
```

Run init at the project root and replace the host list with the integrations you use. It pins this release and refreshes only the selected registrations.

Noninteractive `ytif init` requires an explicit `--hosts` list or `--hosts none`; it no longer installs every host. Existing registrations are not removed when omitted from the selection.

## [0.8.0] - 2026-10-19

### Added

- `ytif check` runs every entry registered under `commands:` in `ytif-inventory.yaml`.
- Two concurrent entries by default; `--jobs N` controls concurrency and shared `exclusive` tokens prevent overlap.
- Static package-script, TypeScript and Nx inspection rejects identifiable builds and tests before any registered command starts. `nx affected` is checked against all non-excluded declared projects.
- Separate execution timing and outcomes are available through `ytif stats --gate check`.

### Fixed

- `ytif init` validates existing gate and guard wiring more carefully, detects active vendoring before changing the pin, and handles parallel pre-push stdin consumers.

### Upgrade

```sh
go get -tool github.com/undervoke/ytif/cmd/ytif@v0.8.0
```

Existing `version: 2` inventories remain compatible. `commands:` is optional and separate from gate checks; a successful `ytif check` does not replace a gate run.

## [0.7.0] - 2026-10-16

### Added

- `ytif init` adopts ytif in one rerunnable command: it pins the running ytif as a Go tool, creates the inventory and exemptions, wires `ytif commit` and `ytif push` into lefthook and `ytif ci` into a GitHub workflow when missing, and registers the agent guard for Claude Code, Codex, OpenCode, and Pi. It checks every file before writing any.

### Changed

- The agent guard follows `npx`, `pnpx`, `bunx`, and package-manager exec, dlx, and binary shorthands, and also refuses `*.verify.mjs` modules, package scripts, Nx targets, and Make goals named test, check, or verify, check-only formatters and linters, and package scripts whose body runs any of these.

### Fixed

- Clock times such as `Time Elapsed 00:00:14.55` are no longer read as `path:line` findings.
- A passing Playwright test's stdout and stderr are printed under its PASS line, so its workflow commands reach GitHub.

## [0.6.0] - 2026-10-15

### Added

- `ytif update` replaces the PATH install with the latest release.

### Changed

- A ytif installed on PATH hands every command except `update` to `go tool ytif` when the working directory's module pins a different ytif version.

## [0.5.0] - 2026-10-15

### Changed

- **Breaking:** `ytif-routing.yaml` becomes `ytif-gate-exemptions.yaml`. An entry names a step by its exact run text or action `owner/repo` and replaces `kind` with a required `reason`, and any gate step that runs code outside ytif is a finding unless listed.
- A step that runs a test runner directly stays a finding even when listed, and the agent guard refuses it through the same detector.

## [0.4.0] - 2026-10-14

### Changed

- A gate discovers and runs its runners concurrently under one process limit, set with `--jobs N` (default: the CPU count). Log lines carry a `[runner]` prefix.

### Fixed

- .NET test filters longer than one command line are split into batches instead of failing with "argument list too long".

## [0.3.0] - 2026-10-08

### Added

- Vitest and Playwright runners.
- The node-verify runner for exported `verifyXxx` functions in tracked `*.verify.mjs` files.
- The inventory's `prepare` list runs before discovery.
- `ytif ci --base REF` narrows test checks to Nx-affected projects.

## [0.2.0] - 2026-10-07

### Added

- **Breaking:** contracts require `detection`, how the check catches its accident.
- The board has a theme toggle and a language menu.
- `go run ./internal/board/devserve <repo>` serves a repository's board from the asset files on disk.

## [0.1.0] - 2026-10-07

### Added

- ytif keeps every project-owned check on one rail: each check carries a contract in the inventory, and the commit, push, and ci gates run checks by placement and record their outcomes and costs.
- Runners for Go `VerifyXxx` functions, `go test`, bun and node tests, and `dotnet test`.
- `ytif guard` refuses agent-invoked test runners and ytif gates; `ytif allow` lets the user permit them for a limited time.
- Inventory version 2 with tags, hits counting, `go tool ytif` as the gate command, and `ytif board`, a static HTML page of the inventory and records.
- A passing check's output is printed as its log.

### Fixed

- Checks run without the hook repository's git environment variables.

[Unreleased]: https://github.com/undervoke/ytif/compare/v0.19.1...HEAD
[0.19.1]: https://github.com/undervoke/ytif/compare/v0.19.0...v0.19.1
[0.19.0]: https://github.com/undervoke/ytif/compare/v0.18.0...v0.19.0
[0.18.0]: https://github.com/undervoke/ytif/compare/v0.17.0...v0.18.0
[0.17.0]: https://github.com/undervoke/ytif/compare/v0.16.1...v0.17.0
[0.16.1]: https://github.com/undervoke/ytif/compare/v0.16.0...v0.16.1
[0.16.0]: https://github.com/undervoke/ytif/compare/v0.15.0...v0.16.0
[0.15.0]: https://github.com/undervoke/ytif/compare/v0.14.0...v0.15.0
[0.14.0]: https://github.com/undervoke/ytif/compare/v0.13.1...v0.14.0
[0.13.1]: https://github.com/undervoke/ytif/compare/v0.13.0...v0.13.1
[0.13.0]: https://github.com/undervoke/ytif/compare/v0.12.0...v0.13.0
[0.12.0]: https://github.com/undervoke/ytif/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/undervoke/ytif/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/undervoke/ytif/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/undervoke/ytif/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/undervoke/ytif/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/undervoke/ytif/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/undervoke/ytif/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/undervoke/ytif/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/undervoke/ytif/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/undervoke/ytif/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/undervoke/ytif/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/undervoke/ytif/releases/tag/v0.1.0
