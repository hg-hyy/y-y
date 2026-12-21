package app

// glassOn reports whether floating controls draw the glass blur material;
// unset means on, and false degrades it to a solid fill.
func (c config) glassOn() bool { return c.Glass == nil || *c.Glass }
