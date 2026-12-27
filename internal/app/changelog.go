package app

import (
	_ "embed"
	"strings"

	"yy/internal/packed"
	"yy/internal/ui/kit"
)

// changelogMD is the repository's CHANGELOG.md, embedded gzip-compressed so
// the settings page can show the release notes of the running version when
// no update is pending. internal/archtest keeps this copy identical to the
// root file, which `mygo build` turns into the update manifest's notes, and
// keeps changelog.md.gz in sync with it (scripts/pack_text.py).
//
//go:embed changelog.md.gz
var changelogMDGZ []byte

// changelogZH is the Chinese changelog shown when the interface is in
// Chinese: the English CHANGELOG.md stays the release's own notes, and
// this file holds their Chinese form, section for section.
//
//go:embed changelog.zh.md.gz
var changelogZHGZ []byte

var (
	changelogMD = packed.Text("changelog.md.gz", changelogMDGZ)
	changelogZH = packed.Text("changelog.zh.md.gz", changelogZHGZ)
)

// localizedReleaseNotes returns the Chinese section for version when the
// interface is Chinese and the embedded Chinese changelog has one, else
// notes as given.
func localizedReleaseNotes(version, notes string) string {
	if kit.IsChinese() {
		if zh := releaseNotesFor(changelogZH, version); zh != "" {
			return zh
		}
	}
	return notes
}

// currentReleaseNotes returns the notes the settings show when no update
// is pending: the running version's section, or the newest section for a
// development build, in the interface language when it is known.
func currentReleaseNotes(version string) string {
	if kit.IsChinese() {
		if notes := releaseNotesFor(changelogZH, version); notes != "" {
			return notes
		}
		return latestReleaseNotes(changelogZH)
	}
	if notes := releaseNotesFor(changelogMD, version); notes != "" {
		return notes
	}
	return latestReleaseNotes(changelogMD)
}

// releaseNotesFor returns the notes of version's section of a Markdown
// changelog: the text under "## <version>" (or "## [<version>]", with
// anything after the version allowed) up to the next "## " heading,
// ignoring headings inside code fences. Empty when there is no such
// section.
func releaseNotesFor(changelog, version string) string {
	changelog = strings.ReplaceAll(changelog, "\r\n", "\n")
	version = strings.TrimPrefix(version, "v")
	var b strings.Builder
	found := false
	fence := byte(0)
	for _, line := range strings.Split(changelog, "\n") {
		trimmed := strings.TrimLeft(line, " ")
		indent := len(line) - len(trimmed)
		if indent <= 3 && len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') &&
			trimmed[1] == trimmed[0] && trimmed[2] == trimmed[0] {
			if fence == 0 {
				fence = trimmed[0]
			} else if fence == trimmed[0] {
				fence = 0
			}
			if found {
				b.WriteString(line)
				b.WriteString("\n")
			}
			continue
		}
		if fence == 0 && strings.HasPrefix(line, "## ") {
			if found {
				break
			}
			fields := strings.Fields(line[3:])
			if len(fields) > 0 && headingVersion(fields[0]) == version {
				found = true
			}
			continue
		}
		if found {
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	return strings.TrimSpace(b.String())
}

// latestReleaseNotes returns the notes of the newest section of a
// changelog: what a development build, whose version has no section of
// its own, shows on the release notes card.
func latestReleaseNotes(changelog string) string {
	changelog = strings.ReplaceAll(changelog, "\r\n", "\n")
	fence := byte(0)
	for _, line := range strings.Split(changelog, "\n") {
		trimmed := strings.TrimLeft(line, " ")
		indent := len(line) - len(trimmed)
		if indent <= 3 && len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') &&
			trimmed[1] == trimmed[0] && trimmed[2] == trimmed[0] {
			if fence == 0 {
				fence = trimmed[0]
			} else if fence == trimmed[0] {
				fence = 0
			}
			continue
		}
		if fence == 0 && strings.HasPrefix(line, "## ") {
			if fields := strings.Fields(line[3:]); len(fields) > 0 {
				return releaseNotesFor(changelog, headingVersion(fields[0]))
			}
		}
	}
	return ""
}

// latestVersion returns the version of the newest section of a changelog.
func latestVersion(changelog string) string {
	changelog = strings.ReplaceAll(changelog, "\r\n", "\n")
	fence := byte(0)
	for _, line := range strings.Split(changelog, "\n") {
		trimmed := strings.TrimLeft(line, " ")
		indent := len(line) - len(trimmed)
		if indent <= 3 && len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') &&
			trimmed[1] == trimmed[0] && trimmed[2] == trimmed[0] {
			if fence == 0 {
				fence = trimmed[0]
			} else if fence == trimmed[0] {
				fence = 0
			}
			continue
		}
		if fence == 0 && strings.HasPrefix(line, "## ") {
			if fields := strings.Fields(line[3:]); len(fields) > 0 {
				return headingVersion(fields[0])
			}
		}
	}
	return ""
}

// headingVersion reads the version from "1.2.0", "[1.2.0]" or
// "[1.2.0](link)", the shapes a Keep a Changelog heading uses.
func headingVersion(s string) string {
	if rest, ok := strings.CutPrefix(s, "["); ok {
		s, _, _ = strings.Cut(rest, "]")
	}
	return strings.TrimPrefix(s, "v")
}
