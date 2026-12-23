// Persona: the person's own tone and behaviour instructions, appended to
// the system prompt after the reply style. Empty adds nothing.
package app

import "strings"

// personaNote wraps the persona text so the model knows it is the person's
// standing instruction.
func personaNote(persona string) string {
	persona = strings.TrimSpace(persona)
	if persona == "" {
		return ""
	}
	return "The person's standing persona and instructions (follow them within your tool, safety and approval rules):\n" + persona
}

// withPersona appends the persona when one is set; empty returns text as it
// was.
func withPersona(text, persona string) string {
	note := personaNote(persona)
	if note == "" {
		return text
	}
	return text + "\n\n" + note
}

// withPreferences adds the persona and the follow-up note after the reply
// style; both are off by default, so the default prompt stays as it was.
func withPreferences(text string, cfg config) string {
	return withFollowUps(withPersona(text, cfg.personaText()), cfg.followUpsOn())
}
