// Package repairflow owns the seven-state repair workflow.
//
// The states and their order live here, and only here. Every status write for a
// repair order must go through Next: guards, timestamps, and log actions are
// derived from the transition, so callers cannot skip states or forget side
// effects. (An agent tool used to write closed directly from any state — this
// package is what makes that impossible.)
package repairflow

import (
	"fmt"
	"time"

	"github.com/ems/backend/internal/model"
)

// Transition is one legal state change with the side effects it carries.
type Transition struct {
	From    model.RepairStatus
	To      model.RepairStatus
	Action  string // RepairLog action
	Content string // RepairLog content, unless the caller overrides it

	// Timestamps set on the order when this transition applies.
	SetStartedAt   bool
	SetCompletedAt bool
	SetConfirmedAt bool
	SetAuditedAt   bool
	SetClosedAt    bool

	// ClearConfirmedAt backs out of the confirmed state on a rejected audit.
	ClearConfirmedAt bool

	// EquipmentBackToRunning flips the equipment from maintenance to running.
	// Only the audit approval (the real completion of the work) does this.
	EquipmentBackToRunning bool
}

var fromPending = []Transition{
	{From: model.RepairPending, To: model.RepairAssigned, Action: "assigned", Content: "工单已指派"},
}

var fromAssigned = []Transition{
	{From: model.RepairAssigned, To: model.RepairInProgress, Action: "started", Content: "开始维修", SetStartedAt: true},
}

var fromInProgress = []Transition{
	{From: model.RepairInProgress, To: model.RepairTesting, Action: "status_changed", Content: "维修完成，等待报修人确认", SetCompletedAt: true},
	{From: model.RepairInProgress, To: model.RepairConfirmed, Action: "status_changed", Content: "维修完成，等待审核", SetCompletedAt: true},
}

var fromTesting = []Transition{
	{From: model.RepairTesting, To: model.RepairConfirmed, Action: "confirmed", Content: "确认维修完成", SetConfirmedAt: true},
	{From: model.RepairTesting, To: model.RepairInProgress, Action: "rejected", Content: "确认不通过"},
}

var fromConfirmed = []Transition{
	{From: model.RepairConfirmed, To: model.RepairAudited, Action: "audit_submitted", Content: "送交审核"},
	{From: model.RepairConfirmed, To: model.RepairInProgress, Action: "audit_rejected", Content: "审核不通过", ClearConfirmedAt: true},
}

var fromAudited = []Transition{
	{
		From: model.RepairAudited, To: model.RepairClosed,
		Action: "audited", Content: "审核通过，工单关闭",
		SetAuditedAt: true, SetClosedAt: true, EquipmentBackToRunning: true,
	},
}

// transitions indexes the legal moves by their source state.
var transitions = map[model.RepairStatus][]Transition{
	model.RepairPending:    fromPending,
	model.RepairAssigned:   fromAssigned,
	model.RepairInProgress: fromInProgress,
	model.RepairTesting:    fromTesting,
	model.RepairConfirmed:  fromConfirmed,
	model.RepairAudited:    fromAudited,
}

// Next validates and applies a state transition.
//
// It returns the new status, the log entry to append (action and content), and
// the mutations to make on the order (status and timestamps) via Apply. An
// illegal move is an error naming the current state — the message is what an
// operator sees in the API response, so it stays in Chinese.
func Next(current model.RepairStatus, to model.RepairStatus) (Transition, error) {
	for _, t := range transitions[current] {
		if t.To == to {
			return t, nil
		}
	}
	return Transition{}, fmt.Errorf("非法状态流转: %s → %s", current, to)
}

// MustNext is Next for transitions the type system already guarantees (the
// caller switches on a constant that only exists for a legal source state).
func MustNext(current model.RepairStatus, to model.RepairStatus) Transition {
	t, err := Next(current, to)
	if err != nil {
		panic(err)
	}
	return t
}

// Apply mutates an order for a transition: status plus every timestamp it
// carries. It does not persist; callers save through their own repository.
func Apply(order *model.RepairOrder, t Transition, now time.Time) {
	order.Status = t.To
	if t.SetStartedAt && order.StartedAt == nil {
		order.StartedAt = &now
	}
	if t.SetCompletedAt && order.CompletedAt == nil {
		order.CompletedAt = &now
	}
	if t.SetConfirmedAt {
		order.ConfirmedAt = &now
	}
	if t.SetAuditedAt {
		order.AuditedAt = &now
	}
	if t.SetClosedAt {
		order.ClosedAt = &now
	}
	if t.ClearConfirmedAt {
		order.ConfirmedAt = nil
	}
}

// IsTerminal reports whether the state has no further legal moves.
func IsTerminal(status model.RepairStatus) bool {
	return len(transitions[status]) == 0
}
