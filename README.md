# cli-kit

[![Go Reference](https://pkg.go.dev/badge/github.com/mittwald/cli-kit.svg)](https://pkg.go.dev/github.com/mittwald/cli-kit)
[![Test](https://github.com/mittwald/cli-kit/actions/workflows/test.yml/badge.svg)](https://github.com/mittwald/cli-kit/actions/workflows/test.yml)

cli-kit is the plumbing for Go command-line tools: deciding whether a stream
is a terminal and may be painted, interactive pickers and prompts, tables
and structured output, live status lines and progress bars, credentials,
self-updates, shell completion, version information and AI clients.

Every package keeps output plain when it does not go to a terminal, so
pipes, files and tests see no escape sequences. Packages take their settings
as options; the only process-wide settings are the color mode and the
theme.

## Installation

```shell
go get github.com/mittwald/cli-kit
```

cli-kit supports Go 1.27 and newer on Linux, macOS and Windows. It is one
module: import only the packages you need, and only their dependencies are
compiled into your binary.

## Packages

| Package | What it does |
|---|---|
| [`ai`](ai/README.md) | OpenAI-compatible and Anthropic clients, streaming, structured replies, tool calls, media, model routing, retries and offline test providers |
| [`term`](https://pkg.go.dev/github.com/mittwald/cli-kit/term) | Terminal detection and size, the `--color` mode with `NO_COLOR` and `TERM=dumb`, visible text width, truncation, padding, word wrapping, OSC 8 hyperlinks and when to write them, 24-bit color detection, and untrusted output made safe to show |
| [`theme`](https://pkg.go.dev/github.com/mittwald/cli-kit/theme) | SGR styles, the scheme names (default, muted, deep, pastel, nexus) that pick colors across packages, styles parsed from user settings ("fg=white:bg=#aa0000:bold"), regular expression matches painted into painted text, rules that paint text in turn, the color roles the other packages paint with, unified diffs painted the way git paints them, painted JSON, and a stable color per name |
| [`pick`](https://pkg.go.dev/github.com/mittwald/cli-kit/pick) | Interactive list selection with filtering, views and ranges, per-row and in-cell painting, an adjustable look, switches, and line-edited text and secret input |
| [`tui`](https://pkg.go.dev/github.com/mittwald/cli-kit/tui) | Full-screen terminal applications from widgets: lists and tables that filter as you type, with colored tags and flags in the gutter, text fields and editors, date and time fields, calendars, switches, radio buttons, check lists, forms, dialogs and menus, panels with title bars, tabs and pages, a key legend, a help screen, title and status bars, large headings, spinners, shimmering text and gliding progress bars, themes by scheme for dark and light terminals, with a headless driver for tests |
| [`live`](https://pkg.go.dev/github.com/mittwald/cli-kit/live) | Blocks of lines redrawn in place, detail/result output separation, and cursor and terminal restore on exit, panic and signals |
| [`spinner`](https://pkg.go.dev/github.com/mittwald/cli-kit/spinner) | Six looping animations, custom frames and a single-line status indicator |
| [`bigtext`](https://pkg.go.dev/github.com/mittwald/cli-kit/bigtext) | Terminal headings with eight fonts, optional reveals and looping color effects |
| [`progress`](https://pkg.go.dev/github.com/mittwald/cli-kit/progress) | A gradient progress bar with a stall countdown that steps aside for log lines |
| [`table`](https://pkg.go.dev/github.com/mittwald/cli-kit/table) | Tables in plain, framed and Markdown styles, and CSV/TSV records, with columns painted by style and pattern, a palette users can change through the environment, and spreadsheet formulas escaped on request |
| [`format`](https://pkg.go.dev/github.com/mittwald/cli-kit/format) | An `--output` flag value, JSON/YAML writers driven by the same struct tags, ages compact ("3h", "5mo") and in words ("3 hours ago"), and timestamps as APIs write them |
| [`ics`](https://pkg.go.dev/github.com/mittwald/cli-kit/ics) | An RFC 5545 iCalendar writer and bank holiday importer |
| [`secret`](https://pkg.go.dev/github.com/mittwald/cli-kit/secret) | Credentials from flags, files, environment, stdin, the OS keyring or a hidden prompt |
| [`redact`](https://pkg.go.dev/github.com/mittwald/cli-kit/redact) | Known secrets and recognizable credentials removed from text before it is logged, with the standard library only |
| [`selfupdate`](https://pkg.go.dev/github.com/mittwald/cli-kit/selfupdate) | Self-updates from GitHub Releases or a GitLab package registry, checked against the release's checksums file and, optionally, its minisign signature |
| [`cobrax`](https://pkg.go.dev/github.com/mittwald/cli-kit/cobrax) | Cobra helpers: `--color` and other auto/always/never flags, enum flags, deprecated flag spellings as hidden aliases, hardened, cached and prefix-filtered shell completion with an optional `--install` or a script written to a path, version command |
| [`fsx`](https://pkg.go.dev/github.com/mittwald/cli-kit/fsx) | Files replaced atomically with a chosen mode, refusing a symbolic link in their place |
| [`browser`](https://pkg.go.dev/github.com/mittwald/cli-kit/browser) | A web page opened in the user's browser, http and https URLs only, without a shell |
| [`notice`](https://pkg.go.dev/github.com/mittwald/cli-kit/notice) | Error, warning, info, OK and debug lines in line, badge, bar or block themes, with colors for dark and light terminals, colored values and patterns, made plain and redacted |
| [`logx`](https://pkg.go.dev/github.com/mittwald/cli-kit/logx) | A `log/slog` handler writing plain, redacted lines for `--verbose` |
| [`clipboard`](https://pkg.go.dev/github.com/mittwald/cli-kit/clipboard) | Text copied to the system clipboard through the platform's helper commands, without cgo |
| [`buildinfo`](https://pkg.go.dev/github.com/mittwald/cli-kit/buildinfo) | Version, commit and date from `-ldflags` or the Go build information |

## Examples

Run `make demo` in the checkout to open the demo menu. Type a command
name to filter, press **Tab** to switch categories and **Enter** to run a
demo. Leaving a demo returns to the menu. **Esc** exits the menu. When
redirected, the command prints grouped help instead.

After an input demo prints a result, choose **Try again** to repeat it or
**Demo menu** to browse the demos. **Esc** returns to the menu or exits a
directly launched demo. Redirecting the output skips these buttons.

| Command | What to try |
|---|---|
| `make demo ARGS=inputs` | Browse every input in nine tabs with live values |
| `make demo ARGS="inputs --inline"` | Answer all 26 prompts at the terminal cursor and see a summary |
| `make demo ARGS=pick` | Choose an API release inline, then enter a note and a hidden token |
| `make demo ARGS="pick --tui"` | Browse the same releases in **all**, **stable** and **preview** tabs |
| `make demo ARGS=--help` | List the individual demos and their command names |

Press **F4** in the menu to choose the starting theme for demos that
support schemes. The full-screen demos and interactive inline prompts
also accept `--theme` and switch schemes with **F4** on color terminals.
The inline walkthrough keeps the selection between questions. In your
own prompts, set `ThemeCycle: &scheme` in the `pick` options to opt in.

In `pick --tui`, use **F7/F8** to switch tabs, **/** to filter and
**Enter** to choose a release. Enter a note and a dummy token, then
press **Ctrl+S** to finish or **Esc** to return to the list. Neither
variant deploys anything. Use **F1** in full-screen demos for contextual
help. Individual commands also run directly without a checkout.

```shell
go run github.com/mittwald/cli-kit/examples/demo@latest
go run github.com/mittwald/cli-kit/examples/demo@latest inputs --inline
go run github.com/mittwald/cli-kit/examples/demo@latest pick
go run github.com/mittwald/cli-kit/examples/demo@latest tui --theme deep
go run github.com/mittwald/cli-kit/examples/demo@latest datetime
```

### Color and terminal

```go
cobrax.AddColorFlag(root, "when to use color: auto, always or never")
links := cobrax.AddModeFlag(root, "links", "when to make links: auto, always or never")
cobrax.AddFlagAlias(root, root.PersistentFlags(), // the old spelling, hidden, with a note
	cobrax.FlagAlias{Old: "no-links", New: "links", Value: "never"})

if term.Colored(os.Stdout) {
	fmt.Println(theme.Active().Success.Paint("done"))
}
width := term.Columns(os.Stdout, 80)
fmt.Println(term.Truncate(longLine, width))

th := theme.Active().For(os.Stdout) // theme.Plain where stdout takes no color
fmt.Print(th.PaintDiff(term.Plain(diff))) // a diff from elsewhere: made plain first
fmt.Println(term.Sanitize(jobLog))        // its colors kept, every other escape gone
fmt.Println(term.PlainLine(name))         // one line, no escape sequence, no color
fmt.Println(th.PaintJSON(string(data)))   // JSON from encoding/json: keys, strings, numbers, literals
author := th.Hashed(name)                 // the same color for the same name, on every run
if term.ShouldLink(links.Mode(), os.Stdout) {
	fmt.Println(term.Hyperlink(url, term.PlainLine(name)))
}
style, ok := theme.ParseStyle(os.Getenv("EXAMPLE_COLOR_ERROR")) // "red:bold", "245", "bg=#aa0000"
fmt.Println(style.For(os.Stdout).PaintMatches(line, errorPattern)) // the line keeps its own colors
```

### Tables and structured output

```go
var out format.Format
root.PersistentFlags().VarP(format.NewValue(&out, format.Text, nil), "output", "o",
	"output format: "+format.Default.String())

if out.IsStructured() {
	return format.Write(os.Stdout, out, items) // json tags drive JSON and YAML alike
}
t := table.New(os.Stdout, []string{"Name", "Status"},
	table.UppercaseHeaders(), table.WithStyle(table.Rounded), table.WithFormat(out))
for _, item := range items {
	t.Append(item.Name, item.Status)
}
return t.Render()
```

### Picking from a list

```go
i, err := pick.Select(os.Stdin, os.Stderr, pick.Options{
	Title:   "Deploy which version of %s?",
	Subject: "api",
	Items: []pick.Item{
		{Cells: []string{"1.4.2", "latest"}, Action: "deploy"},
		{Cells: []string{"1.4.1", "current"}, Muted: true},
	},
})
switch {
case errors.Is(err, pick.ErrNotATerminal):
	// Not interactive: ask for a --version flag instead.
case errors.Is(err, pick.ErrAborted):
	return nil // Esc or Ctrl-C
}

token, err := pick.Input(os.Stdin, os.Stderr, pick.InputOptions{Prompt: "Token: ", Secret: true})
```

Type to filter, arrows and paging keys to move, Enter to choose. Lists can
offer views (Tab), ranges, typed answers and per-column truncation; see the
package documentation. Text handed to a prompt is shown as plain text, so a
name from elsewhere cannot carry an escape sequence to the terminal, and the
terminal is restored when the prompt ends, also by a signal.

### Input reference

Use `tui` for widgets in a full-screen application and `pick` for a prompt
at the terminal cursor. Constructors in the middle column belong to `tui`.

| Input | TUI | Inline |
|---|---|---|
| Single-line text | `NewInput()` | `pick.Input` |
| Password | `NewInput().SetSecret(true)` | `pick.Input` with `Secret` |
| Multiline text | `NewTextArea()` | `pick.TextArea` |
| Number | `NewNumberInput` | `pick.Number` |
| Age or duration | `NewAgeInput` | `pick.Age` |
| Date, time, or both | `NewDateTimeInput` | `pick.DateTime` |
| Date, time, or combined range | `NewDateTimeRangeInput` | `pick.DateTimeRange` |
| Punch browser | `NewTimeline` | `pick.SelectPunch` |
| Editable work periods | `NewTimelineInput` | `pick.Timeline` |
| Calendar | `NewCalendar` | `pick.Calendar` |
| Calendar range | `NewCalendar` with `SetRange` | `pick.CalendarRange` |
| Checkbox | `NewCheckbox` | `pick.Checklist` with one box |
| Switch | `NewSwitch` | `pick.Toggles` |
| Radio group | `NewRadioGroup` | `pick.Radio` |
| Checklist | `NewCheckList` | `pick.Checklist` |
| Dropdown | `NewSelect` | `pick.Select` |
| List or table | `NewList` | `pick.Select` |
| Choose or type | `NewSelectOrType` | `pick.SelectOrType` |
| Choose several or type | `NewSelectManyOrType` | `pick.SelectManyOrType` |
| Contiguous rows | `NewList` with `SetRangeMode(true)` | `pick.SelectRange` with `Range: true` |
| Action buttons | `NewButton` | `pick.Buttons` |
| Yes/no confirmation | `app.Confirm` | `pick.Confirm` |

Run `make demo ARGS=inputs` for the TUI playground. **F7** and **F8**
change pages, **Alt+1** through **Alt+9** jump directly to a page and
**Tab** moves between fields. Each page keeps its values.

| Tabs | Inputs |
|---|---|
| Project, Tags, Days | Choose or type one or many values and select a contiguous range |
| Form | Task with presets, password, CPU, retention and multiline notes |
| Options | Checkbox, switch, radio group, checklist and dropdown |
| Dates | Date, time and combined fields, each with a matching range |
| Calendar | A single day and an inclusive range. **F3** cycles views |
| Timeline | **F5** switches between punches and editable periods. **F3** changes layout |
| Actions | Service table, action buttons and a confirmation dialog |

On **Project** and **Tags**, type to filter,
then select a matching option or the **+** row to use your own text.
For multiple choices, **Space** marks a row and **Ctrl+U** clears the
search without dropping marks. Use `Values()` for all chosen labels or
`Chosen()` for original indexes and custom strings separately.

On the **Days** page, press **Enter** or **Space** to anchor a range.
Move in either direction and press again to confirm. `Range()` returns
the original endpoint indexes. `Marked()` returns the visible items
between them, including both endpoints. **Esc** clears the range.

Run `make demo ARGS="inputs --inline"` to walk through the same categories
in order. Each answer appears before you choose **Next**, **Try again**
or **Demo menu**. The final **Summary** shows the last answer to each
question. **Enter** accepts
each endpoint of a date or time range. **Ctrl+S** or **F10** accepts the
whole timeline. Use a dummy password. The summary never prints its value.
The last action and confirmation are examples and have no external effect.
In multiline text, **Enter** adds a line and **Ctrl+S** or **F2** saves.
`pick.Confirm` defaults to No. **Esc** returns `pick.ErrBack` so the
caller can distinguish cancellation from a negative answer.

### Text fields

The **Project** field in `make demo ARGS=tabs` starts locked. Type or paste
to replace its value, or press **Enter** to edit the existing text.
**Enter** saves and locks the field again. **Esc** restores the original
text, including after a preset selection. Leaving the field saves a valid
edit and discards an invalid one.

```go
project := tui.NewInput().SetReadOnly(true).SetTypeToEdit(true).
    SetHint("Type a name or choose one with F2").
    SetPresets("Atlas", "Beacon", "Orion")
project.SetValue("Atlas")

name, err := pick.Input(os.Stdin, os.Stderr, pick.InputOptions{
    Prompt: "Project", Value: "Atlas", ReadOnly: true, TypeToEdit: true,
    Hint: "Choose or type a name", Presets: []string{"Atlas", "Beacon", "Orion"},
})
```

With direct typing off, **e** and **i** also unlock the field. With it
on, both letters start a replacement. **F2**, **Alt+Down**, **Shift+Down**
and **Ctrl+Down** open presets. **Space** opens them while locked and
inserts a space while editing. Presets are optional and hidden on secret
fields. The inline prompt keeps its single-line layout by default.

### Tabbed panels

Run `make demo ARGS=tabs` to edit a time entry on **Details** and
**Schedule**. **Review** shows the values and the total time worked.
Press **F7** for the previous page, **F8** for the next and **F4** to
cycle themes. The demo binds these page shortcuts for terminals such as
Ptyxis that may intercept other tab keys.

Each tab has a stable name, a visible title and a widget. Use a form or
a box to group several fields and labels on one page.

```go
tabs := tui.NewTabs()
tabs.AddTab("general", "General", tui.NewForm().Add("Name", tui.NewInput()))
tabs.AddTab("limits", "Limits", tui.NewForm().Add("Hours", tui.NewNumberInput(8)))
tabs.AddTab("help", "Help", tui.NewLabel("Hours per working day", ""))
tabs.Keymap().Bind("previous tab", tabs.Previous, "f7")
tabs.Keymap().Bind("next tab", tabs.Next, "f8")
app := tui.New(tui.NewPanel("Settings", tabs), tui.WithMouse())
```

**Tab** and **Shift+Tab** move through the tab bar and visible fields.
With the bar focused, use **Left** and **Right** to browse pages, then
**Enter** or **Down** to return to the page's last focused field.
You can also click a title or scroll over the bar.

**Ctrl+Tab** and **Ctrl+Shift+Tab** switch pages from a field. The TUI
requests extended key reporting while it runs. If your terminal intercepts
those keys or sends plain Tab, try **Ctrl+PageDown** and **Ctrl+PageUp**
or jump directly with **Alt+1** through **Alt+9**. In tmux, check that
the server option `extended-keys` is set to `on` and that the outer
terminal passes the shortcut through.
Each page keeps its values. Use `tabs.Show("limits")` to switch from code
and `tabs.Current()` to read the active name.

### Number and age fields

Run `make demo ARGS=number` to size a group of instances and see the
totals change. For a single inline prompt, try
`make demo ARGS="number --inline --prompt Memory --value 2 --min 0 --max 8 --step 0.25 --unit GiB"`.

```go
memory := tui.NewNumberInput(2).SetBounds(0, 8).SetStep(0.25).SetUnit("GiB")
form := tui.NewForm().Add("Memory", memory)

value, err := pick.Number(os.Stdin, os.Stderr, pick.NumberOptions{
    Prompt: "Memory per instance", Value: 2, Min: 0, Max: 8, Step: 0.25, Unit: "GiB",
})
```

The step controls the displayed precision. With a step of `0.25`, the
field shows `2.00 GiB`. Type to replace the number or use Left and Right
to edit it. A dot or comma works as the decimal separator. Typed values
may fall between steps but must fit the precision and inclusive bounds.
The unit stays outside the editable text.

Up and Down move one step, Page Up and Page Down move ten. Home and End
jump to the limits when the number is formatted. In the TUI you can
also scroll the wheel or click the minus and plus controls.

#### Ages

The retention field in `make demo ARGS=number` edits an elapsed duration.
Use **F5** for compact or long text, **F6** for the number of visible
units and **F7** to step by seconds, minutes, hours or days. For a single
prompt, try `make demo ARGS="age --step 15m --format long --units 2"`.

```go
day := 24 * time.Hour
age := tui.NewAgeInput(26*time.Hour + 30*time.Minute).
    SetBounds(0, 30*day).SetStep(15*time.Minute).
    SetFormat(tui.AgeLong).SetMaxUnits(2).
    SetHint("Keep backups for").SetPresets(day, 7*day, 30*day)

duration, err := pick.Age(os.Stdin, os.Stderr, pick.AgeOptions{
    Prompt: "Retention", Value: day, Max: 30*day, Step: time.Hour,
    Format: pick.AgeCompact, MaxUnits: 2, Presets: []time.Duration{day, 7*day, 30*day},
})
```

The field shows `1 day, 2 hours` or `1d 2h` for the first example. The
underlying value keeps the extra 30 minutes. Left or Right reveals all
parts for editing. A unit limit of zero shows every nonzero part.

Press **Tab** to format a typed age in place. For example, `2d4h` becomes
`2d 4h` in compact mode. In a form, press **Tab** again to move on.
In an inline prompt, press **Enter** to submit.

You can also type `90 minutes` or `1.5h`. A bare number uses the largest
of days, hours, minutes or seconds that divides the step evenly. With a
15-minute step, typing `30` means 30 minutes. Ages use nonnegative whole
seconds, with fixed 24-hour days, 30-day months and 365-day years.

#### Presets, hints and read-only editing

Both controls accept optional suggestions. For example,
`disk.SetUnit("GiB").SetPresets(10, 50, 100)` offers three storage sizes
and still accepts other valid values. Clear the dropdown with
`SetPresets()`. In inline options, use `Presets: []float64{10, 50, 100}`
for a number or a slice of durations for an age.

**F2**, **Alt+Down**, **Shift+Down**, **Ctrl+Down**, **Space** on a
formatted value or a click on **▾** opens the dropdown. Enter chooses
the highlighted value. Esc closes the list without changing the field.

Use `SetHint("Shared storage")` for text below a field and
`SetReadOnly(true)` to lock it. Arrows move between locked fields.
**Enter**, **e**, **i** or a preset shortcut starts editing. Enter saves
and locks again. Esc restores the original value. `SetTypeToEdit(true)`
also lets a digit, sign or decimal separator start a replacement.
Inline options have matching `Hint`, `ReadOnly` and `TypeToEdit` fields.
Try **F8** in the full-screen demo or start with
`make demo ARGS="number --inline --prompt Storage --read-only --unit GiB --step 1 --max 100 --presets 10,50,100 --hint='Shared storage'"`.

### Date and time fields

For a single inline prompt, run `make demo ARGS="datetime --inline"`.
The question appears above the input. The field matches the calendar's
width and keeps that width after you change views with F3 and close the
dropdown. The prompt clears itself on exit. The demo prints the chosen
timestamp to standard output in RFC 3339 format.

```go
when, err := pick.DateTime(os.Stdin, os.Stderr, pick.DateTimeOptions{
    Prompt: "When?", Format: pick.DateDMY, Calendar: pick.CalendarTwoMonths,
})
```

The default edits both date and time. Set `Mode` to `pick.DateOnly` or
`pick.TimeOnly` for one part. F2 opens the calendar. Enter chooses a day,
then Enter submits the field. Esc closes the calendar or cancels the prompt.
Cancellation matches `pick.ErrAborted`.

Run `make demo ARGS=datetime` to try the three linked fields and the
date, time and date-time ranges. **F4** cycles themes, **F5** cycles date
formats, **F6** toggles day counts below ranges and **F7** toggles examples.
All four work while the calendar is open. Both demos accept `--theme`. Try
`make demo ARGS="datetime --inline --theme pastel"` for lavender selection
and sky-blue calendar highlights. Type or paste to replace a value.
Enter accepts the preview and Esc
discards it. In a combined field, typing just a time keeps the selected
date, and typing just a date keeps the time.

#### Hints and examples

Examples start hidden. Press **F7** in either demo to toggle them.
To start with both a hint and examples, try
`make demo ARGS="datetime --range time --hint='Local time' --examples"`.

Single fields and ranges display the hint before any examples. Range
counts appear first when enabled. Built-in examples follow the input
mode and date format.

```go
day := tui.NewDateTimeInput(tui.DateOnly, now).SetHint("Due date").SetShowExamples(true)
day.SetHint("") // Keep the examples.
hours := tui.NewDateTimeRangeInput(tui.TimeOnly, now).SetHint("Local time").SetShowExamples(true)
hours.SetShowExamples(false) // Keep the hint.
```

In `pick.DateTimeOptions` or `pick.DateTimeRangeOptions`, use
`Hint: "Local time"` and `ShowExamples: true` independently or together.
Set `AllowExampleToggle: true` to enable **F7**.

#### Read-only until editing

Press **F8** in the full-screen demo to toggle read-only mode. Start
locked with `make demo ARGS="datetime --read-only"` or
`make demo ARGS="datetime --range date --read-only"`. In code, use
`field.SetReadOnly(true)` on a date, time or range input, or set
`ReadOnly: true` in either inline prompt's options.

The demos also enable direct entry. In your app, use
`field.SetReadOnly(true).SetTypeToEdit(true)` or set both `ReadOnly` and
`TypeToEdit` in the inline options. A letter, digit, `+`, `-`, `/` or
`.` starts a replacement with that character. Try `31.12`, `tomorrow`,
`in 2 days` or `9am..5pm`. Leave `TypeToEdit` off to keep other letter
shortcuts available while the field is locked.

- While locked, **↓** or **→** moves to the next field and **↑** or
  **←** moves to the previous one, following Tab order.
- **Enter**, **e** or **i** starts editing the focused control.
- **F2**, **Alt+Down**, **Shift+Down**, **Ctrl+Down** or **Space** starts
  editing and opens the calendar. F2 also unlocks time-only fields.
- **Enter** in the calendar picks dates and returns to the editable field.
  **Esc** closes the calendar and restores the previous lock state.
- **Enter** in the field saves and locks it again, or submits an inline
  prompt. **Esc** undoes the edit. For a range, Tab moves between
  endpoints and Enter or Esc applies to both.
- Leaving the control locks it again, keeping valid changes and reverting
  incomplete or invalid edits. Locked fields still take focus with Tab.

```go
now := time.Now().Truncate(time.Minute)
when := tui.NewDateTimeInput(tui.DateTime, now).SetCalendar(tui.CalendarTwoMonths)
day := tui.NewDateTimeInput(tui.DateOnly, now)
clock := tui.NewDateTimeInput(tui.TimeOnly, now)
form := tui.NewForm().Add("When", when).Add("Date", day).Add("Time", clock)
form.OnSubmit = func() { save(when.Value(), day.Value(), clock.Value()) }
```

Choose a numeric date format per field or standalone calendar with
`day.SetDateFormat(tui.DateDMY)` or `cal.SetDateFormat(tui.DateDMY)`.
Try `make demo ARGS="datetime --date-format MM/DD/YYYY"`.

| Go setting | Demo `--date-format` | December 31, 2026 | Input `3/4` |
|---|---|---|---|
| `tui.DateISO` (default) | `YYYY-MM-DD` | `2026-12-31` | April 3 |
| `tui.DateDMY` | `DD.MM.YYYY` | `31.12.2026` | April 3 |
| `tui.DateMDY` | `MM/DD/YYYY` | `12/31/2026` | March 4 |

Arrow keys and mouse clicks follow the displayed order. ISO and dotted
dates work in every mode. Dotted dates always put the day first.

| Input | Try typing |
|---|---|
| Date | `2028-02-29`, `20280229`, `3.12.`, `3/12/26`, `24 Dec`, `3. März` |
| Relative day | `today`, `gestern`, `morgen`, `Fr.`, `next Tue`, `last Monday`, `+2w`, `-1mo`, `in 3 days` |
| Clock | `905`, `14:30`, `2:30 pm`, `9:15:30`, `noon`, `now`, `+90m`, `in 30 Minuten` |
| Both | `tomorrow 9am`, `Freitag um 14:30`, `+2w 0930`, `2028-02-29T08:15` |

Missing years and bare weekdays resolve to the next occurrence, including
today. `next` and `last` exclude
today. The reference time fixes what “today” means. Pasted RFC 3339
timestamps convert to the reference time zone. Use
`tui.ParseDateTime(text, mode, now)` outside a form, or
`tui.DateMDY.ParseDateTime(text, mode, now)` for month-first slash dates.

| Keys | In the field | In the calendar |
|---|---|---|
| ← / → | Select a part or move the text cursor | Move one day |
| ↑ / ↓ | Increase or decrease the selected part | Move one week |
| PgUp / PgDn | Previous or next month | Previous or next month |
| Shift + PgUp / PgDn | Previous or next year | Previous or next year |
| F2 | Open the calendar | Cancel |
| Alt + ↓ / Shift + ↓ / Ctrl + ↓ | Open the calendar | |
| F3 | | Cycle through two months, one month, one week and one line |
| Home / End | First or last part | Monday or Sunday |
| Tab | Complete typed text in place. Once formatted, move to the next field. | |
| Enter / Esc | Accept or revert an edit | Choose or cancel |

The calendar starts weeks on Monday. Color marks today and a filled cell
shows the selection. Press `t` to jump to today. With `tui.WithMouse()`,
click a day to choose it or scroll with the wheel. For a standalone
picker, use `tui.NewCalendar(view, now)` with
`tui.CalendarTwoMonths`, `tui.CalendarMonth`, `tui.CalendarWeek` or
`tui.CalendarLine`. The two months stack on narrow screens when space allows.

#### Ranges

| Inline demo | Try typing |
|---|---|
| `make demo ARGS="datetime --range date"` | `Mon..Fri`, `today..+6d` |
| `make demo ARGS="datetime --range time"` | `9am..5pm`, `14:30..+90m` |
| `make demo ARGS="datetime --range datetime"` | `tomorrow 9am..11am`, `Fri 23:30..+2h` |

Type or paste both endpoints into the first field with `..` or `-`
between them. Try `Mon-Fri`, `9am-5pm`, `tomorrow 9am-11am` or
`2026-12-31-2027-01-03`. ISO dates and negative offsets keep their
hyphens. Use `..` when a dash could also introduce a time zone offset.
You can also edit them separately. Enter advances from start to end, then
submits. An offset in the end field counts from the start. Time-only ranges
stay within one day. Choose date-time for an overnight interval.

Both date fields share **one calendar**. Click either dropdown arrow or
press F2 from either endpoint. Browse freely while the existing range
stays highlighted. Press **Space** on either end of the new range.
Use the arrows or PgUp/PgDn to extend the highlight in either direction.
Press **Space** again to lock the other endpoint and browse without
changing the selection. A third **Space** starts over at the cursor.
**Enter** applies the highlighted range, preserves the clock times and
returns focus to the field that opened the calendar. **Esc** cancels the
edit. With mouse support enabled, click the first and last days. Both
days are included.

The calendar shows total days and workdays as you move. Narrow views
abbreviate these as `d` and `wd`. Workdays are Monday through Friday,
excluding any bank holidays you supply. Holidays use the weekend color
and remain selectable. No regional calendar is assumed.

To keep counts visible below a date or datetime range, use
`field.SetShowDayCounts(true)` in a TUI or `ShowDayCounts: true` in
`pick.DateTimeRangeOptions`. Set `AllowDayCountToggle: true` to enable
**F6** in an inline prompt. Both demos enable **F6** and show counts by
default. Pass `--no-counts` to start with the extra text hidden.
Calendar counts stay visible.

Try `make demo ARGS="datetime --range date --holidays holidays.ics"`.
The full-screen demo takes the same flag. Supply a local `.ics` calendar
of individual all-day events or a text file with one `YYYY-MM-DD` date
per line. Text files allow blank lines and `#` comments. Expand recurring
holidays into individual events before importing. An all-day `DTEND` is
exclusive, so an event from December 25 to December 27 covers December
25 and 26.

```go
start, end, err := pick.DateTimeRange(os.Stdin, os.Stderr, pick.DateTimeRangeOptions{
    Prompt: "Travel dates", Mode: pick.DateOnly, Calendar: pick.CalendarTwoMonths,
})
```

In a TUI, add `tui.NewDateTimeRangeInput(tui.DateOnly, now)` to a form.
Use `SetValue(start, end)` to initialize both endpoints and `Value()` to
read them after validation. For a calendar alone, call
`cal.SetRange(start, end)` and read `cal.Range()` on selection.
`cal.DayCounts()` returns the total and workday counts. Pass dates from
`ics.ReadHolidays(reader)` or your own `[]time.Time` to
`field.SetHolidays(dates...)`, `cal.SetHolidays(dates...)` or the
`Holidays` option on either inline prompt.

### Timelines

Use `tui.NewTimeline` to browse punches or `tui.NewTimelineInput` to edit
the same day as work periods. Both take alternating in and out times in
strictly increasing order, at whole minutes on one day in one location.

```go
day := time.Date(2026, 12, 14, 0, 0, 0, 0, time.Local)
punches := []time.Time{
    day.Add(8 * time.Hour), day.Add(12 * time.Hour),
    day.Add(13 * time.Hour),
}
editor := tui.NewTimelineInput(punches, day.Add(15*time.Hour)).SetHorizontal(true)
work, breaks := editor.Totals() // 6h of work, 1h of breaks
```

The reference time counts an unmatched final punch as running. Pass
`time.Time{}` to show a missing end and leave that period out of the
total. `SetReference` updates the clock. A completed day ignores it.
`Totals` measures elapsed time across daylight-saving changes.

`SetRanges` switches views. In the browser, `OnSelect` receives the
zero-based punch index on Enter or Space. In the editor, `OnChange`
receives a copy after each valid change, including undo. Check `Err()`
before accepting `Value()`. To add or remove punches, replace the day
with `SetValue`. Use `SetTypeToEdit(true)` to allow direct typing and
pasting while locked. Paste a pair such as `8:30..12:00` into a start
field to change both endpoints together.

Run `make demo ARGS=timeline` to explore a sample day. The vertical view
gives every punch equal space. Press **V** for a horizontal strip where
longer intervals take more space. The arrows select a punch and show
the exact times even when labels are too close to fit. **F4** cycles
through themes. Start with a specific theme by running
`make demo ARGS="timeline --theme pastel"`.

Press **R** to switch between read-only punches and editable ranges.
Use **Enter** to edit, **Tab** to move between endpoints, **Enter** to
keep the change or **Esc** to undo it. Breaks follow the gaps between
periods. **M** switches the final interval between running and missing
its end punch. Only a running interval counts toward the sample clock
at 15:20. Edits stay in memory until you quit with **Q**.

To open the range editor with the strip already visible, run
`make demo ARGS="timeline --horizontal --ranges"`.

For inline use, pass `pick.TimelineOptions{Punches: punches, Reference: now}`
to `pick.SelectPunch` for an index or `pick.Timeline` for a new slice of
edited times. Try `make demo ARGS="timeline --inline"` or add `--ranges`
to edit. **F3** changes the layout. **Ctrl-S** or **F10** accepts the
whole day. **Esc** undoes an active edit or cancels the prompt.

### Spinners and large headings

Run `make demo ARGS=spinners` to compare all nine animations. Space pauses
or resumes them. Use C to cycle color presets, F to toggle fading, `+` and
`-` to change the character count, and 0 to reset widths. S changes speed,
F4 cycles themes, F5 cycles fonts and G toggles the heading gradient.

```shell
make demo ARGS="spinners --inline wave"
make demo ARGS="spinners --inline wave --count 12 --preset rainbow --fade"
make demo ARGS="spinners --inline bounce --colors 208"
make demo ARGS="spinners --inline arrows --speed 0.5 --fade"
make demo ARGS="spinners --preset police --count 8"
make demo ARGS="spinners --preset fire --count 12 --fade"
make demo ARGS="bigtext --demo ACADEMY"
make demo ARGS="bigtext --loop fire --colors 63,81,195 --speed 1.5"
make demo ARGS="bigtext --intro dissolve --loop fire --duration 5s ACADEMY"
make demo ARGS="bigtext --font compact 12:34"
```

For work with no known total, start the spinner on the stream that shows
status messages. Keep that terminal free of other output until the spinner
stops. A pipe or file receives only the final message.

```go
s := spinner.Start(os.Stderr, "Downloading", spinner.Options{Animation: spinner.Bars})
defer s.Stop()
// Download the archive.
s.SetText("Checking the archive")
// Check the download.
s.Finish("Archive ready")
```

Each spinner follows the active theme by default. Choose a color preset
with `WithPreset` or pass one or more styles to `WithColors`. A single
style colors the whole frame, including both sizes of dot in Bounce.
Use `spinner.Plain` to leave the frame unstyled. Fading is off by default.
With fading enabled, the moving highlight stands out as the surrounding
colors blend into the terminal background. Fully faded cells disappear
without moving the label. Bounce and Scan keep the
brightest part of the trail close to the moving marker even on long tracks.

Fades use the background of the style or enclosing TUI surface. To supply
a background explicitly, use `WithBackground(theme.BgRGB(36, 40, 50))`,
`SetBackground` on a TUI spinner, or `bigtext.Animation.Background`.
With no color supplied, the TUI queries the terminal once using OSC 11.
Inline animations and terminals without a reply use `COLORFGBG` if
available, falling back to black. Inline output leaves stdin untouched.

```go
wave := spinner.Wave.WithCount(12).WithPreset(spinner.Rainbow).WithFade(true)
bounce := spinner.Bounce.WithColors(theme.Fg256(208))
```

The same settings work on TUI widgets through `SetCount`, `SetPreset`,
`SetColors` and `SetFade`. Dots and Orbit stagger their glyphs. Each bar
follows its own rhythm. Bars and Wave need at least two cells, Bounce
and Scan at least three. Counts below the minimum round up, and zero
restores the default size.

| Spinner | Default cells | Theme colors |
|---|---:|---|
| Dots | 1 | Accent |
| Orbit | 1 | Info |
| Bars | 3 | Success |
| Wave | 4 | Info and accent |
| Bounce | 5 | Accent and muted |
| Scan | 5 | Warning and muted |
| Squares | 4 | Info and muted |
| Slants | 5 | Success and muted |
| Arrows | 6 | Accent and muted |

The scrolling windows follow the [tui-spinner demo](https://github.com/sorinirimies/tui-spinner).
Squares scrolls two filled cells, Slants and Arrows three. Each keeps at
least one open cell as the window wraps around.

The demo accepts `--preset theme`, `mono`, `plain`, `rainbow`, `police`,
`aurora` or `fire`. Use `--colors 208,244` for custom colors.

Use `spinner.New(100*time.Millisecond, "[. ]", "[ .]")` for custom frames.
In a block you already redraw, call `animation.Frame(time.Since(start))`.
In a TUI, the application drives the animation.

```go
heading := tui.NewBigText("Deploy").SetGradient(tui.MittwaldGradient...)
status := tui.NewSpinner("Waiting for a worker").SetAnimation(spinner.Orbit)
app := tui.New(tui.VBox(tui.Fit(heading), tui.Fit(status)),
    tui.WithBusySpinner(spinner.Bars))
```

`bigtext.Render` returns plain rows. `bigtext.Write` prints them using
separate face and shadow colors, respecting the output's color mode.

```go
err := bigtext.Write(os.Stdout, "Academy", bigtext.Options{},
    theme.Fg256(208), theme.Fg256(130))
```

Run `make demo ARGS=bigtext` to try the fonts and animations.
Passing text or `--duration` prints a standalone heading. Use
`make demo ARGS="bigtext --demo ACADEMY"` to preview your own text interactively.
Press F5 to change fonts, I for the intro, L for the loop, C for colors
and S for speed. R replays the intro, Space pauses or resumes, and F4
switches themes. Both demos accept `--speed 0.5` for half speed or
`--speed 2` for double speed.

| Rows | Fonts |
|---:|---|
| 7 | `Large` double-width blocks, `Matrix` dot matrix |
| 6 | `Banner` with a double-line shadow (default) |
| 5 | `Solid` block letters |
| 4 | `Block` half blocks, `Compact` quarter blocks |
| 3 | `Mini` condensed solid letters |
| 2 | `Dots` braille |

Set `Options.Width` and `Options.Height` to limit the available space.
Headings switch to smaller lettering when space runs out. Printable ASCII
and German umlauts render in capitals. Other scripts keep their original
text on one line.

Headings are static by default. Choose a one-time intro with `wipe`,
`split`, `dissolve` or `fade`. Follow it with a continuous `shine`,
`breathe`, `rainbow`, `aurora` or `fire` loop. Either effect works on its
own. Use `none` to turn it off.

Pass `--colors 63,81,195` or comma-separated hex colors to customize the
palette. Fire reads the colors from coolest to hottest. A single color
varies in brightness. Use `WithColors` on an animation or `SetColors`
on a widget. Pass no colors to restore the preset.

```go
heading := tui.NewBigText("Deploy").SetFont(bigtext.Solid).
    SetIntro(bigtext.Split).SetLoop(bigtext.Shine).
    SetColors(theme.Fg256(81), theme.Fg256(195)).SetSpeed(1.5)
```

Use `heading.Replay()` to repeat the intro and `heading.SetActive(false)`
to pause. For custom timing, pass a `bigtext.Animation` to
`heading.SetAnimation` or play it directly on a terminal.

```go
anim := bigtext.Animation{
    Intro: bigtext.Wipe, IntroDuration: 600 * time.Millisecond,
    Loop: bigtext.Fire, Period: 2 * time.Second, Speed: 1.5,
}.WithColors(theme.Fg256(63), theme.Fg256(81), theme.Fg256(195))
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()
err := anim.Play(ctx, os.Stdout, "Deploy", bigtext.Options{}, "", "")
```

`Play` leaves the complete heading on screen when the intro finishes
or the context ends. With a loop it runs until cancellation. Pipes and
terminals with animations disabled get one static heading immediately.

### Live output and progress

```go
defer live.InstallSignalRestore()() // never leave the cursor hidden

bar := progress.New(os.Stderr, progress.Options{})
logger := log.New(bar.Writer(os.Stderr), "", 0) // log lines step around the bar
bar.Start(len(steps), 30*time.Second)
for _, step := range steps {
	bar.Advance(step.Name)
	done := bar.BeginWait() // shows a countdown if the step stalls
	step.Run(logger)
	done()
}
bar.Finish(true)
bar.Clear()
```

The signal handler shows hidden cursors again before the process ends, and
runs whatever `live.OnRestore` registered, which is how the prompts of `pick`
and `secret` put the terminal back into its mode. The bar follows the width
of the terminal as it changes, holds a log line back until its newline
arrives, and uses 24-bit color only where `COLORTERM` announces it.

### Credentials

```go
files, _ := secret.NewFileStore("example")
r := &secret.Resolver{
	Name:    "API token",
	Account: "default",
	Env:     "EXAMPLE_TOKEN",
	Store:   secret.Fallback(secret.Keyring{Service: "example"}, files),
}
token, from, err := r.Resolve() // file flag, env, piped stdin, store, then a hidden prompt
// When the server accepts the token: r.Save(token).
// When it rejects it: r.Forget(from), then resolve again.
```

A Resolver reads a secret from stdin whenever stdin is not a terminal. In a
command that may run inside a loop reading stdin, in a Git hook or over ssh
without a terminal, set `StdinBusy` so that stdin is left alone.

### Self-update

```go
verifier, err := selfupdate.NewMinisign(publicKey) // "RWQ…", from minisign -G
u := &selfupdate.Updater{
	Source:   &selfupdate.GitHub{Owner: "example", Repo: "tool"},
	Current:  buildinfo.Get().Version,
	Asset:    selfupdate.VersionedAssets("tool"),
	Verifier: verifier, // checksums.txt must carry a valid checksums.txt.minisig
}
res, err := u.Update(ctx, false) // checks the archive against checksums.txt; refuses package-managed installs
```

The checksum detects a corrupted or altered download. On its own it does
not protect against someone who can write the release's files, because the
checksums file is published in the same place. A `Verifier` closes that
gap: the checksums file must be signed with a key that never touches the
release, such as a minisign key held in a CI secret. The package
documentation shows the GoReleaser `signs` entry. The archive must hold an
executable for the platform, and a credential is only sent to an `https`
API address.

A `.deb` install is refused by default. If the package comes from an APT
repository that is registered on the system, `Updater.APT` updates it through
APT instead. `Check` and `Update` then read the latest version from that
repository, so the `Source` and its token are not needed. The repository's
index and the package are fetched without root privileges into a temporary
directory. Only `apt-get update` and `apt-get install` of the downloaded file
run as root, through sudo when needed, so dependencies come from all of the
system's repositories. `Confirm` sees the exact commands first, so a command
can ask before it runs them, or skip the question for `--yes`:

```go
u.APT = &selfupdate.APT{
	Sources: "/etc/apt/sources.list.d/example.sources", // the file the package registers
	Confirm: func(ctx context.Context, plan selfupdate.APTPlan) (bool, error) {
		if yes {
			return true, nil
		}
		fmt.Fprintf(os.Stderr, "Update %s %s to %s with:\n%s\n", plan.Package, plan.Installed, plan.Version, plan)
		return askYesNo("Continue?") // the tool's own prompt
	},
}
```

APT verifies the index with the repository key, and the package against the
index.

### Files, browser and logs

```go
err := fsx.WriteFile(configPath, data, 0o644) // atomic; secret.WriteFile for a token cache

fmt.Fprintln(os.Stderr, "Opening", term.PlainLine(loginURL)) // say it, in case nothing opens
_ = browser.Open(ctx, loginURL)                               // http and https only

level := slog.LevelInfo
if verbose {
	level = slog.LevelDebug
}
logger := slog.New(logx.NewLineHandler(os.Stderr, &logx.Options{Level: level}))
logger.Debug("sent a request", "path", path, "status", status) // plain, credentials redacted
logger.Debug("response", "body", redact.Values(body, token))   // the token the program sent, in any escaped form
```

### Notices

For shell scripts and Python programs, [cli-notice](cmd/cli-notice/README.md)
ships this same printer and both bindings together in each platform archive
on the [releases page](https://github.com/mittwald/cli-kit/releases).

```go
notice.Use(notice.New(notice.Options{
	Theme:  notice.Badge.WithColors(notice.Schemes[theme.SchemeDeep]), // or Line, Bar, Block; any theme.Scheme
	Debug:  verbose,
	Around: bar.WithCleared, // a progress bar steps aside for each notice
}))

notice.Warnf("Booking day %s was never left: the start at %s has no Gehen",
	notice.Date(day), notice.Time(start)) // values in their role's color
notice.Error(err)                       // plain and redacted, like every argument

// Keep the level's colors and choose the label for each step.
notice.Labelf(notice.LevelInfo, "Queued", "Job %d", 42)
notice.Labelf(notice.LevelInfo, "Working", "Job %d", 42)

// Unprefixed lines share terminal detection and redaction.
notice.Headingf("Files")
notice.Textf("  %s", notice.Path("report.csv"))
notice.Mutedf("Reading %d files", 3)

// Show the last ten rows of a stream, keeping all plain lines in a log.
err = notice.Roll(input, notice.RollOptions{Lines: 10, Indent: 2, Log: logfile, Clear: true})

// Detect values and mute separators in ordinary text.
line := notice.Line.WithAutoHighlight().WithoutColon()
notice.New(notice.Options{Theme: line}).Infof("Reading /tmp/report · v1.2.3 | 09:30")

mr := notice.NewRole("merge request", notice.RoleColors{Dark: theme.Fg256(218), Light: theme.Fg256(125)})
th := notice.Block.WithPatterns(notice.Pattern{Match: regexp.MustCompile(`[\w./-]+![0-9]+`), Role: mr})
```

### Shell completion and version

```go
cobrax.SetVersion(root, buildinfo.Get())
root.AddCommand(cobrax.NewVersionCommand(buildinfo.Get()))
cobrax.NoFileCompletions(root)
cobrax.AddCompletionInstall(cobrax.HardenCompletion(root)) // "completion bash --install"
cobrax.WriteCompletionScript(root, "zsh", legacyPath)      // where an older version kept it
root.SetArgs(cobrax.JoinSpacedBoolValues(root, os.Args[1:]))
```

Stamp the version at build time, for example in `.goreleaser.yaml`:

```yaml
ldflags:
  - -s -w
  - -X github.com/mittwald/cli-kit/buildinfo.Version={{ .Version }}
  - -X github.com/mittwald/cli-kit/buildinfo.Commit={{ .FullCommit }}
  - -X github.com/mittwald/cli-kit/buildinfo.Date={{ .Date }}
```

## Versioning

cli-kit follows [semantic versioning](https://semver.org). While it is
`v0.x`, minor releases may change APIs; such changes are listed first in the
release notes.

## Contributing

Contributions are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md) for how to
build, test and submit changes, and [SECURITY.md](SECURITY.md) for reporting
vulnerabilities.

## License

Copyright (c) 2026 Mittwald CM Service GmbH & Co. KG and contributors

This project is licensed under the MIT License; see the [LICENSE](LICENSE)
file for details.
