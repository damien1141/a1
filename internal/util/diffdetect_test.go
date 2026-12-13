package util

import "testing"

func TestIsUnifiedDiff(t *testing.T) {
	fullGitDiff := `diff --git a/x.go b/x.go
index 1234567..89abcde 100644
--- a/x.go
+++ b/x.go
@@ -1,3 +1,3 @@
 package x
-old
+new
`
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"full git diff", fullGitDiff, true},
		{"hunk + file header, no git header", "--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b", true},
		{"lone hunk marker", "@@ -1,4 +1,4 @@ some prose", false},
		{"lone file headers", "--- a\n+++ b\nno hunk here", false},
		{"markdown horizontal rule (no trailing space)", "text\n---\nmore", false},
		{"@@ mid-line", "see the @@ symbol here\n--- a\n+++ b", false},
		{"plain prose", "hello world\nno markers", false},
		{"git header + file header without hunk", "diff --git a b\n--- a\n+++ b", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsUnifiedDiff(tc.in); got != tc.want {
				t.Errorf("IsUnifiedDiff(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestInspectDiffSignals(t *testing.T) {
	in := "diff --git a b\n--- a\n+++ b\n@@ -1 +1 @@\n+x"
	sig := InspectDiff(in)
	if !sig.HasGitHeader || !sig.HasFileHeader || !sig.HasHunk {
		t.Errorf("all three signals should fire: %+v", sig)
	}
	sig = InspectDiff("plain text")
	if sig.HasGitHeader || sig.HasFileHeader || sig.HasHunk {
		t.Errorf("plain text should fire nothing: %+v", sig)
	}
}
