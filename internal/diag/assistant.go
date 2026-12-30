package diag

import (
	"sort"
)

// Suggestion is one prioritized cause and action from the assistant.
type Suggestion struct {
	Rank     int
	Code     string
	Title    string
	Cause    string
	Action   string
	Severity Severity
	CheckID  string
}

// Assistant explains check results as a prioritized "Why can't I connect?"
// list. It is deterministic and offline: rules over the catalog, no models.
type Assistant struct{}

// severityRank orders root causes first: critical, error, warning, info.
func severityRank(s Severity) int {
	switch s {
	case SeverityCritical:
		return 0
	case SeverityError:
		return 1
	case SeverityWarning:
		return 2
	case SeverityInfo:
		return 3
	default:
		return 4
	}
}

// Explain converts failed/warn results into prioritized suggestions. Root
// causes (lower severity rank, then lower catalog code) come first so the user
// fixes the blocking layer before downstream symptoms.
func (Assistant) Explain(results []Result) []Suggestion {
	type item struct {
		suggestion Suggestion
		rank       int
		code       string
		checkID    string
	}
	var items []item
	seen := make(map[string]bool)
	for _, res := range results {
		if res.Status != StatusFail && res.Status != StatusWarn {
			continue
		}
		code := res.ErrorCode
		title := res.Title
		cause := res.Detail
		action := res.Remediation
		severity := SeverityWarning
		if res.Status == StatusFail {
			severity = SeverityError
		}
		if code != "" {
			if spec, ok := Lookup(code); ok {
				title = spec.Title
				cause = spec.Cause
				action = spec.Action
				severity = spec.Severity
				code = spec.Code
			}
			// De-duplicate repeated codes, keeping the first (highest priority).
			if seen[code] {
				continue
			}
			seen[code] = true
		}
		items = append(items, item{
			suggestion: Suggestion{Code: code, Title: title, Cause: cause, Action: action, Severity: severity, CheckID: res.ID},
			rank:       severityRank(severity),
			code:       code,
			checkID:    res.ID,
		})
	}
	sort.SliceStable(items, func(a, b int) bool {
		if items[a].rank != items[b].rank {
			return items[a].rank < items[b].rank
		}
		if items[a].code != items[b].code {
			return items[a].code < items[b].code
		}
		return items[a].checkID < items[b].checkID
	})
	out := make([]Suggestion, len(items))
	for i, it := range items {
		it.suggestion.Rank = i + 1
		out[i] = it.suggestion
	}
	return out
}
