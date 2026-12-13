package eval

import (
	"context"
	"fmt"
)

// Two-arm lift harness (Turnstone #4, arms+injection): each case runs
// N times WITH the skill injected (treatment) and N WITHOUT (control);
// lift = treatment_rate − control_rate. Scoring is the deterministic
// tool-log scorer (adherence.go) — no judge.
//
// The injection seam is identified for the real runner: the engine's
// PendingSkills option feeds pendingSkillsInstruction, which tells the
// model to read the skill files before responding. Treatment arm sets
// PendingSkills=[skill.Name]; control arm leaves it empty. The engine
// runner (Loop event capture over a configured model) is the remaining
// plumbing; ScriptedRunner below proves the machinery hermetically.

// Arm selects which side of the lift a run belongs to.
type Arm int

const (
	// ArmControl: the run sees no skill.
	ArmControl Arm = iota
	// ArmTreatment: the run sees the skill injected.
	ArmTreatment
)

func (a Arm) String() string {
	if a == ArmTreatment {
		return "treatment"
	}
	return "control"
}

// CaseRunner executes one case in one arm and returns the run's
// observable outcome (tool log + final answer content).
type CaseRunner interface {
	RunCase(ctx context.Context, c SkillAdherenceCase, arm Arm) (RunResult, error)
}

// ScriptedRunner returns canned outcomes — hermetic verification of the
// harness (and the --demo surface) without a model endpoint.
type ScriptedRunner struct {
	// Outcomes maps case ID → per-arm run outcomes.
	Outcomes map[string]map[Arm]RunResult
}

func (r ScriptedRunner) RunCase(_ context.Context, c SkillAdherenceCase, arm Arm) (RunResult, error) {
	byArm, ok := r.Outcomes[c.ID]
	if !ok {
		return RunResult{}, fmt.Errorf("no scripted outcomes for case %q", c.ID)
	}
	out, ok := byArm[arm]
	if !ok {
		return RunResult{}, fmt.Errorf("no scripted outcomes for case %q arm %s", c.ID, arm)
	}
	return out, nil
}

// ArmConfig is the run count per arm.
type ArmConfig struct {
	RunsPerArm int
}

// CaseResult is one case's lift measurement.
type CaseResult struct {
	CaseID        string     `json:"case_id"`
	Treatment     []RunScore `json:"treatment"`
	Control       []RunScore `json:"control"`
	TreatmentRate float64    `json:"treatment_rate"`
	ControlRate   float64    `json:"control_rate"`
	Lift          float64    `json:"lift"`
}

// Report is the whole harness outcome.
type Report struct {
	Cases    []CaseResult `json:"cases"`
	MeanLift float64      `json:"mean_lift"`
}

// RunArms drives the runner over every case in both arms, scores each
// run with the case's match mode, and computes rates + lift.
func RunArms(ctx context.Context, cases []SkillAdherenceCase, cfg ArmConfig, runner CaseRunner) (Report, error) {
	if cfg.RunsPerArm <= 0 {
		return Report{}, fmt.Errorf("RunsPerArm must be positive")
	}
	var report Report
	var liftSum float64
	for _, c := range cases {
		var res CaseResult
		res.CaseID = c.ID
		for arm, sink := range map[Arm]*[]RunScore{ArmTreatment: &res.Treatment, ArmControl: &res.Control} {
			for i := 0; i < cfg.RunsPerArm; i++ {
				out, err := runner.RunCase(ctx, c, arm)
				if err != nil {
					return Report{}, fmt.Errorf("case %q arm %s run %d: %w", c.ID, arm, i, err)
				}
				score := ScoreCaseRun(out, c)
				score.PromptVariant = c.PromptVariant(i)
				*sink = append(*sink, score)
			}
		}
		res.TreatmentRate = Rate(res.Treatment)
		res.ControlRate = Rate(res.Control)
		res.Lift = Lift(res.Treatment, res.Control)
		liftSum += res.Lift
		report.Cases = append(report.Cases, res)
	}
	if len(cases) > 0 {
		report.MeanLift = liftSum / float64(len(cases))
	}
	return report, nil
}
