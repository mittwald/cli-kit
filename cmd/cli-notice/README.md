# cli-notice

Print messages from scripts with the same themes, value colors and redaction
as [cli-kit/notice](https://github.com/mittwald/cli-kit/tree/main/notice).
The command writes a single notice to stderr. For repeated calls the Bash
and Python bindings start one child on first use and reuse it over private
pipes. There is no service to install.

## Install

Download the archive for your system and `checksums.txt` from the same
[release](https://github.com/mittwald/cli-kit/releases). Compare the archive's
SHA-256 digest with its entry in that file. Extract it into its own directory.
Keep the executable, `lib-notice` and `cli_notice.py` together. The examples
below run in that directory.

| Platform | Architectures | Archive |
|---|---|---|
| Linux | amd64, arm64, armv7 | tar.gz |
| macOS (darwin) | amd64, arm64 | tar.gz |
| FreeBSD | amd64, arm64 | tar.gz |
| Windows | amd64, arm64 | zip |

The file name is `cli-notice-<version>-<os>-<arch>.<archive>`, with no
leading `v` in the version. Windows uses `cli-notice.exe`. The two bindings
use only Bash 5 or Python 3.8+ and the executable. On macOS, use a recent
Bash for the coprocess support. The command alone can also be built with
`go build ./cmd/cli-notice` in a checkout.

## One message

```sh
./cli-notice info "Starting backup"
./cli-notice warn --theme badge --scheme pastel "Retrying"
./cli-notice error -- "$message"
```

The levels are `error`, `warn`, `info`, `ok` and `debug`. The command joins
message arguments with spaces. Use `--` before arbitrary text. The level
does not determine the exit status. Invalid arguments produce an error.
Run `./cli-notice --help` for the flags and `./cli-notice --version` for the
build version. Avoid secrets in command arguments, which can be visible in
process listings. All modes strip terminal controls and redact recognizable
credentials, including those split across marked values. Keep secrets out
of logs even with redaction.

Use `--debug` or `CLI_NOTICE_DEBUG=1` to show debug messages. Every theme
prints them with a `+ ` prefix and a single muted color, including marked
values. Continuation lines start with two spaces. Plain output keeps the
same prefix and indentation.

## Terminal detection and rolling output

Use `cli-notice --terminal pretty` before redirecting streams. It prints
nothing and exits 0 for yes or 1 for no. Bash has `notice_terminal pretty`
and Python has `cli_notice.terminal("pretty")`. The available checks are

| Mode | Checks |
|---|---|
| `stdin` | Input is a terminal, for distinguishing piped data |
| `input`, `stdout`, `stderr` | That stream is a foreground terminal outside CI |
| `interactive` | Terminal stdin and interactive stdout, including plain terminals |
| `controls` | Interactive stderr with cursor controls, independent of color |
| `color`, `animate` | Styled output on stdout or live updates on stderr, respectively |
| `pretty` | Both `interactive` and `animate` |

Automatic styling and live updates check the foreground process group
where available, CI flags, terminal capabilities, `NO_COLOR`, color mode
and size. An empty, unknown or dumb TERM disables styling on Unix.
Forcing color never forces cursor movement.

```bash
source ./lib-notice
if notice_terminal pretty; then
    notice_roll --lines 10 --indent 2 --tee -- make test >build.log
else
    make test
fi
```

`cli-notice --roll -- COMMAND ARG...` runs a command without a shell,
keeps stdin available and shows combined output on stderr in a muted
window. It returns the command's exit code. The last ten rows disappear
on success and stay visible on failure. Use `--keep` to retain successful
output. Prefer direct execution for programs that draw their own UI.
`--roll` alone filters stdin and keeps the final rows. `--tee` also
writes plain, redacted lines to stdout. Redirect it to a separate file.
If stdout shares the live terminal the duplicate copy is suppressed.
Lines over 1 MiB are replaced by
a marker. After such an overflow, or when a multiline credential needs
more than 64 KiB of context, subsequent lines are redacted for the rest
of that stream.
Carriage returns update a row. A short screen shows fewer rows
and long lines are clipped to its width. With no suitable terminal on
stderr every line is written in order, even after success.

Python's `cli_notice.roll(["make", "test"], lines=10, indent=2)` returns
the status. Omit the command to filter stdin. Each rolling invocation
uses one process for the whole stream, separate from ordinary notices.
For a picker that already owns the cursor, Python's `cli_notice.roll_frame(text)`
returns the last ten indented lines as a list, without moving the cursor.
It uses the streaming renderer. Go's equivalent is `Printer.RollFrame`.

## Lines without a prefix

Use `heading` for a bold section heading, `muted` for quiet progress in
the theme's debug color, and `text` for supporting lines with highlighted
values. All three are visible without `--debug` and preserve indentation.
They have no label or badge. Headings and muted lines use one style across
the whole line. Terminal detection, cleanup and redaction still apply.

```sh
./cli-notice heading "Files"
./cli-notice text "  /tmp/report.csv"
./cli-notice muted "Reading 128 MiB"
```

In Bash, call `notice_heading`, `notice_text` and `notice_muted`. In Python,
call `cli_notice.heading`, `cli_notice.text` and `cli_notice.muted`. The
bindings accept the same message parts as `info` and reuse its renderer.

## Custom labels

Use `--label` to replace a level's word while keeping its colors. Labels
keep their case. The level still controls debug filtering and styling.

```sh
./cli-notice --label Queued info "Job 42"             # Queued: Job 42
./cli-notice --label Working --no-colon info "Job 42" # Working Job 42
CLI_NOTICE_LABEL_WARN=Retry ./cli-notice warn "Job 42" # Retry: Job 42
```

Set defaults with `CLI_NOTICE_LABEL_ERROR`, `CLI_NOTICE_LABEL_WARN`,
`CLI_NOTICE_LABEL_INFO`, `CLI_NOTICE_LABEL_OK` or `CLI_NOTICE_LABEL_DEBUG`.
An explicit `--label` overrides the environment. With `--stream` it sets the
default for all levels. A label supplied with a message takes precedence
for that message alone. Debug labels follow the muted `+` prefix.

Labels are literal text. Terminal controls are stripped, whitespace is
normalized to one line, and labels longer than 128 display columns are
shortened. An empty label falls back to the default. Badges fit the longest
configured label with a minimum of five columns. A longer one-off label
expands just that badge.

Use `--label-width=7` to right-align labels in a seven-column field in line
and plain output. Wider labels expand the field for that message. Colored
badges use the width as a minimum and retain their left alignment.
`--bold-labels` emphasizes line labels. `--label-roles` assigns a theme
color to a specific line label. Specify comma-separated `label=role` pairs
with case-sensitive labels and roles from `date`, `time`, `detail`, `ref`,
`path`, `primary` or `secondary`. Use `primary` for the main activity and
`secondary` for a related one, for example `Build=primary,Tests=secondary`.
Both follow the selected scheme and terminal background. Debug lines keep
their usual spacing and color.

```sh
export CLI_NOTICE_LABEL_WIDTH=7 CLI_NOTICE_NO_COLON=1 CLI_NOTICE_BOLD_LABELS=1
export CLI_NOTICE_LABEL_ROLES=Branch=ref,File=path
./cli-notice info --label Branch main
./cli-notice info --label File /tmp/report.csv
```

To distinguish activities while they run, assign pastel colors to
case-sensitive info labels with `--info-accents`. Choose from `sky`, `aqua`,
`peach`, `indigo`, `lavender`, `rose`, `sand`, `slate` and `orchid`.
The colors apply to badges in the badge and bar themes and to text in
the line theme. An explicit line label role takes precedence. Blocks,
plain output and other levels keep their usual appearance.

```sh
export CLI_NOTICE_THEME=badge CLI_NOTICE_SCHEME=pastel
export CLI_NOTICE_INFO_ACCENTS=Build=aqua,Tests=peach
./cli-notice info --label Build compiling
./cli-notice info --label Tests running
./cli-notice ok --label Build complete
```

## Automatic highlighting

The command and both bindings highlight common values in colored
messages at every level except `debug`.
Write ordinary text to use the active scheme's value colors.

```sh
./cli-notice --no-colon info "Reading /tmp/build.log · v1.2.3 - 42% | 09:30"
```

| Color | Examples |
|---|---|
| Path | `/tmp/app.log`, `~/workspace`, `./src`, `C:\Logs\app.txt`, `https://example.org` |
| Reference | `owner/repo#42`, `project!12`, `#42`, `abc1234` |
| Date | `2026-12-31`, `31.12.2026` |
| Time | `09:30`, `14:30:45` |
| Detail | `v1.2.3`, `42%`, `128 MiB` |

Dividers such as ` · `, ` - `, ` | `, ` • `, ` – ` and ` — ` are muted
when surrounded by spaces. Hyphens in names and flags stay unchanged.
Use explicit roles for values with spaces or ambiguous text. Explicit roles
take priority and still work with `--no-highlight`. Redaction takes priority
over all highlighting.

`--no-colon` prints `INFO message` in line and plain output. It leaves
punctuation in the message alone. Colored badges, bars and blocks already
omit the colon.

## Bash

```bash
export CLI_NOTICE_THEME=bar CLI_NOTICE_SCHEME=pastel CLI_NOTICE_DEBUG=1
source ./lib-notice
notice_info "Reading " path "$HOME/data.csv" text " on " ref "main"
notice_label info Queued "Job " detail 42
notice_label info Working "Job " detail 42
notice_warn "Retry at " time "09:30"
notice_debug "Second attempt"
notice_ok "Saved " detail 12 text " rows"
notice_close
```

Use `notice_label LEVEL LABEL MESSAGE [ROLE VALUE]...` for one custom label.
Pass a message followed by pairs of role and value. The roles are `text`,
`date`, `time`, `detail`, `ref`, `path`, `primary` and `secondary`. Use `notice_available` to check
for the executable. Starting the coprocess changes `$!`. Save any background
job's PID with `job=$!` before logging and use `wait "$job"`. Call
`notice_close` before a bare `wait`, which also waits for the renderer.

## Python

```python
import cli_notice as notice

notice.info("Reading ", notice.path("data.csv"), " on ", notice.ref("main"))
notice.info("Job ", notice.detail(42), label="Queued")
notice.info("Job ", notice.detail(42), label="Working")
notice.warn("Retry at ", notice.time("09:30"))
notice.error("Missing entry for ", notice.date("2026-12-30"))
notice.ok("Saved ", notice.detail(12), " rows")
```

Put the extracted directory on `sys.path` when running from elsewhere.
Pass ordinary arguments or values marked with the role functions.
Use `notice.available()` to check for the executable. Threads share one
renderer. Forked processes start their own.

## Settings

Both bindings concatenate parts literally, including spaces, percent signs
and newlines. Each call waits for the reply and writes it to the caller's
current stderr. Export settings before the first call. Closing is optional.
Call `notice_close` or `notice.close()` to pick up changed settings on the
next message. Command flags take precedence over the environment.

| Variable | Flag | Choices | Default |
|---|---|---|---|
| `CLI_NOTICE_THEME` | `--theme` | line, badge, bar, block | line |
| `CLI_NOTICE_SCHEME` | `--scheme` | default, muted, deep, pastel, nexus | default |
| `CLI_NOTICE_BACKGROUND` | `--background` | auto (reads COLORFGBG), dark, light | auto |
| `CLI_NOTICE_COLOR` | `--color` | auto, always, never | auto |
| `CLI_NOTICE_DEBUG` | `--debug` | 1 enables debug messages | 0 |
| `CLI_NOTICE_PADDING` | `--padding` | left,right columns, each 0 to 255 | 1,1 |
| `CLI_NOTICE_LABEL_WIDTH` | `--label-width` | minimum label width in columns, 0 to 128 | 0 |
| `CLI_NOTICE_BOLD_LABELS` | `--bold-labels` | 1 makes line labels bold | 0 |
| `CLI_NOTICE_LABEL_ROLES` | `--label-roles` | comma-separated label=role pairs | none |
| `CLI_NOTICE_INFO_ACCENTS` | `--info-accents` | comma-separated label=color pairs | none |
| `CLI_NOTICE_NO_COLON` | `--no-colon` | 1 omits the label colon | 0 |
| `CLI_NOTICE_NO_HIGHLIGHT` | `--no-highlight` | 1 disables automatic value and divider highlighting | 0 |
| `CLI_NOTICE_NO_FILL` | `--no-fill` | 1 stops bar and block backgrounds at the text | 0 |

Automatic color requires terminal stderr and respects `NO_COLOR` and
`TERM=dumb`. Set `COLORTERM=truecolor` or `24bit` for RGB. Other terminals
get the nearest 256-color equivalents.

## Stream protocol v1

`cli-notice --stream` sends `ready/1` on stdout at startup. All fields
and replies, including the greeting, end in one NUL byte. Send UTF-8 fields
on stdin in this order.

1. Lowercase level, optionally followed in the same field by `:` and a label
   (for example `info:Working`). Only the first colon separates the level from the label.
   For an unprefixed line send `text`, `muted` or `heading` without a label.
   Next send the terminal flag (`1` if current stderr is a terminal, `0` otherwise).
2. Initial plain text, which may be empty.
3. Zero or more role and value pairs, followed by an empty role.

Each request is limited to 1 MiB including delimiters and 1,024 pairs.
Read one reply before sending the next request. It contains the rendered
message including its final newline, or an empty string for suppressed debug
output. Diagnostics go to stderr. Invalid frames end the process with an
error. Close stdin between requests to stop the renderer.
