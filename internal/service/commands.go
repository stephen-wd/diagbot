package service

import "strings"

func ExtractDiagCommand(body string) (string, bool) {
	trimmed := strings.TrimSpace(body)
	for _, command := range []string{
		"/diag status",
		"/diag rerun",
		"/diag summarize",
		"/diag require-human-review",
	} {
		if strings.EqualFold(trimmed, command) {
			return strings.TrimPrefix(strings.ToLower(command), "/diag "), true
		}
	}
	return "", false
}
