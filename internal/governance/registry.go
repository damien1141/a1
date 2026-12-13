// Package governance is a1's invariant registry: the catalog of
// mechanically checkable claims that a1's mechanisms must uphold, ported
// in spirit from Turnstone's HYPOTHESIS.md appendix + PRIMER.md
// ("the formal version, used as a checklist, has caught real bugs").
//
// The registry is the audit surface: every invariant names the mechanism
// that enforces it and the test that checks it. An invariant with no
// test is a claim, not a guarantee — Status makes that visible.
//
// The five invariants are Turnstone's, adapted to a1's architecture:
//
//	G1 replay determinism      — pinned model/tool outputs → identical behavior
//	G2 gate-never-loosens      — a rule refusal beats any later approval
//	G3 gate purity             — the deterministic gate path touches no I/O
//	G4 crash-resume trichotomy — an unfinished dispatch is "unknown", never "none"
//	G5 authority attenuation   — a child can never self-grant beyond its mode
package governance

// Status describes how an invariant is held.
type Status string

const (
	// StatusPropertyTested: a property test exercises the invariant now.
	StatusPropertyTested Status = "property-tested"
	// StatusEnforced: the mechanism upholds it, covered by example tests,
	// but no randomized property test exists yet.
	StatusEnforced Status = "enforced"
	// StatusDocumented: the claim is real but held by convention/review
	// only — the weakest status, visible on purpose.
	StatusDocumented Status = "documented"
)

// Invariant is one entry in the registry.
type Invariant struct {
	ID           string // stable identifier (INV-G1..)
	Name         string
	Statement    string // the claim, one sentence
	Mechanism    string // what in a1 upholds it
	PropertyTest string // package.TestName that checks it ("" = none yet)
	Status       Status
}

// Registry is the catalog. Order is stable; IDs never change.
var Registry = []Invariant{
	{
		ID:        "INV-G1",
		Name:      "replay determinism",
		Statement: "With model and tool outputs pinned, a session replays to byte-identical behavior.",
		Mechanism: "append-only JSONL session log; BuildContext is a pure projection over stored entries.",
		// Property test deferred: needs an engine harness with a canned
		// llm.Client. The projection-level purity is exercised by G3's
		// determinism property; the session round-trip by session tests.
		PropertyTest: "",
		Status:       StatusEnforced,
	},
	{
		ID:           "INV-G2",
		Name:         "gate-never-loosens",
		Statement:    "An action refused by a rule (deny list, stated BashDefault=Deny, mode fold) stays refused even if a later stage would approve it.",
		Mechanism:    "checkBash evaluates deny before allow/classifier/JEV; the read-only classifier and JEV only ever tighten.",
		PropertyTest: "internal/governance.TestPropertyGateNeverLoosens",
		Status:       StatusPropertyTested,
	},
	{
		ID:           "INV-G3",
		Name:         "gate purity",
		Statement:    "The deterministic gate decision path performs no I/O; the same request always yields the same verdict.",
		Mechanism:    "regex lists, containment, and the semantic read-only classifier are pure; JEV and Authority are declared external seams, never on the default path.",
		PropertyTest: "internal/governance.TestPropertyGatePurity",
		Status:       StatusPropertyTested,
	},
	{
		ID:           "INV-G4",
		Name:         "crash-resume trichotomy",
		Statement:    "A tool dispatch interrupted by a crash yields exactly one synthetic result labeled unknown — never none, never success.",
		Mechanism:    "appendInterruptedRepairs emits one synthetic per dangling call per build; the tree is never mutated.",
		PropertyTest: "internal/governance.TestPropertyCrashResumeTrichotomy",
		Status:       StatusPropertyTested,
	},
	{
		ID:           "INV-G5",
		Name:         "authority attenuation",
		Statement:    "A child agent can never self-grant a scope its assigned mode refuses; out-of-scope requests fold to Ask (routed up) or Deny.",
		Mechanism:    "ChildPolicy sets the mode; the mode fold applies to children exactly as to parents, and BashDefault=Allow cannot bypass it. Spawn-time: ForkChildGate clamps the requested role mode via AttenuateMode — a restrictive parent (readonly/headless-strict) propagates, so a child never holds a broader mode than its parent.",
		PropertyTest: "internal/governance.TestPropertyChildAttenuation",
		Status:       StatusPropertyTested,
	},
}

// ByID looks an invariant up by stable ID.
func ByID(id string) (Invariant, bool) {
	for _, inv := range Registry {
		if inv.ID == id {
			return inv, true
		}
	}
	return Invariant{}, false
}
