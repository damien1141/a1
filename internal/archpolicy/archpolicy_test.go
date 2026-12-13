package archpolicy

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The checker is meta-tested (ZCode's discipline): synthetic module graphs
// pin the detection semantics, and a real-repo smoke test pins that the
// shipped policy + baseline leave the repo green.

func testPolicy() *Policy {
	return &Policy{Modules: []Module{
		{ID: "a", Roots: []string{"github.com/damien1141/a1/moda"}},
		{ID: "b", Roots: []string{"github.com/damien1141/a1/modb"}},
		{ID: "c", Roots: []string{"github.com/damien1141/a1/modc"}},
	}}
}

func TestModuleOfAttribution(t *testing.T) {
	p := testPolicy()
	m, ok := p.ModuleOf("github.com/damien1141/a1/moda")
	require.True(t, ok)
	assert.Equal(t, "a", m.ID)

	// Subtree membership: a bare root matches its packages.
	m, ok = p.ModuleOf("github.com/damien1141/a1/moda/deep/pkg")
	require.True(t, ok)
	assert.Equal(t, "a", m.ID)

	// "/..." suffix is accepted and equivalent.
	p2 := &Policy{Modules: []Module{{ID: "x", Roots: []string{"github.com/damien1141/a1/xx/..."}}}}
	m, ok = p2.ModuleOf("github.com/damien1141/a1/xx/sub")
	require.True(t, ok)
	assert.Equal(t, "x", m.ID)

	// Unmanaged paths attribute to nothing.
	_, ok = p.ModuleOf("github.com/damien1141/a1/other")
	assert.False(t, ok)

	// Longest root wins when modules nest.
	p3 := &Policy{Modules: []Module{
		{ID: "outer", Roots: []string{"github.com/damien1141/a1"}},
		{ID: "inner", Roots: []string{"github.com/damien1141/a1/inner"}},
	}}
	m, ok = p3.ModuleOf("github.com/damien1141/a1/inner/pkg")
	require.True(t, ok)
	assert.Equal(t, "inner", m.ID, "the more specific root must win")
}

func TestLoadPolicyValidation(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
		return p
	}
	_, err := LoadPolicy(write("dup.yaml", "modules:\n  - id: a\n    roots: [x]\n  - id: a\n    roots: [y]\n"))
	require.Error(t, err, "duplicate ids must be rejected")

	_, err = LoadPolicy(write("undeclared.yaml", "modules:\n  - id: a\n    roots: [x]\n    requires: [ghost]\n"))
	require.Error(t, err, "requires must name declared modules")

	_, err = LoadPolicy(write("noroots.yaml", "modules:\n  - id: a\n"))
	require.Error(t, err, "modules need roots")

	_, err = LoadPolicy(write("ok.yaml", "modules:\n  - id: a\n    roots: [x]\n    requires: []\n"))
	require.NoError(t, err)
}

func TestFindViolationsRequires(t *testing.T) {
	p := testPolicy()
	g := ImportGraph{
		"github.com/damien1141/a1/moda/pkg": {"github.com/damien1141/a1/modb/pkg", "fmt"},
		"github.com/damien1141/a1/modb/pkg": {},
	}
	vs := FindViolations(g, p, nil)
	require.Len(t, vs, 1)
	assert.Equal(t, "requires", vs[0].Kind)
	assert.Equal(t, "a", vs[0].FromModule)
	assert.Equal(t, "b", vs[0].ToModule)
	assert.Equal(t, "requires|a|b", vs[0].Fingerprint)

	// Declaring the edge makes it legal.
	p.Modules[0].Requires = []string{"b"}
	assert.Empty(t, FindViolations(g, p, nil))

	// Intra-module edges are never violations.
	g2 := ImportGraph{"github.com/damien1141/a1/moda/one": {"github.com/damien1141/a1/moda/two"}}
	assert.Empty(t, FindViolations(g2, p, nil))

	// External imports are not boundary material.
	g3 := ImportGraph{"github.com/damien1141/a1/moda/pkg": {"github.com/other/thing"}}
	assert.Empty(t, FindViolations(g3, p, nil))
}

func TestFindViolationsChangedFilter(t *testing.T) {
	p := testPolicy()
	g := ImportGraph{
		"github.com/damien1141/a1/moda/pkg": {"github.com/damien1141/a1/modb/pkg"},
	}
	// The breach lives in an unchanged package: --changed must not see it.
	changed := map[string]bool{"github.com/damien1141/a1/modc/other": true}
	assert.Empty(t, FindViolations(g, p, changed))

	// Once the breaching package is touched, it fails.
	changed = map[string]bool{"github.com/damien1141/a1/moda/pkg": true}
	vs := FindViolations(g, p, changed)
	require.Len(t, vs, 1)
	assert.Equal(t, "requires|a|b", vs[0].Fingerprint)
}

func TestFindViolationsCycles(t *testing.T) {
	p := testPolicy()
	g := ImportGraph{
		"github.com/damien1141/a1/moda/pkg": {"github.com/damien1141/a1/modb/pkg"},
		"github.com/damien1141/a1/modb/pkg": {"github.com/damien1141/a1/moda/pkg"},
	}
	vs := FindViolations(g, p, nil)
	// Two requires breaches (a->b, b->a) plus the cycle, reported once.
	var cycles []Violation
	for _, v := range vs {
		if v.Kind == "cycle" {
			cycles = append(cycles, v)
		}
	}
	require.Len(t, cycles, 1, "the cycle must be reported exactly once")
	assert.Equal(t, "cycle|a<-b<-a", cycles[0].Fingerprint, "canonical rotation")

	// --changed still sees the cycle even when neither package is touched.
	changed := map[string]bool{}
	vs = FindViolations(g, p, changed)
	found := false
	for _, v := range vs {
		if v.Kind == "cycle" {
			found = true
		}
	}
	assert.True(t, found, "cycles are graph properties, not diff properties")
}

func TestBaselineRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "baseline.json")
	vs := []Violation{
		{Kind: "requires", FromModule: "a", ToModule: "b", Fingerprint: "requires|a|b"},
		{Kind: "requires", FromModule: "b", ToModule: "c", Fingerprint: "requires|b|c"},
	}
	require.NoError(t, SaveBaseline(path, vs, "test debt"))

	b, err := LoadBaseline(path)
	require.NoError(t, err)
	assert.Equal(t, "test debt", b.Note)
	require.Len(t, b.Fingerprints, 2)

	fresh := []Violation{
		{Kind: "requires", FromModule: "a", ToModule: "b", Fingerprint: "requires|a|b"}, // known
		{Kind: "requires", FromModule: "c", ToModule: "a", Fingerprint: "requires|c|a"}, // new
	}
	got := b.NewViolations(fresh)
	require.Len(t, got, 1)
	assert.Equal(t, "requires|c|a", got[0].Fingerprint)

	// A missing baseline file is an empty baseline, not an error.
	b2, err := LoadBaseline(filepath.Join(dir, "missing.json"))
	require.NoError(t, err)
	assert.Empty(t, b2.Fingerprints)
	assert.Len(t, b2.NewViolations(fresh), 2)
}

// TestRealRepoGreen is the adoption smoke test: the shipped policy over the
// real import graph must leave zero NEW violations — every existing breach is
// frozen in architecture-baseline.json. A new breach anywhere in the repo
// fails this test (and the make gate).
func TestRealRepoGreen(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-repo graph build in short mode")
	}
	root := filepath.Join("..", "..")
	policyPath := filepath.Join(root, "architecture-policy.yaml")
	if _, err := os.Stat(policyPath); err != nil {
		t.Skip("architecture-policy.yaml not present")
	}
	policy, err := LoadPolicy(policyPath)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	graph, err := BuildGraph(ctx, root)
	require.NoError(t, err)
	require.NotEmpty(t, graph)

	violations := FindViolations(graph, policy, nil)
	baseline, err := LoadBaseline(filepath.Join(root, "architecture-baseline.json"))
	require.NoError(t, err)

	fresh := baseline.NewViolations(violations)
	if len(fresh) > 0 {
		t.Errorf("new boundary breaches (fix the code or adopt the debt):\n  %s",
			joinStrings(violationStrings(fresh)))
	}
}

func violationStrings(vs []Violation) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		out = append(out, v.String())
	}
	return out
}

func joinStrings(ss []string) string {
	s := ""
	for i, x := range ss {
		if i > 0 {
			s += "\n  "
		}
		s += x
	}
	return s
}
