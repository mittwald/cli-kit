package ai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
	"text/template"
)

// RenderPrompt executes a text/template prompt with data and trims the
// result. Templates may use "inc" (n+1, for 1-based lists) and "json"
// (indented JSON of a value).
func RenderPrompt(tmplText string, data any) (string, error) {
	tmpl, err := template.New("prompt").Funcs(template.FuncMap{
		"inc":  func(value int) int { return value + 1 },
		"json": RenderJSON,
	}).Parse(tmplText)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return strings.TrimSpace(buf.String()), nil
}

// RenderPromptFS reads the template name from fsys and renders it. Features
// keep their prompts next to their code in an embed.FS:
//
//	//go:embed prompts/*.tmpl
//	var prompts embed.FS
//
//	system, err := ai.RenderPromptFS(prompts, "prompts/tone.tmpl", data)
func RenderPromptFS(fsys fs.FS, name string, data any) (string, error) {
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		return "", fmt.Errorf("prompt %s: %w", name, err)
	}
	out, err := RenderPrompt(string(raw), data)
	if err != nil {
		return "", fmt.Errorf("prompt %s: %w", name, err)
	}
	return out, nil
}

// RenderJSON returns data as indented JSON, for embedding in prompts.
func RenderJSON(data any) (string, error) {
	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}
