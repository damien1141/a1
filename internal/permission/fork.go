package permission

// ForkChildGate returns a gate for a child branch spawned from parent.
//
// The child inherits the parent's current label (L0c := Lp) and shares its
// effect log E, so the branch cannot start from an unconstrained top label —
// which would be an illicit laundering path for confidential data the parent
// already ingested. The parent's label is never mutated by the child; only an
// explicit merge at the parent does that (APPA §6, Theorem 8).
//
// The child's policy is the parent's policy with the mode replaced, so the
// role's readonly/headless folding still applies. Pending acceptances do not
// cross the boundary: a child must obtain its own acceptance for any narrowing
// it performs inside the branch.
func ForkChildGate(parent *StaticGate, mode Mode) *StaticGate {
	child := &StaticGate{
		Policy:    parent.Policy,
		Workspace: parent.Workspace,
		bashAllow: parent.bashAllow,
		bashDeny:  parent.bashDeny,
		contracts: parent.contracts,
		recovery:  parent.recovery,
		resolver:  parent.resolver,
		// The risk classifier crosses the boundary with the child: a
		// spawned branch with BashDefault=Allow is exactly where a
		// novel destructive command would otherwise run unchallenged.
		riskClassifier: parent.riskClassifier,
		trajectory:     forkTrajectory(parent.trajectory),
	}
	child.Policy.Mode = AttenuateMode(parent.Policy.Mode, mode)
	// A child branch never inherits the parent's session-wide overrides:
	// the parent may be in allow-all for convenience, but a spawned branch
	// must still answer to the algebra.
	child.Policy.DangerouslyAllowAll = false
	child.Policy.AllowAllSession = false
	if mode == ModeReadonly || mode == ModeHeadlessStrict {
		child.Policy.BashDefault = Allow
	}
	return child
}

// AttenuateMode clamps a child's requested mode to the parent's authority
// (Turnstone #7: child grants ⊆ parent grants, monotonically). A
// restrictive parent propagates: a readonly or headless-strict parent
// spawns a readonly / headless-strict child no matter what role was
// requested — the child surfaces what it could not do, and the decision
// routes up to the root principal instead of being improvised ("a parent
// inventing an approval it never held is the tricked-judge case wearing a
// manager's badge"). A permissive parent (interactive / autopilot / yolo)
// may spawn any role mode.
//
// Fully-autonomous runs (yolo) are the documented exception: authorization
// is frozen at launch, so a yolo parent spawns what the role asks.
func AttenuateMode(parent, requested Mode) Mode {
	switch parent {
	case ModeReadonly, ModeHeadlessStrict:
		return parent
	default:
		return requested
	}
}

// forkTrajectory copies the parent's trajectory state into a child-local one.
// The label and effect log are shared by reference (E is tree-wide), while the
// acceptances and rulings start empty because they are scope-bound.
func forkTrajectory(parent *TrajectoryState) *TrajectoryState {
	if parent == nil {
		return NewTrajectoryState()
	}
	return &TrajectoryState{
		Label:             parent.Label,
		Effects:           parent.Effects,
		AcceptedNarrowing: make(map[string]bool),
		Rulings:           NewRulingLog(),
	}
}

// StaticGateOf unwraps g to the underlying StaticGate, or nil when there is
// none (AllowAll, a nil gate, an unknown wrapper).
func StaticGateOf(g Gate) *StaticGate {
	for g != nil {
		switch x := g.(type) {
		case *StaticGate:
			return x
		case *SessionAllowGate:
			g = x.Inner
		case *ConfinementGate:
			g = x.Inner
		default:
			return nil
		}
	}
	return nil
}
