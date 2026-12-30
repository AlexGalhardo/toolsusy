package devtools

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// RegexGroup is one capture group within a RegexMatch.
type RegexGroup struct {
	Index int    `json:"index"`
	Name  string `json:"name,omitempty"`
	Value string `json:"value"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

// RegexMatch is one match returned by EvalRegex.
type RegexMatch struct {
	Full   string       `json:"full"`
	Start  int          `json:"start"`
	End    int          `json:"end"`
	Groups []RegexGroup `json:"groups"`
}

// RegexResult is the structured output of Go RE2 regex evaluation.
type RegexResult struct {
	Pattern     string       `json:"pattern"`
	Flags       string       `json:"flags"`
	Engine      string       `json:"engine"`
	MatchCount  int          `json:"match_count"`
	ElapsedMs   float64      `json:"elapsed_ms"`
	Matches     []RegexMatch `json:"matches"`
	Replaced    string       `json:"replaced,omitempty"`
	HasReplaced bool         `json:"has_replaced"`
}

// EvalRegex evaluates pattern against text using Go's linear-time RE2 engine
// (immune to catastrophic backtracking / ReDoS).
func EvalRegex(pattern, text, flags, replacement string, doReplace bool) (RegexResult, error) {
	if pattern == "" {
		return RegexResult{
			Engine:  "go-re2",
			Matches: []RegexMatch{},
		}, nil
	}

	var prefix strings.Builder
	global := false
	for _, r := range strings.ToLower(flags) {
		switch r {
		case 'g':
			global = true
		case 'i', 'm', 's':
			prefix.WriteRune(r)
		}
	}
	expr := pattern
	if prefix.Len() > 0 {
		expr = "(?" + prefix.String() + ")" + pattern
	}

	start := time.Now()
	re, err := regexp.Compile(expr)
	if err != nil {
		return RegexResult{}, fmt.Errorf("regex: %w", err)
	}

	limit := 1
	if global {
		limit = 500
	}
	allIdx := re.FindAllStringSubmatchIndex(text, limit)
	names := re.SubexpNames()
	matches := make([]RegexMatch, 0, len(allIdx))
	for _, loc := range allIdx {
		if len(loc) < 2 || loc[0] < 0 {
			continue
		}
		groups := make([]RegexGroup, 0, len(loc)/2)
		for g := range len(loc) / 2 {
			gs, ge := loc[g*2], loc[g*2+1]
			val := ""
			if gs >= 0 && ge >= gs {
				val = text[gs:ge]
			}
			gName := ""
			if g < len(names) {
				gName = names[g]
			}
			groups = append(groups, RegexGroup{
				Index: g,
				Name:  gName,
				Value: val,
				Start: gs,
				End:   ge,
			})
		}
		matches = append(matches, RegexMatch{
			Full:   text[loc[0]:loc[1]],
			Start:  loc[0],
			End:    loc[1],
			Groups: groups,
		})
	}

	replaced := ""
	if doReplace {
		if global {
			replaced = re.ReplaceAllString(text, replacement)
		} else {
			loc := re.FindStringSubmatchIndex(text)
			if loc != nil {
				expanded := re.ExpandString(nil, replacement, text, loc)
				replaced = text[:loc[0]] + string(expanded) + text[loc[1]:]
			} else {
				replaced = text
			}
		}
	}

	elapsed := float64(time.Since(start).Microseconds()) / 1000.0
	return RegexResult{
		Pattern:     pattern,
		Flags:       flags,
		Engine:      "go-re2",
		MatchCount:  len(matches),
		ElapsedMs:   elapsed,
		Matches:     matches,
		Replaced:    replaced,
		HasReplaced: doReplace,
	}, nil
}
