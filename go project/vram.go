package main

import "strings"

// vramBudgets are the "--vram-budget" choices offered in the run panel. The
// cap limits how much GPU memory tela may use; below that it streams weights
// and spills to <work dir>\cache\spill instead of failing with OOM.
var vramBudgets = []struct {
	Value string
	ZH    string
	EN    string
}{
	{"auto", "自动（用满显卡）", "Auto (use the whole card)"},
	{"3gb", "3 GB", "3 GB"},
	{"4gb", "4 GB", "4 GB"},
	{"6gb", "6 GB", "6 GB"},
	{"8gb", "8 GB", "8 GB"},
	{"12gb", "12 GB", "12 GB"},
	{"16gb", "16 GB", "16 GB"},
	{"24gb", "24 GB", "24 GB"},
}

func vramLabels() []string {
	out := make([]string, len(vramBudgets))
	for i, v := range vramBudgets {
		out[i] = L(v.ZH, v.EN)
	}
	return out
}

// vramLabelForValue maps a persisted value back to its combo label.
func vramLabelForValue(value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	for _, b := range vramBudgets {
		if strings.EqualFold(v, b.Value) || strings.EqualFold(v, L(b.ZH, b.EN)) {
			return L(b.ZH, b.EN)
		}
	}
	if v == "" {
		return L(vramBudgets[0].ZH, vramBudgets[0].EN)
	}
	return strings.TrimSpace(value)
}

// vramValueForValue maps a label (or raw value) to the persisted value.
func vramValueForLabel(text string) string {
	t := strings.ToLower(strings.TrimSpace(text))
	for _, b := range vramBudgets {
		if t == b.Value || t == strings.ToLower(L(b.ZH, b.EN)) {
			return b.Value
		}
	}
	return "auto"
}

func normalizeVram(value string) string { return vramValueForLabel(value) }

// vramValueAt maps the combo index to the persisted value.
func vramValueAt(i int) string {
	if i < 0 || i >= len(vramBudgets) {
		return "auto"
	}
	return vramBudgets[i].Value
}

// vramIndex maps a persisted value back to its combo index.
func vramIndex(value string) int {
	v := strings.ToLower(strings.TrimSpace(value))
	for i, b := range vramBudgets {
		if v == b.Value || v == strings.ToLower(L(b.ZH, b.EN)) {
			return i
		}
	}
	return 0
}

// vramArgs returns the flag for the chosen cap; "auto" passes nothing so tela
// keeps its own default.
func vramArgs(value string) []string {
	v := strings.TrimSpace(value)
	if v == "" || strings.EqualFold(v, "auto") {
		return nil
	}
	return []string{"--vram-budget", v}
}
