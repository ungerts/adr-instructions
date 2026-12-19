package madr

import (
	"slices"
	"strings"
	"unicode"
)

// StatusClass is the normalised lifecycle class of an ADR status.
type StatusClass int

// Status classes. StatusMissing means the frontmatter has no status value (or
// there is no frontmatter); StatusUnrecognized means a value is present but is
// not one of the MADR lifecycle keywords.
const (
	StatusMissing StatusClass = iota
	StatusAccepted
	StatusProposed
	StatusRejected
	StatusDeprecated
	StatusSuperseded
	StatusUnrecognized
)

// String returns the lower-case class name.
func (c StatusClass) String() string {
	switch c {
	case StatusMissing:
		return "missing"
	case StatusAccepted:
		return "accepted"
	case StatusProposed:
		return "proposed"
	case StatusRejected:
		return "rejected"
	case StatusDeprecated:
		return "deprecated"
	case StatusSuperseded:
		return "superseded"
	default:
		return "unrecognized"
	}
}

// Status is an ADR status as read from YAML frontmatter.
type Status struct {
	// Raw is the trimmed original value; empty when the status is missing.
	Raw   string
	Class StatusClass
	// Qualifier is a recognised qualifier that precedes the keyword, such as
	// "partially" in "partially superseded by ADR-0084", lower-cased; empty
	// when there is none.
	Qualifier string
}

// statusQualifiers are words that may precede a status keyword. They narrow
// the status without changing its class.
var statusQualifiers = []string{"partially", "partly"}

// ParseStatus classifies a raw frontmatter status value.
//
// Normalisation: the value is trimmed and lower-cased, and its first word
// (delimited by whitespace or one of ",;:()") is compared with the MADR
// keywords. "supersede" is accepted as a synonym of "superseded". This keeps
// values such as "superseded by ADR-0009" recognisable without broad
// substring matching: "accepted-ish" or "not accepted" are unrecognised.
// A qualifier such as "partially" may precede the keyword ("partially
// superseded by ADR-0084" is superseded, with qualifier "partially").
func ParseStatus(raw string) Status {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Status{Class: StatusMissing}
	}
	word, rest := firstStatusWord(strings.ToLower(raw))
	qualifier := ""
	if slices.Contains(statusQualifiers, word) {
		qualifier = word
		word, _ = firstStatusWord(strings.TrimLeftFunc(rest, isStatusDelimiter))
	}
	class := StatusUnrecognized
	switch word {
	case "accepted":
		class = StatusAccepted
	case "proposed":
		class = StatusProposed
	case "rejected":
		class = StatusRejected
	case "deprecated":
		class = StatusDeprecated
	case "superseded", "supersede":
		class = StatusSuperseded
	}
	if class == StatusUnrecognized {
		qualifier = ""
	}
	return Status{Raw: raw, Class: class, Qualifier: qualifier}
}

// Contradictory reports whether an accepted status also says that the ADR is
// superseded, deprecated or rejected, as in "accepted, superseded by
// ADR-0009". The class stays accepted. "supersedes" is no contradiction.
func (s Status) Contradictory() bool {
	if s.Class != StatusAccepted {
		return false
	}
	for _, word := range strings.FieldsFunc(strings.ToLower(s.Raw), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if word == "superseded" || word == "deprecated" || word == "rejected" {
			return true
		}
	}
	return false
}

// firstStatusWord splits s at its first status delimiter.
func firstStatusWord(s string) (word, rest string) {
	if i := strings.IndexFunc(s, isStatusDelimiter); i >= 0 {
		return s[:i], s[i:]
	}
	return s, ""
}

func isStatusDelimiter(r rune) bool {
	switch r {
	case ' ', '\t', ',', ';', ':', '(', ')':
		return true
	}
	return false
}

// Label returns the value used to display the status: the original value when
// present, otherwise "unknown".
func (s Status) Label() string {
	if s.Raw != "" {
		return s.Raw
	}
	return "unknown"
}

// Policy decides which ADRs are included in generated instructions.
type Policy struct {
	// AcceptedStatuses lists the statuses treated as accepted. Each entry is
	// compared case-insensitively with both the full raw status value and the
	// status class name.
	AcceptedStatuses []string
	// IncludeNonAccepted includes every ADR regardless of its status.
	IncludeNonAccepted bool
	// ExcludeMissing excludes ADRs without a status, which are included by
	// default. IncludeNonAccepted takes precedence.
	ExcludeMissing bool
}

// DefaultAcceptedStatuses is the default value of Policy.AcceptedStatuses.
var DefaultAcceptedStatuses = []string{"accepted"}

// Includes reports whether an ADR with status s is included. ADRs without a
// status are included (an informational diagnostic is reported) unless
// ExcludeMissing is set.
func (p Policy) Includes(s Status) bool {
	if p.IncludeNonAccepted {
		return true
	}
	if s.Class == StatusMissing {
		return !p.ExcludeMissing
	}
	return p.accepts(s)
}

// accepts reports whether s is listed in the accepted statuses.
func (p Policy) accepts(s Status) bool {
	if p.listsValue(s) {
		return true
	}
	class := s.Class.String()
	for _, accepted := range p.AcceptedStatuses {
		if s.Class != StatusUnrecognized && strings.ToLower(strings.TrimSpace(accepted)) == class {
			return true
		}
	}
	return false
}

// listsValue reports whether the full status value of s is listed in the
// accepted statuses.
func (p Policy) listsValue(s Status) bool {
	return slices.ContainsFunc(p.AcceptedStatuses, func(accepted string) bool {
		return strings.ToLower(strings.TrimSpace(accepted)) == strings.ToLower(s.Raw)
	})
}

// Select splits adrs into included and excluded ADRs, preserving order.
func Select(adrs []ADR, p Policy) (included, excluded []ADR) {
	for _, a := range adrs {
		if p.Includes(a.Status) {
			included = append(included, a)
		} else {
			excluded = append(excluded, a)
		}
	}
	return included, excluded
}
