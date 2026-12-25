// The per-turn tool budget: a configured base scaled down by how much of the
// model's context window or the turn's cost cap is already spent, and the
// wrap-up note the model gets once it has used most of that budget.
package app

import "fmt"

const (
	// toolBudgetPressureStart is the share (percent) of the model's context
	// window or the turn's cost cap at which the effective tool budget starts
	// to shrink: a turn holding 70% of the window or the cap still gets the
	// full base, past that it gets fewer calls.
	toolBudgetPressureStart = 70
	// toolBudgetMin is the floor the effective budget shrinks to when the
	// context or cost is at its limit: even a tight turn needs a few calls
	// to finish what it started.
	toolBudgetMin = 10
	// toolBudgetWarnPercent is the share of the effective budget at which the
	// harness tells the model to start wrapping up, before the hard stop.
	toolBudgetWarnPercent = 70
)

const (
	toolBudgetNote     = "The tool budget for this turn is used up (%d calls). Stop calling tools and answer the user with the progress so far."
	toolBudgetWarnNote = "\n[harness] %d of %d tool calls used this turn; start wrapping up: finish the current step, then answer the user with the progress so far."
)

// budgetLocked is the turn's effective tool budget: the configured base,
// scaled down as the turn's context or cost grows toward the model's window
// or the cost cap. A turn holding less than toolBudgetPressureStart of both
// gets the full base; past that the budget shrinks linearly to toolBudgetMin
// at 100%, so a turn that is already expensive wraps up with an answer
// instead of running to the flat cap and being cut off mid-task. A negative
// base is no cap: it stays negative under any pressure.
func (l *turnLimits) budgetLocked() int {
	base := l.budget
	if base < 0 {
		return base
	}
	if base <= 1 {
		return base
	}
	pressure := 0
	if l.window > 0 && l.lastInput > 0 {
		pressure = int(l.lastInput * 100 / int64(l.window))
	}
	if l.costCap > 0 && l.costMicros > 0 {
		if p := int(l.costMicros * 100 / l.costCap); p > pressure {
			pressure = p
		}
	}
	if pressure <= toolBudgetPressureStart {
		return base
	}
	floor := toolBudgetMin
	if base < floor {
		floor = base
	}
	if pressure >= 100 {
		return floor
	}
	return base - (base-floor)*(pressure-toolBudgetPressureStart)/(100-toolBudgetPressureStart)
}

// budgetWarnLocked returns the wrap-up note once the turn has used
// toolBudgetWarnPercent of its effective budget, or "" before that and after
// it has been said once.
func (l *turnLimits) budgetWarnLocked() string {
	if l.budgetWarned {
		return ""
	}
	eff := l.budgetLocked()
	if eff < 0 || l.calls*100 < eff*toolBudgetWarnPercent || l.calls >= eff {
		return ""
	}
	l.budgetWarned = true
	return fmt.Sprintf(toolBudgetWarnNote, l.calls, eff)
}
