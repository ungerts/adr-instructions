package madr

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseStatus(t *testing.T) {
	tests := []struct {
		raw   string
		class StatusClass
	}{
		{"", StatusMissing},
		{"   ", StatusMissing},
		{"accepted", StatusAccepted},
		{"Accepted", StatusAccepted},
		{" ACCEPTED ", StatusAccepted},
		{"accepted (2026-01-01)", StatusAccepted},
		{"proposed", StatusProposed},
		{"rejected", StatusRejected},
		{"deprecated", StatusDeprecated},
		{"superseded", StatusSuperseded},
		{"superseded by ADR-0009", StatusSuperseded},
		{"Superseded by [ADR-0005](0005-x.md)", StatusSuperseded},
		{"supersede", StatusSuperseded},
		{"superseded: ADR-0009", StatusSuperseded},
		{"accepted-ish", StatusUnrecognized},
		{"not accepted", StatusUnrecognized},
		{"draft", StatusUnrecognized},
		{"approved", StatusUnrecognized},
		{"partially superseded by ADR-0084", StatusSuperseded},
		{"Partly accepted", StatusAccepted},
		{"partially", StatusUnrecognized},
		{"partially approved", StatusUnrecognized},
		{"()", StatusUnrecognized},
		{",accepted", StatusUnrecognized},
	}
	for _, tt := range tests {
		got := ParseStatus(tt.raw)
		if got.Class != tt.class {
			t.Errorf("ParseStatus(%q).Class = %v, want %v", tt.raw, got.Class, tt.class)
		}
		if got.Raw != strings.TrimSpace(tt.raw) {
			t.Errorf("ParseStatus(%q).Raw = %q", tt.raw, got.Raw)
		}
	}
}

func TestPolicyIncludes(t *testing.T) {
	defaultPolicy := Policy{AcceptedStatuses: DefaultAcceptedStatuses}
	tests := []struct {
		name   string
		policy Policy
		raw    string
		want   bool
	}{
		{"accepted", defaultPolicy, "accepted", true},
		{"accepted case-insensitive", defaultPolicy, "ACCEPTED", true},
		{"missing status is included", defaultPolicy, "", true},
		{"proposed", defaultPolicy, "proposed", false},
		{"rejected", defaultPolicy, "rejected", false},
		{"deprecated", defaultPolicy, "deprecated", false},
		{"superseded", defaultPolicy, "superseded by ADR-0002", false},
		{"unknown", defaultPolicy, "draft", false},
		{"include non-accepted", Policy{AcceptedStatuses: DefaultAcceptedStatuses, IncludeNonAccepted: true}, "rejected", true},
		{"custom accepted status by raw value", Policy{AcceptedStatuses: []string{"Approved"}}, "approved", true},
		{"custom accepted class", Policy{AcceptedStatuses: []string{"superseded"}}, "superseded by ADR-1", true},
		{"accepted not listed", Policy{AcceptedStatuses: []string{"approved"}}, "accepted", false},
		{"class name does not match unrecognized", Policy{AcceptedStatuses: []string{"unrecognized"}}, "draft", false},
	}
	for _, tt := range tests {
		if got := tt.policy.Includes(ParseStatus(tt.raw)); got != tt.want {
			t.Errorf("%s: Includes(%q) = %v, want %v", tt.name, tt.raw, got, tt.want)
		}
	}
}

func TestSelectPreservesOrder(t *testing.T) {
	adrs := []ADR{
		{Title: "a", Status: ParseStatus("accepted")},
		{Title: "b", Status: ParseStatus("proposed")},
		{Title: "c", Status: ParseStatus("")},
	}
	inc, exc := Select(adrs, Policy{AcceptedStatuses: DefaultAcceptedStatuses})
	if !reflect.DeepEqual(inc, []ADR{adrs[0], adrs[2]}) || !reflect.DeepEqual(exc, []ADR{adrs[1]}) {
		t.Errorf("included %v excluded %v", inc, exc)
	}
}

func TestValidate(t *testing.T) {
	adrs := []ADR{
		{Title: "Use X", Source: "d/0001-x.md", Status: ParseStatus("accepted"), Decision: "d"},
		{Title: "use x", Source: "d/0001-y.md", Status: ParseStatus("draft"), Decision: "d"},
		{Title: "Z", Source: "d/0002-z.md", Status: ParseStatus(""), Decision: "d"},
		{Title: "Empty", Source: "d/0003-e.md", Status: ParseStatus("accepted")},
		{Title: "Empty proposed", Source: "d/0004-p.md", Status: ParseStatus("proposed")},
		{Title: "No id", Source: "d/readme.md", Status: ParseStatus("accepted"), Decision: "d"},
	}
	var got []string
	for _, d := range Validate(adrs, Policy{AcceptedStatuses: DefaultAcceptedStatuses}) {
		got = append(got, d.Severity.String()+" "+d.Code+" "+d.Source)
	}
	want := []string{
		"warning unknown-status d/0001-y.md",
		"info no-status d/0002-z.md",
		"warning empty-decision-outcome d/0003-e.md",
		"warning duplicate-identifier ",
		"warning duplicate-title ",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestValidateCustomStatusIsInfo(t *testing.T) {
	adrs := []ADR{{Title: "T", Source: "a.md", Status: ParseStatus("approved"), Decision: "d"}}
	diags := Validate(adrs, Policy{AcceptedStatuses: []string{"approved"}})
	if len(diags) != 1 || diags[0].Code != "custom-status" || diags[0].Severity != Info {
		t.Errorf("got %v", diags)
	}
}

func TestDiagnosticString(t *testing.T) {
	d := Diagnostic{Code: "missing-h1", Severity: Error, Source: "a.md", Line: 3, Message: "no title"}
	if got, want := d.String(), "error: a.md:3: no title [missing-h1]"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	d = Diagnostic{Code: "x", Severity: Info, Message: "m"}
	if got, want := d.String(), "info: m [x]"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestValidateReportsFindingsOnlyForIncludedADRs(t *testing.T) {
	finding := Diagnostic{Code: "relative-link", Severity: Warning, Source: "a.md"}
	adrs := []ADR{
		{Title: "A", Source: "a.md", Status: ParseStatus("accepted"), Decision: "d", Findings: []Diagnostic{finding}},
		{Title: "B", Source: "b.md", Status: ParseStatus("proposed"), Decision: "d", Findings: []Diagnostic{{Code: "relative-link", Source: "b.md"}}},
	}
	diags := Validate(adrs, Policy{AcceptedStatuses: DefaultAcceptedStatuses})
	if !reflect.DeepEqual(diags, []Diagnostic{finding}) {
		t.Errorf("got %v", diags)
	}
}

func TestParseStatusQualifier(t *testing.T) {
	for raw, want := range map[string]string{
		"partially superseded by ADR-0084": "partially",
		"partly, deprecated":               "partly",
		"partially approved":               "",
		"superseded by ADR-0084":           "",
	} {
		if got := ParseStatus(raw).Qualifier; got != want {
			t.Errorf("ParseStatus(%q).Qualifier = %q, want %q", raw, got, want)
		}
	}
}

func TestValidateQualifiedStatus(t *testing.T) {
	adrs := []ADR{
		{Title: "A", Source: "a.md", Decision: "x", Status: ParseStatus("partially superseded by ADR-0084")},
		{Title: "B", Source: "b.md", Decision: "x", Status: ParseStatus("partly accepted")},
	}
	var got []string
	for _, d := range Validate(adrs, Policy{AcceptedStatuses: DefaultAcceptedStatuses}) {
		got = append(got, d.String())
	}
	want := []string{
		`info: a.md: ADR has the qualified status "partially superseded by ADR-0084", which is treated as superseded and excluded; add the full status value to the accepted statuses to include it [qualified-status]`,
		`info: b.md: ADR has the qualified status "partly accepted", which is treated as accepted and included [qualified-status]`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s", strings.Join(got, "\n"))
	}
	p := Policy{AcceptedStatuses: []string{"accepted", "partially superseded by ADR-0084"}}
	if !p.Includes(adrs[0].Status) {
		t.Error("full value in accepted statuses does not include the ADR")
	}
}
