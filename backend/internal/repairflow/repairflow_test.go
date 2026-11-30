package repairflow

import (
	"testing"
	"time"

	"github.com/ems/backend/internal/model"
)

func TestNext_LegalPath(t *testing.T) {
	// The documented happy path must be walkable end to end.
	path := []model.RepairStatus{
		model.RepairPending, model.RepairAssigned, model.RepairInProgress,
		model.RepairTesting, model.RepairConfirmed, model.RepairAudited, model.RepairClosed,
	}
	for i := 0; i < len(path)-1; i++ {
		if _, err := Next(path[i], path[i+1]); err != nil {
			t.Fatalf("legal step %s → %s rejected: %v", path[i], path[i+1], err)
		}
	}
}

func TestNext_SkippingStatesIsIllegal(t *testing.T) {
	// The agent tool used to write closed from any state. Every skip must fail.
	skips := [][2]model.RepairStatus{
		{model.RepairPending, model.RepairClosed},
		{model.RepairPending, model.RepairInProgress},
		{model.RepairPending, model.RepairAudited},
		{model.RepairAssigned, model.RepairClosed},
		{model.RepairAssigned, model.RepairTesting},
		{model.RepairInProgress, model.RepairClosed},
		{model.RepairInProgress, model.RepairAudited},
		{model.RepairTesting, model.RepairClosed},
		{model.RepairTesting, model.RepairAudited},
		{model.RepairConfirmed, model.RepairClosed},
	}
	for _, p := range skips {
		if _, err := Next(p[0], p[1]); err == nil {
			t.Errorf("skip %s → %s must be rejected", p[0], p[1])
		}
	}
}

func TestNext_BackwardMoves(t *testing.T) {
	// Rejection loops are part of the workflow: testing → in_progress (reporter
	// rejected), confirmed → in_progress (audit rejected).
	if _, err := Next(model.RepairTesting, model.RepairInProgress); err != nil {
		t.Errorf("testing → in_progress must be allowed (reporter rejection): %v", err)
	}
	if _, err := Next(model.RepairConfirmed, model.RepairInProgress); err != nil {
		t.Errorf("confirmed → in_progress must be allowed (audit rejection): %v", err)
	}
}

func TestWorkflowShape_MatchesServiceSemantics(t *testing.T) {
	// ConfirmRepair(accepted) is testing -> confirmed; the reporter's sign-off.
	if _, err := Next(model.RepairTesting, model.RepairConfirmed); err != nil {
		t.Errorf("testing -> confirmed must be legal: %v", err)
	}
	// AuditRepair approval is confirmed -> audited -> closed (two hops).
	if _, err := Next(model.RepairConfirmed, model.RepairAudited); err != nil {
		t.Errorf("confirmed -> audited must be legal: %v", err)
	}
	if _, err := Next(model.RepairAudited, model.RepairClosed); err != nil {
		t.Errorf("audited -> closed must be legal: %v", err)
	}
	// And testing -> audited must NOT be (that was the bug the test had).
	if _, err := Next(model.RepairTesting, model.RepairAudited); err == nil {
		t.Error("testing -> audited must stay illegal")
	}
}

func TestApply_Timestamps(t *testing.T) {
	now := time.Now()

	t.Run("start sets started_at once", func(t *testing.T) {
		earlier := now.Add(-time.Hour)
		order := &model.RepairOrder{StartedAt: &earlier}
		Apply(order, MustNext(model.RepairAssigned, model.RepairInProgress), now)
		if order.StartedAt != &earlier {
			t.Error("an existing started_at must not be overwritten")
		}
	})

	t.Run("confirm sets completed_at", func(t *testing.T) {
		order := &model.RepairOrder{}
		Apply(order, MustNext(model.RepairInProgress, model.RepairConfirmed), now)
		if order.CompletedAt == nil {
			t.Error("confirmed transition must set completed_at")
		}
	})

	t.Run("audit approval closes everything", func(t *testing.T) {
		order := &model.RepairOrder{}
		tr := MustNext(model.RepairAudited, model.RepairClosed)
		Apply(order, tr, now)
		if order.AuditedAt == nil || order.ClosedAt == nil {
			t.Error("close must set audited_at and closed_at")
		}
		if !tr.EquipmentBackToRunning {
			t.Error("close must carry the equipment-back-to-running effect")
		}
	})

	t.Run("audit rejection clears confirmed_at", func(t *testing.T) {
		stamp := now.Add(-time.Hour)
		order := &model.RepairOrder{ConfirmedAt: &stamp}
		Apply(order, MustNext(model.RepairConfirmed, model.RepairInProgress), now)
		if order.ConfirmedAt != nil {
			t.Error("audit rejection must clear confirmed_at")
		}
		if order.Status != model.RepairInProgress {
			t.Errorf("expected in_progress after rejection, got %s", order.Status)
		}
	})
}

func TestIsTerminal(t *testing.T) {
	if !IsTerminal(model.RepairClosed) {
		t.Error("closed must be terminal")
	}
	for _, s := range []model.RepairStatus{
		model.RepairPending, model.RepairAssigned, model.RepairInProgress,
		model.RepairTesting, model.RepairConfirmed, model.RepairAudited,
	} {
		if IsTerminal(s) {
			t.Errorf("%s must not be terminal", s)
		}
	}
}

func TestEveryStateHasTransitionsOrIsTerminal(t *testing.T) {
	// A typo in the transition table would strand a state silently.
	for _, s := range []model.RepairStatus{
		model.RepairPending, model.RepairAssigned, model.RepairInProgress,
		model.RepairTesting, model.RepairConfirmed, model.RepairAudited, model.RepairClosed,
	} {
		_, legal := Next(s, model.RepairClosed)
		_ = legal
		if len(transitions[s]) == 0 && !IsTerminal(s) {
			t.Errorf("state %s has no transitions and is not marked terminal", s)
		}
	}
}
