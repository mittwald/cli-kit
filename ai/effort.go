package ai

import (
	"maps"
	"slices"
	"strings"
)

var reasoningEffortFallbackOrder = []string{"max", "xhigh", "high", "medium", "low", "minimal", "none", "off"}

// Efforts returns the known effort names, highest first.
func Efforts() []string { return slices.Clone(reasoningEffortFallbackOrder) }

// LowerEfforts returns lower reasoning settings in descending order.
func LowerEfforts(effort string) []string {
	normalized := strings.ToLower(strings.TrimSpace(effort))
	for i, candidate := range reasoningEffortFallbackOrder {
		if normalized == candidate {
			return append([]string(nil), reasoningEffortFallbackOrder[i+1:]...)
		}
	}
	return []string{"low", "minimal", "none", "off"}
}

// UrgentEfforts starts with the cheapest permitted effort and steps up.
func UrgentEfforts(effort string, allowed map[string]struct{}) []string {
	candidates := LowerEfforts(effort)
	out := make([]string, 0, len(candidates)+1)
	seen := map[string]struct{}{}
	add := func(candidate string) {
		normalized := strings.ToLower(strings.TrimSpace(candidate))
		if normalized == "" {
			return
		}
		if _, ok := seen[normalized]; ok {
			return
		}
		if !attemptReasoningEffortAllowed(normalized, allowed) {
			return
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	for _, candidate := range slices.Backward(candidates) {
		add(candidate)
	}
	add(effort)
	if len(out) == 0 {
		out = append(out, effort)
	}
	return out
}

// FinalEffort picks one low-cost effort for a final answer.
func FinalEffort(original string, allowed map[string]struct{}) string {
	original = strings.ToLower(strings.TrimSpace(original))
	for _, lower := range []string{"off", "none", "minimal"} {
		if original == lower && attemptReasoningEffortAllowed(lower, allowed) {
			return lower
		}
	}
	if attemptReasoningEffortAllowed("low", allowed) {
		return "low"
	}
	for _, effort := range []string{"off", "none", "minimal", "medium", "high", "xhigh", "max"} {
		if attemptReasoningEffortAllowed(effort, allowed) {
			return effort
		}
	}
	// A provider may advertise only custom effort names. Keep requests within
	// that advertised set rather than sending an unsupported standard value.
	if custom := slices.Sorted(maps.Keys(allowed)); len(custom) > 0 {
		return custom[0]
	}
	return original
}

func attemptReasoningEffortAllowed(effort string, allowed map[string]struct{}) bool {
	if allowed == nil {
		return true
	}
	_, ok := allowed[strings.ToLower(strings.TrimSpace(effort))]
	return ok
}
