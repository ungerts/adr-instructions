package instructions

import (
	"strings"
	"testing"
)

func TestUnifiedDiff(t *testing.T) {
	if d := UnifiedDiff("a\nb\n", "a\nb\n", "x", "y", 0); d != "" {
		t.Errorf("equal inputs produced diff %q", d)
	}

	a := "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n"
	b := "1\n2\nthree\n4\n5\n6\n7\n8\n9\n10\n11\n12\n13\n"
	want := `--- old
+++ new
@@ -1,6 +1,6 @@
 1
 2
-3
+three
 4
 5
 6
@@ -10,3 +10,4 @@
 10
 11
 12
+13
`
	if got := UnifiedDiff(a, b, "old", "new", 0); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if UnifiedDiff(a, b, "old", "new", 0) != UnifiedDiff(a, b, "old", "new", 0) {
		t.Error("diff is not deterministic")
	}
}

func TestUnifiedDiffEmptySides(t *testing.T) {
	if got, want := UnifiedDiff("", "a\n", "x", "y", 0), "--- x\n+++ y\n@@ -0,0 +1 @@\n+a\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := UnifiedDiff("a\n", "", "x", "y", 0), "--- x\n+++ y\n@@ -1 +0,0 @@\n-a\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestUnifiedDiffCap(t *testing.T) {
	var a, b strings.Builder
	for i := 0; i < 100; i++ {
		a.WriteString("a\n")
		b.WriteString("b\n")
	}
	got := UnifiedDiff(a.String(), b.String(), "x", "y", 10)
	if !strings.Contains(got, "... diff truncated: 191 more lines") || strings.Count(got, "\n") != 13 {
		t.Errorf("unexpected capped diff:\n%s", got)
	}
}

func TestUnifiedDiffLargeInputFallsBack(t *testing.T) {
	var a, b strings.Builder
	for i := 0; i < 3000; i++ {
		a.WriteString("a\n")
		b.WriteString("b\n")
	}
	got := UnifiedDiff(a.String(), b.String(), "x", "y", 5)
	if !strings.HasPrefix(got, "--- x\n+++ y\n@@ -1,3000 +1,3000 @@\n") {
		t.Errorf("unexpected diff head:\n%s", got[:80])
	}
}
