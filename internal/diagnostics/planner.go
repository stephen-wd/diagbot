package diagnostics

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"git.y9i.net/tools/diagbot/internal/config"
	"git.y9i.net/tools/diagbot/internal/domain"
)

type Plan struct {
	Project     string
	Environment string
	SourceRef   string
	SourceType  string
	Bastion     string
	SSHPort     int
	Hosts       []string
	LogPaths    []string
	SearchTerms []string
	Query       string
	StartAt     time.Time
	EndAt       time.Time
	MaxLines    int
	Timeout     time.Duration
}

var utcOffsetPattern = regexp.MustCompile(`\s+UTC([+-]\d{1,2})(?::?(\d{2}))?$`)

const (
	explicitTimestampWindow = 15 * time.Minute
	prodSnapshotWindow      = 15 * time.Minute
	defaultSnapshotWindow   = 30 * time.Minute
)

// DefaultSnapshotWindow returns the symmetric window around the issue reference
// time to use when the issue does not specify an explicit time range. Prod is
// kept tighter per PRD §7.4 to bound collection blast radius.
func DefaultSnapshotWindow(environment string) time.Duration {
	switch strings.ToLower(strings.TrimSpace(environment)) {
	case "prod", "production":
		return prodSnapshotWindow
	default:
		return defaultSnapshotWindow
	}
}

func BuildPlan(app *config.App, parsed domain.ParseResult, referenceTime time.Time) (Plan, error) {
	project := strings.TrimSpace(parsed.Fields.Project)
	environment := strings.TrimSpace(parsed.Fields.Environment)
	if project == "" || environment == "" {
		return Plan{}, fmt.Errorf("missing project or environment")
	}

	source, ok := app.ResolveLogSource(project, environment)
	if !ok {
		return Plan{}, fmt.Errorf("log source not found for %s/%s", project, environment)
	}

	var (
		startAt, endAt time.Time
		err            error
	)
	if strings.TrimSpace(parsed.Fields.TimeRangeRaw) == "" {
		window := DefaultSnapshotWindow(environment)
		startAt = referenceTime.Add(-window)
		endAt = referenceTime.Add(window)
	} else {
		startAt, endAt, err = ParseTimeRange(parsed.Fields.TimeRangeRaw, referenceTime)
		if err != nil {
			return Plan{}, err
		}
	}

	switch strings.ToLower(source.Type) {
	case "loki":
		return Plan{
			Project:     project,
			Environment: environment,
			SourceRef:   source.Ref,
			SourceType:  source.Type,
			Query:       BuildLokiQuery(source.SelectorTemplate, parsed.Fields),
			StartAt:     startAt,
			EndAt:       endAt,
			MaxLines:    max(1, source.MaxLines),
			Timeout:     time.Duration(max(1, source.TimeoutSeconds)) * time.Second,
		}, nil
	case "ssh_file":
		if len(source.Hosts) == 0 || len(source.LogPaths) == 0 {
			return Plan{}, fmt.Errorf("ssh_file source %q missing hosts or log_paths", source.Ref)
		}
		searchTerms := BuildSSHSearchTerms(parsed.Fields)
		query := "tail recent lines"
		if len(searchTerms) > 0 {
			query = strings.Join(searchTerms, " OR ")
		}
		return Plan{
			Project:     project,
			Environment: environment,
			SourceRef:   source.Ref,
			SourceType:  source.Type,
			Bastion:     source.Bastion,
			SSHPort:     source.SSHPort,
			Hosts:       append([]string(nil), source.Hosts...),
			LogPaths:    append([]string(nil), source.LogPaths...),
			SearchTerms: searchTerms,
			Query:       query,
			StartAt:     startAt,
			EndAt:       endAt,
			MaxLines:    max(1, source.MaxLines),
			Timeout:     time.Duration(max(1, source.TimeoutSeconds)) * time.Second,
		}, nil
	default:
		return Plan{}, fmt.Errorf("unsupported log source type %q", source.Type)
	}
}

func BuildLokiQuery(selector string, fields domain.IssueFields) string {
	query := strings.TrimSpace(selector)
	identifierType := strings.TrimSpace(fields.IdentifierType)
	identifierValue := strings.TrimSpace(fields.IdentifierValue)
	if query == "" {
		query = "{}"
	}
	if identifierType != "" && !strings.EqualFold(identifierType, "none") && identifierValue != "" {
		query += " |= " + strconv.Quote(identifierValue)
	}
	return query
}

func BuildSSHSearchTerms(fields domain.IssueFields) []string {
	identifierValue := strings.TrimSpace(fields.IdentifierValue)
	if identifierValue != "" && !strings.EqualFold(strings.TrimSpace(fields.IdentifierType), "none") {
		return []string{identifierValue}
	}

	symptom := strings.TrimSpace(fields.Symptom)
	if symptom == "" {
		return nil
	}

	tokens := strings.FieldsFunc(symptom, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(",;:()[]{}", r)
	})

	terms := make([]string, 0, 4)
	for _, token := range tokens {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		if len(token) < 3 && !containsDigit(token) {
			continue
		}
		if slicesContainsString(terms, token) {
			continue
		}
		terms = append(terms, token)
		if len(terms) == 4 {
			break
		}
	}
	if len(terms) == 0 {
		return []string{symptom}
	}
	return terms
}

// ParseTimeRange parses an explicit user-supplied time range. For the empty
// case BuildPlan applies the snapshot-first default window instead, so an
// empty raw here is treated as a caller error.
func ParseTimeRange(raw string, referenceTime time.Time) (time.Time, time.Time, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return time.Time{}, time.Time{}, fmt.Errorf("empty time range")
	}

	lower := strings.ToLower(value)
	if strings.HasPrefix(lower, "last ") {
		duration, err := parseLookbackDuration(strings.TrimSpace(lower[5:]))
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		return referenceTime.Add(-duration), referenceTime, nil
	}

	if pointAt, err := parseDateTime(value, referenceTime.Location()); err == nil {
		return pointAt.Add(-explicitTimestampWindow), pointAt.Add(explicitTimestampWindow), nil
	}

	startAt, endAt, err := parseExplicitRange(value, referenceTime.Location())
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if !endAt.After(startAt) {
		return time.Time{}, time.Time{}, fmt.Errorf("invalid time range: end must be after start")
	}
	return startAt, endAt, nil
}

func parseLookbackDuration(value string) (time.Duration, error) {
	value = strings.TrimSpace(value)
	if len(value) < 2 {
		return 0, fmt.Errorf("invalid lookback duration %q", value)
	}

	unit := value[len(value)-1]
	amount, err := strconv.Atoi(strings.TrimSpace(value[:len(value)-1]))
	if err != nil || amount <= 0 {
		return 0, fmt.Errorf("invalid lookback duration %q", value)
	}

	switch unit {
	case 'm':
		return time.Duration(amount) * time.Minute, nil
	case 'h':
		return time.Duration(amount) * time.Hour, nil
	case 'd':
		return time.Duration(amount) * 24 * time.Hour, nil
	default:
		return 0, fmt.Errorf("unsupported lookback unit %q", string(unit))
	}
}

func parseExplicitRange(value string, defaultLoc *time.Location) (time.Time, time.Time, error) {
	loc := defaultLoc
	if loc == nil {
		loc = time.UTC
	}

	if matches := utcOffsetPattern.FindStringSubmatch(value); len(matches) > 0 {
		offsetHours, _ := strconv.Atoi(matches[1])
		offsetMinutes := 0
		if matches[2] != "" {
			offsetMinutes, _ = strconv.Atoi(matches[2])
		}
		offset := offsetHours * 3600
		if offsetHours >= 0 {
			offset += offsetMinutes * 60
		} else {
			offset -= offsetMinutes * 60
		}
		loc = time.FixedZone("UTC"+matches[1], offset)
		value = strings.TrimSpace(strings.TrimSuffix(value, matches[0]))
	}

	parts := strings.Split(value, "~")
	if len(parts) != 2 {
		return time.Time{}, time.Time{}, fmt.Errorf("unsupported time range %q", value)
	}

	startAt, err := parseDateTime(strings.TrimSpace(parts[0]), loc)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}

	endPart := strings.TrimSpace(parts[1])
	endAt, err := parseRangeEnd(endPart, startAt, loc)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	return startAt, endAt, nil
}

func parseDateTime(value string, loc *time.Location) (time.Time, error) {
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05 MST",
		"2006-01-02T15:04 MST",
		"2006-01-02 15:04:05 MST",
		"2006-01-02 15:04 MST",
		"2006-01-02 15:04:05 -07:00",
		"2006-01-02 15:04 -07:00",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
	}
	for _, layout := range layouts {
		var (
			ts  time.Time
			err error
		)
		if strings.Contains(layout, "-07:00") || layout == time.RFC3339 {
			ts, err = time.Parse(layout, value)
		} else {
			ts, err = time.ParseInLocation(layout, value, loc)
		}
		if err == nil {
			return ts, nil
		}
	}
	return time.Time{}, fmt.Errorf("unsupported datetime %q", value)
}

func parseRangeEnd(value string, startAt time.Time, loc *time.Location) (time.Time, error) {
	if strings.Contains(value, "-") || strings.Contains(value, "T") {
		return parseDateTime(value, loc)
	}

	layouts := []string{"15:04:05", "15:04"}
	for _, layout := range layouts {
		parsed, err := time.ParseInLocation(layout, value, loc)
		if err == nil {
			return time.Date(startAt.Year(), startAt.Month(), startAt.Day(), parsed.Hour(), parsed.Minute(), parsed.Second(), 0, loc), nil
		}
	}
	return time.Time{}, fmt.Errorf("unsupported range end %q", value)
}

func slicesContainsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func containsDigit(value string) bool {
	for _, r := range value {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}
