package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/approval"
)

// askState is the approval dialog's state: whether it is open, what it says
// about the call, the authorization chosen and the channel the answer goes
// back on. It is embedded in app, so the dialog reads a.askOpen and the rest
// as its own fields.
type askState struct {
	askOpen *ui.Signal[bool]
	// askName is the call's one-line label for the approval log; askHead,
	// askBody and askWhere are what the dialog shows instead: what the call
	// will do in plain words, the command or address it runs, and where a
	// file lands. askMeta names the tool and the mode.
	askName  *ui.Signal[string]
	askHead  *ui.Signal[string]
	askBody  *ui.Signal[string]
	askWhere *ui.Signal[string]
	// askCommand is the whole command a shell call runs, masked, with its
	// line breaks kept: the dialog shows it in a scrollable block so a long
	// or multi-line script is never cut off. It is empty for other tools.
	askCommand *ui.Signal[string]
	// askPreview is the redacted diff preview of an edit_file or write_file
	// call, and askPreviewMore how many of its lines did not fit.
	askPreview     *ui.Signal[[]previewLine]
	askPreviewMore *ui.Signal[int]
	askMeta        *ui.Signal[string]
	// askMode is the approval mode the dialog names, askScope the chosen
	// authorization (once, this session, always), and askRememberable whether
	// remembering for the session applies to this call. askRisk is the call's
	// risk tier: medium calls preselect "don't ask again" for the session,
	// high calls start at "only this once".
	askMode         *ui.Signal[string]
	askScope        *ui.Signal[int]
	askRememberable *ui.Signal[bool]
	askRisk         *ui.Signal[approval.Risk]
	// askWhy is the reason an Ask carries (a sandbox rule, say) and askBasis
	// where the ask came from: a rule, the mode or nothing recognized the
	// call. askKey is the call-level key the session remember stores, and
	// askAlwaysable whether a persistent rule applies. askSuggested is the
	// scope preselected as the suggested answer (never always); askReason
	// and askReasonOpen are the deny-with-reason box.
	askWhy                 *ui.Signal[string]
	askBasis               *ui.Signal[approval.Basis]
	askKey                 *ui.Signal[string]
	askAlwaysable          *ui.Signal[bool]
	askSuggested           *ui.Signal[int]
	askReason              *ui.Signal[string]
	askReasonOpen          *ui.Signal[bool]
	askRulePath, askRuleOp string
	askTool, askArgs       string
	// askOpenedAt is when the dialog opened, for the quiet window that
	// ignores a stray Escape meant for the window behind it.
	askOpenedAt time.Time
	askReply    chan approval.Reply
}

// newAskState makes the dialog's signals with the defaults it opens with.
func newAskState(base approval.Mode) askState {
	return askState{
		askOpen:         ui.NewSignal(false),
		askName:         ui.NewSignal(""),
		askHead:         ui.NewSignal(""),
		askBody:         ui.NewSignal(""),
		askWhere:        ui.NewSignal(""),
		askCommand:      ui.NewSignal(""),
		askPreview:      ui.NewSignalFunc[[]previewLine](nil, nil),
		askPreviewMore:  ui.NewSignal(0),
		askMeta:         ui.NewSignal(""),
		askMode:         ui.NewSignal(base.Title()),
		askScope:        ui.NewSignal(scopeOnce),
		askRememberable: ui.NewSignal(true),
		askRisk:         ui.NewSignal(approval.RiskLow),
		askWhy:          ui.NewSignal(""),
		askBasis:        ui.NewSignal(approval.BasisUnchecked),
		askKey:          ui.NewSignal(""),
		askSuggested:    ui.NewSignal(scopeOnce),
		askReason:       ui.NewSignal(""),
		askReasonOpen:   ui.NewSignal(false),
		askAlwaysable:   ui.NewSignal(false),
	}
}
