---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T00:05:35Z
last_modified: 2026-12-12T00:05:35Z
approved_fingerprint: sha256:14de3ec32daddf5aa95c58c9c96593a9e559397b7672a778b657acea77f5519b
source_design_approved_at: 2026-12-11T23:10:57Z
source_design_fingerprint: sha256:9a13468e8c69bbd8a3662e73466b61119b2c5647469b5dddab29bc902ee3de01
---

# Implementation Plan

Conventions of every task below:

- **Task order for downstream stage-3 items (G, H, I).** Tasks 1 and 2 deliver the shared packages and seams first (`internal/spool`, `internal/round` `OTelSettingNames` and `ProcessGroupAlive`, and `internal/cli` `Command.SplitDash` / `Context.HasDash` / `Context.DashArgs` / `Env.Notify`), so items G, H, and I can reuse them without duplication.
- **Shared files and merge order.**
  - `internal/cli/{commands.go,perm.go,help.go,help_test.go}`: also touched by K1 (`delivery merged`, merges before F) and by G, H, I (merge after F).
  - `internal/cli/cli.go`: also touched by G (wires `Env.Notify`, merges after F).
  - `internal/round/{round.go,locks.go}`: reused/extended by G, H, I (merge after F).
  - `internal/checks/telemetry.go`: keeps all existing exported symbols as thin delegating wrappers to `internal/spool` so stage-2 callers and tests keep working unchanged.
  - Never modify or delete `scripts/with-lock.sh`, `scripts/telemetry-hook.sh`, `scripts/notify.sh`, `tests/with-lock.test.sh`, templates, roles, earlier specifications, or `CHANGELOG.md` (record the changelog line in the item's board under Implementation).
- **Test naming and non-vacuous proofs.** Every acceptance criterion `R<n>.AC<m>` has a dedicated Go test named `TestLock_R<n>_AC<m>_<ShortName>` (trailing underscore separates `AC1_` from `AC10_`), verified with `go test -count=1 -v -run '^TestLock_R<n>_AC<m>_'` matching `--- PASS: TestLock_R<n>_AC<m>_`. Expected values are hand-written literals or reference-implementation oracle outputs (`internal/telemetry.ParseLine`, `internal/telemetry.ExportPass`, frozen `internal/lock/testdata/with-lock-0.5.0.sh`), never computed by the code under test.
- **Read-only, determinism, and timing.** Every test uses `t.TempDir()`, offline loopback collectors or fakes, zero network access, and zero `time.Sleep` calls (use `internal/clocktest.Clock`, channels, or short `time.NewTicker` with bounded `// clock-bound` deadlines for real-OS subprocess checks). Every `time.Second`, `time.Minute`, or `time.Hour` constant in new or modified `*_test.go` files carries `// clock-bound`. No task runs `tests/run.sh` or `go test ./...` (the full suite runs once at integration).

- [x] 1. Implement shared `internal/spool`, delegate `internal/checks/telemetry.go`, and add `internal/round` helpers (`OTelSettingNames`, `ProcessGroupAlive`)
  - Requirements: `R7.AC1`, `R7.AC7`, `R7.AC8`, `NFR1`, `NFR2`, `NFR5`, `C4`
  - Design: Architecture ("Shared spool package (`internal/spool`)", "Shared helpers in `internal/round`")
  - Notes: Create `internal/spool/spool.go` exporting `Span` (`Name`, `Start`, `End`, `SpanID`, `Status`, `Item`, `Attrs`, `Content`), `Log` (`EventName`, `Time`, `Body`, `Severity`, `SpanID`, `Item`, `Attrs`, `Content`), `TelemetryEnabled`, `NewSpanID`, `ItemOfWorktree` (preserving `os.Stat` + `info.Mode().IsRegular()` on `<factory>/board/events.jsonl` before calling `Folder.ReadLog()`), `PaneAgent` (reading `<factory>/state/panes.tsv` via `Folder.Panes()`, returning sorted-first agent matching `paneID`, empty when absent/unmatched), `EmitSpan`, and `EmitLog`. Both `EmitSpan` and `EmitLog` return immediately when `!TelemetryEnabled(factoryDir)` without creating `state/telemetry/`, clamp `endUs >= startUs`, serialize `start`/`end`/`time` as 6-decimal `json.Number`, always serialize `Log.Body` as a string (even `""`), omit empty-string `Attrs`/`Content` values and empty `content` map, and call one shared `appendLine` helper that checks `os.Stat(absFactory)` and `info.IsDir()` before `os.MkdirAll` (warning `"factory telemetry: cannot write state/telemetry: %s\n"` without creating `absFactory` on failure), then appends in one `f.Write` via `O_WRONLY|O_APPEND|O_CREATE`. Refactor `internal/checks/telemetry.go` to thin delegating wrappers to `internal/spool` keeping its exported API and tests passing unchanged. Add `OTelSettingNames() []string` (returning a fresh slice of the 8 OTel setting names) in `internal/round/round.go` and `ProcessGroupAlive(pgid int) bool` (`syscall.Kill(-pgid, 0)`, `err == nil || errors.Is(err, syscall.EPERM)`, `false` when `pgid <= 0`) in `internal/round/locks.go`. In `internal/spool/spool_test.go`, contract validation uses `internal/telemetry.ParseLine` (switched in stage-4 revision `telemetry-out`, task 10).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSpool_TelemetryEnabledAndGuards$", "./internal/spool"]
      expect_output: "--- PASS: TestSpool_TelemetryEnabledAndGuards"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSpool_SpanAndLogContract$", "./internal/spool"]
      expect_output: "--- PASS: TestSpool_SpanAndLogContract"
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestSpool_ConcurrentAppendAndErrorIsolation$", "./internal/spool"]
      expect_output: "--- PASS: TestSpool_ConcurrentAppendAndErrorIsolation"
    - command: ["sh", "-c", "imports=$(go list -f '{{.Imports}}' ./internal/checks) || exit 1; printf '%s\\n' \"$imports\" | grep -q 'github.com/andrearaponi/walden-agentic-factory/internal/spool' || { echo 'internal/checks does not import internal/spool'; exit 1; }; go test -count=1 -v -run '^(TestChecks_Telemetry_|TestChecks_R8_AC7_ConcurrentSpoolAppends$)' ./internal/checks"]
      expect_output: "--- PASS: TestChecks_R8_AC7_ConcurrentSpoolAppends"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestRound_OTelSettingNamesAndProcessGroupAlive$", "./internal/round"]
      expect_output: "--- PASS: TestRound_OTelSettingNamesAndProcessGroupAlive"

- [x] 2. Add `SplitDash` and `Env.Notify` seams in `internal/cli/cli.go` and input validators (`ValidResource`, `ParseSeconds`) in `internal/lock`
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `NFR1`, `NFR2`, `NFR3`, `C2`
  - Design: Architecture ("CLI parsing before `--` and `Env.Notify` (`internal/cli`)", "Core lock engine (`internal/lock`)")
  - Notes: Extend `internal/cli/cli.go` with `Command.SplitDash bool`, `Context.HasDash bool`, `Context.DashArgs []string`, and `Env.Notify func(title, body string)`. In `Main(env)`, when `command.SplitDash` is true, scan `rest` left-to-right skipping the next token whenever `takesValue(fs, arg)` is true (so `--factory --` passes `--` as the flag value, not the separator), split at the first bare `"--"` into `before = rest[:i]`, `dashArgs = rest[i+1:]`, `hasDash = true`, run `parse(fs, before)` on `before` only, and populate `c.HasDash` and `c.DashArgs` on `Context` (leaving all existing commands with `SplitDash == false` untouched). Create `internal/cli/cli_split_test.go` testing `SplitDash` (`--help`/`-h` before vs after `--`, `--factory --`, `--factory` after `--`, bare `--` with empty `DashArgs`, and `SplitDash == false` unchanged) and `Env.Notify` wiring. Create `internal/lock/validate.go` and `internal/lock/validate_test.go` implementing `ValidResource(name string) bool` (non-empty, not starting with `-`, no `/`) and `ParseSeconds(option, raw string, min int) (int, error)` (ASCII digits only, leading zeros stripped so `"08"` -> `8` and `"00"` -> `0`, values longer than 9 digits clamped to `999999999`, minimum check, returning single-line `with-lock: ...` error naming `option`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCLI_SplitDashAndNotifySeam$", "./internal/cli"]
      expect_output: "--- PASS: TestCLI_SplitDashAndNotifySeam"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_ValidateResourceAndSeconds$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_ValidateResourceAndSeconds"

- [x] 3. Implement `internal/lock` core lock acquisition, holder journal, stale/unsigned lock takeover, Case A execution, and `dirty`/`incidents` helpers (`R2`)
  - Requirements: `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `C1`
  - Design: Architecture ("Core lock engine (`internal/lock`)", "Directory layout and exact file formats", "Execution, hooks, `--run-timeout`, and signals" Case A)
  - Notes: Create `internal/lock/lock.go`, `internal/lock/acquire.go`, `internal/lock/exec.go`, `internal/lock/dirty.go`, `internal/lock/incidents.go`, and `internal/lock/lock_test.go`. Export `Mode` (`ModeRun`, `ModeRecover`, `ModeClear`), `DirWatcher`, `Options` (all injectable seams: `Now`, `After`, `Signals`, `Notify`, `Watch`, `PID`, `PIDAlive`, `PGIDAlive`, `Cwd`, `PaneID`, `BeforeEmit`), and `Execute(opts Options) int`. Resolve lock directory via `(&round.Folder{Dir: abs, RealDir: real}).LockDir()` (`R2.AC1`) and create it with `os.MkdirAll`. Acquire `<locks>/<res>.lock` atomically via `os.Mkdir` (`R2.AC2`), leave queue first, write `pane` before `owner` (when telemetry enabled and `HERDR_PANE_ID != ""`), write `owner` (`<pid> <UTC 2006-01-02T15:04:05Z> <cwd> <strings.Join(cmd, " ")>\n`), `root` (`<absFactory>\n`), `state/`, and `head` (`<toplevel>\n<full-head-sha>\n` inside git via `internal/git`, omitted outside git; verify `round.ReadLocks` and `status.Read` see the active lock as held by this factory) (`R2.AC3`). Implement Case A (`!exists(pre) && !exists(post)`): set `LOCK_STATE=<locks>/<res>.lock/state` in `cmd.Env` (overriding any inherited `LOCK_STATE`), keep stdout exclusively for the command, implement the exit-code helper (`cmd.Start` error prints stderr and returns `127` for `exec.ErrNotFound`/`os.ErrNotExist` or `126` for `os.ErrPermission`/`syscall.EISDIR`/other; `cmd.Wait` maps `ws.Signaled()` to `128 + int(ws.Signal())`, else `ps.ExitCode()`), remove `<res>.lock`, and print `with-lock: <res> released` on stderr (`R2.AC4`). Implement stale dead-holder takeover when `post-owed` is absent (noting `older with-lock` when `root` is absent, `R2.AC5`) and unsigned-lock age boundary (`> 60s` removed vs `<= 60s` waited, driven by injected `Now` + `clocktest.Clock`, `R2.AC6`, `R2.AC7`). Implement `markDirty` (staging `.<res>.dirty.<pid>`, atomic `os.Link`, `defer os.Remove`, 6-line mark with line 1 `<UTC> <res> was left dirty: <why>` and lines 5-6 naming `<holder-root>/bin/factory lock <res> --recover`/`--clear`, notifying once on link win via `opts.Notify` or default `notify.sh` under `bin/` if executable) and `appendIncident` (TSV `incidents.log`). In `TestLock_R2_AC2_`, give each concurrent goroutine a distinct `Options.PID` and matching `Options.PIDAlive` (`Gap 5`) and run under `-race`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R2_AC1_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R2_AC1_"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestLock_R2_AC2_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R2_AC3_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R2_AC3_"
      covers: ["R2.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R2_AC4_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R2_AC4_"
      covers: ["R2.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R2_AC5_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R2_AC5_"
      covers: ["R2.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R2_AC6_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R2_AC6_"
      covers: ["R2.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R2_AC7_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R2_AC7_"
      covers: ["R2.AC7"]

- [x] 4. Implement FIFO wait queue, OS-native directory watchers (`inotify`/`kqueue`), paced stderr, and wait timeout (`R4.AC1`–`R4.AC9`)
  - Requirements: `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `R4.AC7`, `R4.AC8`, `R4.AC9`, `NFR1`, `NFR2`, `NFR4`, `C1`
  - Design: Architecture ("FIFO queue and folder watching (`internal/lock/queue.go`, `watcher_*.go`)"), Verification Plan (`R4.AC6` benchmark-checklist)
  - Notes: Create `internal/lock/queue.go`, `internal/lock/watcher_linux.go` (`//go:build linux`, `syscall.InotifyInit1(IN_CLOEXEC|IN_NONBLOCK)` wrapped in `os.NewFile` so `Close()` unblocks the reader goroutine cleanly), `internal/lock/watcher_darwin.go` (`//go:build darwin`, `syscall.Kqueue()` + `syscall.CloseOnExec(kq)`, `O_EVTONLY|O_CLOEXEC`, `EVFILT_VNODE` + close pipe `EVFILT_READ`), `internal/lock/watcher_other.go` (`//go:build !linux && !darwin`, nil-channel fallback), and `internal/lock/queue_test.go`. Wire the full wait loop in `internal/lock/acquire.go`: `queueJoin` (monotonic integer turns via `os.Link` from `.<res>.queue.<pid>`, `R4.AC1`), `queueLeave` on every exit path (`R4.AC2`), wait-loop `sigCh` handling in the `select` loop (`SIGHUP`->129, `SIGINT`->130, `SIGTERM`->143, calling `queueLeave` immediately without acquiring the lock or running the command, so `TestLock_R4_AC2_` verifies acquire, timeout 75, dirty 76, and signal exit paths), never calling `os.Mkdir` while `ahead > 0` (`R4.AC3`), dead and own-PID eviction with re-read race guard (`R4.AC4`), external turn-deletion self-heal (`R4.AC5`), lost-wakeup re-check immediately after watch registration, graceful degradation to `--poll` on watch setup error, paced stderr waiting lines matching exact templates (`; 1 call waits before this one`, `; <N> calls wait before this one`, `is free; ...; the first is <line> (<file>)`, `process group <pgid> of a holder that is gone`, `R4.AC7`), monotonic `--timeout` deadline printing `with-lock: <res> is still held after <waited>s (...)` and exiting 75 (`R4.AC8`), and acquisition before timeout (`R4.AC9`). For `TestLock_R4_AC6_FolderWatchHandOver` (benchmark-checklist): run in-process via `lock.Execute` with real OS `Watch` and real `time.After` (`--poll 30`) across 5 alternating runs (5 lock-release hand-overs and 5 `.dirty`-creation wakeups), synchronizing each run by waiting until `<res>.queue/1` exists and the waiter's stderr writer signals `"waiting 30s"` before removing `<res>.lock` or linking `<res>.dirty`; assert every run finishes in `< 1s` (`// clock-bound`) with 0 errors and log median and range via `t.Logf`; also assert a no-op watcher (`Watch` returning nil channel) does not wake before the next clock tick and a turn-2 waiter does not steal a free lock while turn 1 is live.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC1_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC1_"
      covers: ["R4.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC2_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC2_"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestLock_R4_AC3_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC3_"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC4_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC4_"
      covers: ["R4.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC5_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC5_"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestLock_R4_AC6_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC6_"
      covers: ["R4.AC6"]
      timeout: 2m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC7_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC7_"
      covers: ["R4.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC8_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC8_"
      covers: ["R4.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC9_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC9_"
      covers: ["R4.AC9"]

- [x] 5. Implement single-shell Bash 3.2 hook runner (`R3`)
  - Requirements: `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `C1`
  - Design: Architecture ("Execution, hooks, `--run-timeout`, and signals" Case B), Options Considered (2)
  - Notes: Create `internal/lock/hooks.go` and `internal/lock/hooks_test.go`. When `hooks/<res>.pre.sh` or `hooks/<res>.post.sh` exists, create `<res>.lock/post-owed` BEFORE launching `bash` (`R3.AC1`). Launch one `bash` process (`set -uo pipefail`) with control pipes on fd `3` (bash -> Go) and fd `4` (Go -> bash) via `cmd.ExtraFiles`: step 1 saves present variables from `round.OTelSettingNames()`, sources `"$_WL_ROOT/factory.env"` if present, restores and exports the saved OTel variables; step 2 assigns `ROOT`, `LOCKS`, `RES`, `LOCK`, `DIRTY`, `PRE`, `POST`, `LOCK_STATE` from `_WL_*`, exports `LOCK_STATE`, marks all 8 `readonly`, and `unset`s all `_WL_*`; step 3 installs `trap '_wl_sig=129' HUP; trap '_wl_sig=143' INT TERM`; step 4 sources `$PRE` (on failure printing `with-lock: the pre hook of $RES failed`, writing `pre_failed 70\n`, skipping step 5; otherwise writing `pre_ok\n` and reading `"run"`/`"skip"`/EOF from fd 4 with signal-retry on `read`, exiting without running `"$@"` or `$POST` on EOF); step 5 runs `"$@"` closing `3>&- 4<&-` (with `--run-timeout == 0` duplicating stdin via `exec 5<&0`, starting `"$@" 0<&5 3>&- 4<&- 5<&- &`, closing `exec 5<&-`, writing `cmd_pid $!\n`, waiting in the signal-safe `wait` loop `2>/dev/null`, writing `done $_wl_rc\n`); step 6 sets `trap '' HUP INT TERM`, reads `"go"` from fd 4 (unless entered via `"skip"`), sources `$POST`, and writes `post $_wl_post\n`. Go defaults `exitCode = 70` before `pre_ok`/`pre_failed`, masks signals via `signal.Ignore` directly (when `opts.Signals == nil`, without `signal.Stop`) before writing `"skip\n"`/`"go\n"`, removes `post-owed` before `os.RemoveAll(lockPath)` on `post 0` (`R3.AC5`), and marks dirty while preserving `exitCode` on non-zero `post` or unexpected EOF (`R3.AC4`, `R3.AC6`). Test `LOCK_STATE` hooks, legacy non-exported shell variable (`SAVED=$(mktemp)`) hooks, `hooks/README.md` container-tag hooks, OTel empty-env override across `factory.env`, `ROOT` overwrite resistance (`factory.env` setting `ROOT=/evil`), and `LOCK="<precious>"` readonly guard (`R3.AC2`, `R3.AC3`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R3_AC1_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R3_AC1_"
      covers: ["R3.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R3_AC2_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R3_AC2_"
      covers: ["R3.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R3_AC3_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R3_AC3_"
      covers: ["R3.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R3_AC4_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R3_AC4_"
      covers: ["R3.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R3_AC5_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R3_AC5_"
      covers: ["R3.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R3_AC6_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R3_AC6_"
      covers: ["R3.AC6"]

- [x] 6. Implement `--recover`, `--clear`, dirty refusal, and atomic dirty-mark concurrency (`R6.AC1`, `R6.AC2`, `R6.AC4`–`R6.AC8`)
  - Requirements: `R6.AC1`, `R6.AC2`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `R6.AC7`, `R6.AC8`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `C1`
  - Design: Architecture ("Execution, hooks, `--run-timeout`, and signals" items 5 and 6, `internal/lock/recover.go`)
  - Notes: Create `internal/lock/recover.go` and `internal/lock/recover_test.go`. Implement `--recover`: refuse (exit 1, no incident, `.dirty`/`.lock` untouched) when `.dirty` missing, holder PID or `<lock>/group` alive (checked via `PGIDAlive`/`round.ProcessGroupAlive` from Task 1), `<lock>/root` missing, `<holder-root>/hooks/<res>.post.sh` missing, or `<lock>/state/` empty (naming `LOCK_STATE` in error, `R6.AC5`); otherwise run fresh `bash -uo pipefail` with `ROOT=<holder-root>`, `RES=<res>`, `LOCK_STATE=<lock>/state`, sourcing `<holder-root>/factory.env` (preserving the 8 OTel vars via `round.OTelSettingNames()`) and `<holder-root>/hooks/<res>.post.sh`; on exit 0 remove `post-owed` and `.dirty` BEFORE `os.RemoveAll(lockPath)`, append `recovered` incident, exit 0 (`R6.AC4`, including the `hooks/README.md` container-tag example); on non-zero append `recover-failed`, keep `.dirty` and `.lock`, exit 1 (`R6.AC6`). Implement `--clear`: refuse (exit 1, no incident, naming owner or process group) while holder PID or `<lock>/group` runs (checked via `PGIDAlive`/`round.ProcessGroupAlive` from Task 1, `R6.AC8`); exit 0 with no incident when neither `.dirty` nor `.lock` exists; otherwise remove `post-owed` and `.dirty` BEFORE `os.RemoveAll(lockPath)`, append `cleared`, exit 0 (`R6.AC7`). Verify dirty refusal and `status.Read` Attention integration (`R6.AC1`), and atomic `os.Link` concurrency in `TestLock_R6_AC2_` with distinct `Options.PID` and matching `Options.PIDAlive` per concurrent goroutine (`Gap 3`, `Gap 5`, under `-race`, plus failing/noisy `Options.Notify`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R6_AC1_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R6_AC1_"
      covers: ["R6.AC1"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestLock_R6_AC2_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R6_AC2_"
      covers: ["R6.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R6_AC4_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R6_AC4_"
      covers: ["R6.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R6_AC5_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R6_AC5_"
      covers: ["R6.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R6_AC6_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R6_AC6_"
      covers: ["R6.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R6_AC7_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R6_AC7_"
      covers: ["R6.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R6_AC8_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R6_AC8_"
      covers: ["R6.AC8"]

- [x] 7. Implement `--run-timeout` process-group management, signal handling in hold and release, orphaned groups, and `incidents.log` all-kinds verification (`R5`, `R6.AC3`)
  - Requirements: `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `R5.AC6`, `R5.AC7`, `R6.AC3`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `C1`
  - Design: Architecture ("Execution, hooks, `--run-timeout`, and signals" `endGroup`, Case A, Case B), Verification Plan
  - Notes: Complete `--run-timeout` and hold/release signal handling across `internal/lock/exec.go`, `hooks.go`, and `acquire.go`, and add `internal/lock/timeout_test.go`. Implement `endGroup(pgid, after, pgidAlive, stderr)`: `SIGTERM` + `SIGCONT`, 5 x 1s polls via `after(time.Second)`, `SIGKILL`, 5 x 1s polls via `after(time.Second)`, stderr warning if still alive. In both Case A (`SysProcAttr{Setpgid: true}`, `Stdin = nil`) and Case B (`set -m`/`set +m`, `sh -c 'echo "$$" > "$1" && shift && exec "$@"' with-lock "$LOCK/group" "$@" < /dev/null 3>&- 4<&- &`, `pgid $!`), write `<lock>/group` before `exec` and remove `<lock>/group` on fast exit before limit without killing background children (allowing `--recover` from Task 6 to succeed while a background child still runs, `R5.AC1`). On timeout: write `1\n` to `<lock>/timed-out`, print timeout message, finish `endGroup` completely before running `$POST` (monitoring `sigCh` during kill window for `R5.AC4`), remove `<lock>/group`, log `timed-out` incident, exit `124` (`R5.AC2`). Verify wait-loop signal handling wired in Task 4 (`SIGHUP`->129, `SIGINT`->130, `SIGTERM`->143, leaving queue immediately, with telemetry disabled and enabled, `R5.AC3`); handle signals in hold (`SIGHUP`->129, `SIGINT`/`SIGTERM`->143 across `--run-timeout > 0`, post-timeout kill window, during `$PRE` via `"skip"`, and `--run-timeout == 0` via `cmd_pid` / `cmd.Process`, `R5.AC4`), signal masking during `$POST` via direct `signal.Ignore` (`R5.AC5`, tested with a short real subprocess using ready-file synchronization and zero whole-second wall sleeps), and orphaned `<lock>/group` holding lock after holder `SIGKILL` (`round.ProcessGroupAlive`) until group dies (including `--clear` and `--recover` from Task 6 exiting 1 while the group runs, `R5.AC6`, `R5.AC7`). Prove `R5.AC2` and `R5.AC4` (including `SIGTERM`-ignoring child and post-timeout kill window) in-process via `lock.Execute` with `clocktest.Clock` (`Options.After = clk.After`) + real child processes (`sh -c 'trap "" TERM; exec sleep 300'`) + real `bash` post hooks, advancing `clk` through timeout and 5x1s grace in milliseconds with zero whole-second wall sleeps. Verify all 5 incident kinds (`timed-out`, `dirty`, `recover-failed`, `recovered`, `cleared`) in `incidents.log` (`R6.AC3`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC1_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC1_"
      covers: ["R5.AC1"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestLock_R5_AC2_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC2_"
      covers: ["R5.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC3_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC3_"
      covers: ["R5.AC3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestLock_R5_AC4_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC4_"
      covers: ["R5.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC5_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC5_"
      covers: ["R5.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC6_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC6_"
      covers: ["R5.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC7_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC7_"
      covers: ["R5.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R6_AC3_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R6_AC3_"
      covers: ["R6.AC3"]

- [x] 8. Wire `lock.run` and `lock.incident` spool telemetry and exporter contract proofs (`R7`)
  - Requirements: `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `R7.AC5`, `R7.AC6`, `R7.AC7`, `R7.AC8`, `R7.AC9`, `NFR1`, `NFR2`, `NFR5`, `C4`
  - Design: Architecture ("Shared spool package (`internal/spool`)", "Core lock engine (`internal/lock`)", "Release telemetry guard (`R7.AC9`)")
  - Notes: Create `internal/lock/telemetry.go` and `internal/lock/telemetry_test.go`, wiring `internal/spool.EmitSpan` (`lock.run`) and `internal/spool.EmitLog` (`lock.incident`) into `internal/lock`. Enforce early disabled gate (`R7.AC1`); emit `lock.run` on every accepted run-mode exit (exits 0, 7, 70, 75 wait-timeout & cmd-75, 76 dirty & cmd-76, 124, signals in wait & hold) with exact `start`, `end`, `span_id`, `status`, `wait_ms`, `hold_ms` (only when acquired, `wait_ms + hold_ms` within 2 ms of span duration), `lock.contended`, `lock.outcome` priority order, `timed_out`, `dirty`, `worktree`, `commit_sha` (at acquisition if acquired else call start), `item` + `factory.item.id` from `board/events.jsonl` only, `agent.name` from `state/panes.tsv`, and `content.command` (`R7.AC2`). Capture first live or unsigned `<= 60s` holder once for `lock.contended=true`, guarding `lock.holder.*` on `holderRoot != ""` (`lock.holder.other_factory=true` when `realpath(holderRoot) != realFactory`, else `lock.holder.agent`/`lock.holder.item`, omitting all `lock.holder.*` when `holderRoot == ""` for unsigned/pre-journal locks, `R7.AC3`); emit `lock.contended=false` and no `lock.holder.*` on free lock, dirty lock, stale dead lock, and free lock behind queue (`R7.AC4`). Emit zero `lock.run` spans for `--recover` and `--clear` in `TestLock_R7_AC5_` (`R7.AC5`; CLI `--help`, `-h`, and exit 2 are additionally verified in Task 9 `TestLock_R7_AC5_CLINoSpan`). Emit `lock.incident` matching every `incidents.log` append (`WARN` for `dirty`/`timed-out`/`recover-failed`, `INFO` for `recovered`/`cleared`, `content.lock.incident.detail`, matching `span_id` and `item` in run mode, omitted in `--recover`/`--clear`, `R7.AC6`). Verify 8 concurrent goroutines (distinct per-worker resources `r0`..`r7`, 25 calls each, 3 KB command) produce 200 whole valid JSON lines and 0 requests to a listening `httptest.NewServer` (`R7.AC7`), unwritable `state/telemetry` preserves exit 7 and stdout `cmd-out\n` while warning on stderr (`R7.AC8`), and `BeforeEmit` injecting `SIGTERM` during exit-75 emission emits exactly 1 `lock.run` with `exit_code=75` after atomic `signal.Ignore` (`R7.AC9`). Contract validation switched to `internal/telemetry.ParseLine` and `ExportPass` against `telemetrytest.NewCollector(t)` in stage-4 revision `telemetry-out` (task 10).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC1_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC1_"
      covers: ["R7.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC2_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC2_"
      covers: ["R7.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC3_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC3_"
      covers: ["R7.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC4_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC4_"
      covers: ["R7.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC5_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC5_"
      covers: ["R7.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC6_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC6_"
      covers: ["R7.AC6"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestLock_R7_AC7_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC7_"
      covers: ["R7.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC8_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC8_"
      covers: ["R7.AC8"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestLock_R7_AC9_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC9_"
      covers: ["R7.AC9"]

- [x] 9. Wire `factory lock` in `internal/cli`, prove 0.5.0 interoperability (`R4.AC10`), and enforce cross-compile, timing, hygiene, and lint guards
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R1.AC7`, `R4.AC10`, `R7.AC5`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `NFR5`, `C1`, `C2`, `C3`, `C4`, `C5`
  - Design: Architecture ("CLI parsing before `--` and `Env.Notify` (`internal/cli`)", "Shared files and merge order"), Options Considered (4), Verification Plan
  - Notes: Create `internal/cli/lock.go` (`lockCommand` with `SplitDash: true`, `Args: [2]int{1, 1}`, `--timeout`, `--run-timeout`, `--poll`, `--recover`, `--clear`; `runLock` validating `ValidResource`, mode exclusivity refusing `c.HasDash` or visited `--timeout`/`--run-timeout`/`--poll` with `--recover`/`--clear`, requiring `c.HasDash && len(c.DashArgs) > 0` in run mode, calling `ParseSeconds` and printing one `with-lock:` line with `exitStatus(2)` on error, never calling `c.caller` or `c.Env.Herdr`, and calling `lock.Execute(opts)`). Register `lockCommand` in `internal/cli/commands.go`, `"lock": {anyone}` in `internal/cli/perm.go`, and `{"lock", "factory lock wf-suite -- tests/run.sh"}` in `internal/cli/help.go` (right after `validate-ci`, before `close` and `help`). Update `internal/cli/help_test.go`: in `TestCommands_R11_AC4_HelpWithExamples`, insert `"--help"` before `"--"` when an example contains `"--"` (else append at end), and in `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` include `"lock"` in every role's expected list (`C2`). Add `internal/cli/lock_test.go` proving `R1.AC1`–`R1.AC7` (including `--help`, `-h`, `factory --help`, `factory help <role>` for all 6 roles, and zero Herdr calls across agent, foreign, and unset panes) plus `TestLock_R7_AC5_CLINoSpan` (proving `--help`, `-h`, and exit 2 invalid-arg calls with telemetry enabled emit zero `lock.run` spans). Copy unmodified 0.5.0 `scripts/with-lock.sh` to `internal/lock/testdata/with-lock-0.5.0.sh` (question 3 default A) and add `internal/lock/interop_test.go` (`TestLock_R4_AC10_Interop050`) compiling `./cmd/factory` into `t.TempDir()` and running `factory lock` alongside `internal/lock/testdata/with-lock-0.5.0.sh` against one shared `LOCK_DIR` (proving mutual exclusion, 0.5.0-ahead-of-0.6.0 FIFO even with OS watch wakeup, 0.6.0-ahead-of-0.5.0 FIFO, and cross-binary dirty refusal exit 76 + `--recover` + `--clear` in both directions). Enforce `gofmt`, `go vet ./...`, `GOOS=darwin go vet ./internal/lock`, `GOOS=darwin go build ./cmd/factory` (verifying `watcher_darwin.go` compiles and vets cleanly), stdlib-only `go.mod` (`./cmd/factory` depends on `internal/lock` and `internal/spool`), zero `time.Sleep` and `// clock-bound` on all `time.(Second|Minute|Hour)` in new/modified `*_test.go`, no tracked binary, and `bash tests/lint.sh`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R1_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestLock_R1_AC1_"
      covers: ["R1.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R1_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestLock_R1_AC2_"
      covers: ["R1.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R1_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestLock_R1_AC3_"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R1_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestLock_R1_AC4_"
      covers: ["R1.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R1_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestLock_R1_AC5_"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestLock_R1_AC6_|TestCommands_R11_AC4_HelpWithExamples$|TestCommands_R11_AC5_OnlyWhatTheRoleMayRun$)", "./internal/cli"]
      expect_output: "--- PASS: TestLock_R1_AC6_"
      covers: ["R1.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R1_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestLock_R1_AC7_"
      covers: ["R1.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC5_CLINoSpan$", "./internal/cli"]
      expect_output: "--- PASS: TestLock_R7_AC5_CLINoSpan"
      covers: ["R7.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC10_", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC10_"
      covers: ["R4.AC10"]
      timeout: 5m
    - command: ["sh", "-c", "for p in internal/spool internal/lock internal/cli/lock.go internal/lock/testdata/with-lock-0.5.0.sh; do [ -e \"$p\" ] || { echo \"missing $p\"; exit 1; }; done; out=$(gofmt -l .) && [ -z \"$out\" ] && go vet ./... && GOOS=darwin go vet ./internal/lock && GOOS=darwin go build -o /dev/null ./cmd/factory && echo 'lock gofmt, go vet, darwin build: clean' || { printf '%s\\n' \"$out\"; exit 1; }"]
      expect_output: "lock gofmt, go vet, darwin build: clean"
    - command: ["sh", "-c", "! grep -qE '^[[:space:]]*require([[:space:]]|$)' go.mod || { echo 'go.mod has require'; exit 1; }; cmd_deps=$(go list -deps ./cmd/factory) || exit 1; printf '%s\\n' \"$cmd_deps\" | grep -qx 'github.com/andrearaponi/walden-agentic-factory/internal/lock' || { echo 'cmd/factory does not depend on internal/lock'; exit 1; }; printf '%s\\n' \"$cmd_deps\" | grep -qx 'github.com/andrearaponi/walden-agentic-factory/internal/spool' || { echo 'cmd/factory does not depend on internal/spool'; exit 1; }; out=$(go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./internal/spool ./internal/lock ./cmd/factory) || exit 1; bad=$(printf '%s\\n' \"$out\" | grep -v '^github.com/andrearaponi/walden-agentic-factory' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'lock: standard library only'"]
      expect_output: "lock: standard library only"
    - command: ["sh", "-c", "files='internal/spool internal/lock internal/round internal/cli/cli_split_test.go internal/cli/lock_test.go internal/cli/help_test.go'; for f in $files; do [ -e \"$f\" ] || { echo \"missing $f\"; exit 1; }; done; sleeps=$(grep -rn 'time\\.Sleep' --include='*_test.go' $files); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; if [ -n \"$sleeps\" ]; then printf '%s\\n' \"$sleeps\"; exit 1; fi; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' $files); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; files=$(git ls-files) || exit 1; if printf '%s\\n' \"$files\" | grep -qxE 'factory|scripts/factory|bin/factory|cmd/factory/factory'; then echo 'a built binary is tracked'; exit 1; fi; echo 'lock timing and hygiene: clean'"]
      expect_output: "lock timing and hygiene: clean"
    - command: ["sh", "-c", "for p in internal/spool internal/lock internal/cli/lock.go; do [ -e \"$p\" ] || { echo \"missing $p\"; exit 1; }; done; bash tests/lint.sh"]
      expect_output: ", 0 failed"

- [ ] 10. Switch `internal/spool` and `internal/lock` telemetry contract tests to `internal/telemetry` (revision `telemetry-out`)
  - Requirements: `R7.AC2`, `R7.AC3`, `R7.AC6`, `R7.AC7`, `C4`
  - Design: Architecture (revision `telemetry-out`), Verification Plan, Testability Matrix (`R7.AC2`, `R7.AC3`, `R7.AC6`, `R7.AC7`, Gap 7)
  - Notes: Update `internal/spool/spool_test.go` to replace the `python3 -B` spool parser invocation with `internal/telemetry.ParseLine`. Update `internal/lock/telemetry_test.go` to replace `python3 -B` spool parser and Python exporter subprocess calls with `internal/telemetry.ParseLine` and `internal/telemetry.ExportPass` (`Options.Sources: []telemetry.Source{}`) against `internal/telemetry/telemetrytest.NewCollector(t)`, verifying `lock.run` traces, `lock.incident` logs, and derived `factory.lock.wait.duration` and `factory.lock.held.duration` histograms purely in Go. Keep frozen `internal/lock/testdata/with-lock-0.5.0.sh` verbatim (`R4.AC10`). Preserve `// clock-bound` on all `time.(Second|Minute|Hour)` literals.
  - Verification:
    - command: ["sh", "-c", "if grep -rnE 'python3|telemetry_record|telemetry[.]py' internal/spool/spool_test.go internal/lock/telemetry_test.go; then exit 1; fi; grep -q 'telemetry\\.ParseLine' internal/spool/spool_test.go && grep -q 'telemetry\\.ExportPass' internal/lock/telemetry_test.go && grep -q 'Sources:' internal/lock/telemetry_test.go && echo 'internal/spool and internal/lock tests switched to internal/telemetry'"]
      expect_output: "internal/spool and internal/lock tests switched to internal/telemetry"
      covers: ["R7.AC2", "R7.AC6", "C4"]
    - command: ["sh", "-c", "! grep -qE 'python3|telemetry_record|telemetry[.]py' internal/spool/spool_test.go internal/lock/telemetry_test.go || exit 1; go test -count=1 -v -run '^TestSpool_' ./internal/spool && go test -race -count=1 -v -run '^TestLock_R7_AC[2367]_' ./internal/lock && out=$(gofmt -l internal/spool internal/lock) && [ -z \"$out\" ] && go vet ./internal/spool ./internal/lock && echo 'factory-lock telemetry-out proofs: pass'"]
      expect_output: "factory-lock telemetry-out proofs: pass"
      covers: ["R7.AC2", "R7.AC3", "R7.AC6", "R7.AC7", "C4"]
      timeout: 5m
