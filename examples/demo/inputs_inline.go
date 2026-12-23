package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mittwald/cli-kit/pick"
	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

type inputStep struct {
	name string
	ask  func(title string) (string, error)
}

func walkInputs(out io.Writer, steps []inputStep, buttons func(string) resultAction) (string, error) {
	answers := make([]string, len(steps))
	for i, step := range steps {
		title := fmt.Sprintf("[%d/%d] %s", i+1, len(steps), step.name)
		advance := "Next"
		if i == len(steps)-1 {
			advance = "Summary"
		}
		after := buttons(advance)
		preview := io.Discard
		if after != nil {
			preview = out
		}
		err := showAnswer(preview, func() (string, error) {
			answer, err := step.ask(title)
			answers[i] = term.PlainLine(answer)
			return step.name + "  " + answers[i], err
		}, after)
		if err != nil {
			return "", err
		}
	}
	th := theme.Active().For(out)
	var summary strings.Builder
	summary.WriteString(th.Title.Paint("CLI-KIT   /   Input summary"))
	for i, step := range steps {
		fmt.Fprintf(&summary, "\n%s %s", th.Muted.Paint(fmt.Sprintf("  %-18s", step.name)), answers[i])
	}
	return summary.String(), nil
}

func inputSteps(in, out *os.File, scheme *theme.Scheme) []inputStep {
	var steps []inputStep
	add := func(name string, ask func(string) (string, error)) {
		steps = append(steps, inputStep{name, ask})
	}
	options := func(title string, names []string) pick.Options {
		opts := pick.Options{ThemeCycle: scheme, Title: title, Typed: func(s string) bool { return strings.TrimSpace(s) != "" }}
		for _, name := range names {
			opts.Items = append(opts.Items, pick.Item{Cells: []string{name}})
		}
		return opts
	}
	label := func(names []string, index int, err error) (string, error) {
		if err != nil {
			return "", err
		}
		return names[index], nil
	}

	add("Project", func(title string) (string, error) {
		i, custom, err := pick.SelectOrType(in, out, options(title, projects))
		if i < 0 {
			return custom, err
		}
		return label(projects, i, err)
	})
	add("Tags", func(title string) (string, error) {
		indexes, custom, err := pick.SelectManyOrType(in, out, options(title, tagNames))
		var names []string
		for _, i := range indexes {
			names = append(names, tagNames[i])
		}
		return strings.Join(append(names, custom...), ", "), err
	})
	add("Days", func(title string) (string, error) {
		opts := options(title, weekdays)
		opts.Range, opts.RangeUnit = true, "day"
		a, b, err := pick.SelectRange(in, out, opts)
		if err != nil {
			return "", err
		}
		return strings.Join(weekdays[a:b+1], ", "), nil
	})
	add("Task", func(title string) (string, error) {
		return pick.Input(in, out, pick.InputOptions{Prompt: title, Value: activities[0], Presets: activities, ThemeCycle: scheme})
	})
	add("Password", func(title string) (string, error) {
		_, err := pick.Input(in, out, pick.InputOptions{Prompt: title + " (dummy value, hidden) ", ThemeCycle: scheme, Secret: true})
		return "[hidden]", err
	})
	add("Notes", func(title string) (string, error) {
		return pick.TextArea(in, out, pick.TextAreaOptions{Prompt: title, Placeholder: "What needs doing?", Rows: 4, ThemeCycle: scheme})
	})
	add("CPU", func(title string) (string, error) {
		v, err := pick.Number(in, out, pick.NumberOptions{Prompt: title, Value: 1.25, Min: 0.25, Max: 16, Step: 0.25, Unit: "vCPU", Presets: cpuChoices, ThemeCycle: scheme})
		return fmt.Sprintf("%.2f vCPU", v), err
	})
	add("Retention", func(title string) (string, error) {
		v, err := pick.Age(in, out, pick.AgeOptions{Prompt: title, Value: 51 * time.Hour, Max: 365 * 24 * time.Hour, Step: time.Hour, MaxUnits: 2, Presets: retentionChoices, ThemeCycle: scheme})
		return tui.FormatAge(v, tui.AgeCompact, 0), err
	})

	add("Billable", func(title string) (string, error) {
		on, err := pick.Checklist(in, out, pick.ChecklistOptions{ThemeCycle: scheme, Title: title, Boxes: []pick.Box{{Label: "Billable", Checked: true}}})
		if err != nil {
			return "", err
		}
		return fmt.Sprint(on[0]), nil
	})
	add("Notifications", func(title string) (string, error) {
		on, err := pick.Toggles(in, out, pick.ToggleOptions{ThemeCycle: scheme, Title: title, Toggles: []pick.Toggle{{Label: "Notify team"}}})
		if err != nil {
			return "", err
		}
		return fmt.Sprint(on[0]), nil
	})
	add("Priority", func(title string) (string, error) {
		i, err := pick.Radio(in, out, pick.RadioOptions{Prompt: title, Options: priorities, Initial: 1, ThemeCycle: scheme})
		return label(priorities, i, err)
	})
	add("Channels", func(title string) (string, error) {
		opts := pick.ChecklistOptions{ThemeCycle: scheme, Title: title}
		for i, name := range channels {
			opts.Boxes = append(opts.Boxes, pick.Box{Label: name, Checked: i == 0})
		}
		on, err := pick.Checklist(in, out, opts)
		var selected []string
		for i, v := range on {
			if v {
				selected = append(selected, channels[i])
			}
		}
		return strings.Join(selected, ", "), err
	})
	add("Activity", func(title string) (string, error) {
		i, err := pick.Select(in, out, options(title, activities))
		return label(activities, i, err)
	})

	now := time.Now().Truncate(time.Minute)
	examples := dateExamples(now)
	for _, e := range examples {
		add(e.name, func(title string) (string, error) {
			v, err := pick.DateTime(in, out, pick.DateTimeOptions{
				Prompt: title, Mode: e.mode, Reference: now, Value: e.start, Calendar: pick.CalendarTwoMonths, AllowExampleToggle: true, ThemeCycle: scheme,
			})
			return v.Format(e.layout), err
		})
	}
	for _, e := range examples {
		add(e.name+" range", func(title string) (string, error) {
			a, b, err := pick.DateTimeRange(in, out, pick.DateTimeRangeOptions{
				Prompt: title, Mode: e.mode, Reference: now, Start: e.start, End: e.end, ShowDayCounts: true, AllowDayCountToggle: true,
				Calendar: pick.CalendarTwoMonths, AllowExampleToggle: true, ThemeCycle: scheme,
			})
			return a.Format(e.layout) + " → " + b.Format(e.layout), err
		})
	}
	add("Calendar", func(title string) (string, error) {
		v, err := pick.Calendar(in, out, pick.CalendarOptions{Prompt: title, Reference: now, View: pick.CalendarWeek, ThemeCycle: scheme})
		return v.Format(time.DateOnly), err
	})
	add("Calendar range", func(title string) (string, error) {
		a, b, err := pick.CalendarRange(in, out, pick.CalendarOptions{Prompt: title, Reference: now, Value: now, End: now.AddDate(0, 0, 6), View: pick.CalendarTwoMonths, ThemeCycle: scheme})
		return a.Format(time.DateOnly) + " → " + b.Format(time.DateOnly), err
	})

	punches, ref := sampleTimeline()
	day := pick.TimelineOptions{Punches: punches, Reference: ref, ThemeCycle: scheme}
	add("Punch", func(title string) (string, error) {
		day.Prompt = title
		i, err := pick.SelectPunch(in, out, day)
		if err != nil {
			return "", err
		}
		day.Initial = i
		return punches[i].Format("15:04"), nil
	})
	add("Work periods", func(title string) (string, error) {
		day.Prompt = title
		v, err := pick.Timeline(in, out, day)
		return formatPunches(v), err
	})
	add("Service", func(title string) (string, error) {
		opts := pick.Options{ThemeCycle: scheme, Title: title, Views: []pick.View{{Name: "all"}, {Name: "running", Groups: []string{"running"}}}}
		for _, s := range services {
			opts.Items = append(opts.Items, pick.Item{Cells: []string{s.Name, s.Status, s.Image}, Groups: []string{s.Status}})
		}
		_, i, err := pick.SelectView(in, out, opts)
		if err != nil {
			return "", err
		}
		return services[i].Name, nil
	})
	var action string
	add("Action", func(title string) (string, error) {
		i, err := pick.Buttons(in, out, pick.ButtonsOptions{Prompt: title, Labels: actions, ThemeCycle: scheme})
		action, err = label(actions, i, err)
		return action, err
	})
	add("Confirm", func(title string) (string, error) {
		ok, err := pick.Confirm(in, out, pick.ConfirmOptions{Prompt: title + " · " + action + " changes? (demo only)", ThemeCycle: scheme})
		return fmt.Sprint(ok), err
	})
	return steps
}
