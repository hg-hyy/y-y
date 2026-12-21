// The glass layer rules: glass is a tint over a backdrop blur for floating
// surfaces, limited in number per screen, with a solid fallback when blur is
// turned off. The full rules live in docs/2026-12-21-dsh-go-ui-borrow.md §5.4:
// no animated content inside a blur layer, at most MaxGlassLayers real blurs
// on one screen, and a blurEnabled=false degrade.
package kit

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MaxGlassLayers is the most real blur layers one screen may show. archtest
// counts kit.GlassLayer uses in internal/app against it.
const MaxGlassLayers = 3

// GlassLayer is one glass surface: its tint and whether it reacts to press
// and hover. It wraps mygo's glass material so the blur can be turned off in
// one place.
type GlassLayer struct {
	Tint        style.Color
	Interactive bool
}

// Material returns the glass material while blur is on, and nil while it is
// off so the element's own solid Background shows instead.
func (g GlassLayer) Material(blur bool) ui.Material {
	if !blur {
		return nil
	}
	return glass.Glass{Style: glass.Regular, Tint: g.Tint, Interactive: g.Interactive}
}
