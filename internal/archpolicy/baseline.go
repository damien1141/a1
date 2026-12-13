package archpolicy

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// Baseline freezes the set of violations that exist TODAY so the gate only
// fails on new ones. ZCode's shape: a list of fingerprints plus provenance.
// A missing baseline file is an empty baseline (adopt creates it).
type Baseline struct {
	Generated    time.Time `json:"generated"`
	Note         string    `json:"note,omitempty"`
	Fingerprints []string  `json:"fingerprints"`
}

// LoadBaseline reads a baseline file; a missing file yields an empty
// baseline (the gate then fails on every existing violation — adopt first).
func LoadBaseline(path string) (*Baseline, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &Baseline{}, nil
		}
		return nil, fmt.Errorf("archpolicy: read baseline: %w", err)
	}
	var b Baseline
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, fmt.Errorf("archpolicy: parse baseline: %w", err)
	}
	return &b, nil
}

// CoverSet returns the baseline as a lookup set.
func (b *Baseline) CoverSet() map[string]bool {
	set := make(map[string]bool, len(b.Fingerprints))
	for _, fp := range b.Fingerprints {
		set[fp] = true
	}
	return set
}

// NewViolations filters a violation list down to the ones the baseline does
// not cover — the ones that should fail the gate.
func (b *Baseline) NewViolations(vs []Violation) []Violation {
	covered := b.CoverSet()
	var out []Violation
	for _, v := range vs {
		if !covered[v.Fingerprint] {
			out = append(out, v)
		}
	}
	return out
}

// SaveBaseline writes the fingerprints of the given violations to path.
func SaveBaseline(path string, vs []Violation, note string) error {
	b := Baseline{
		Generated:    time.Now().UTC(),
		Note:         note,
		Fingerprints: make([]string, 0, len(vs)),
	}
	for _, v := range vs {
		b.Fingerprints = append(b.Fingerprints, v.Fingerprint)
	}
	sortStrings(b.Fingerprints)
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("archpolicy: write baseline: %w", err)
	}
	return nil
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
