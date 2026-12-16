package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// InstallText writes a SKILL.md given as text into the person's skills folder
// as <name>/SKILL.md. name may be empty, in which case the name in the front
// matter is used. An existing skill with the same name is replaced only when
// force is true. It returns the installed name, the SKILL.md path and whether
// an older copy was replaced.
func InstallText(name, content string, force bool) (installedName, path string, replaced bool, err error) {
	name = strings.TrimSpace(name)
	content = strings.ReplaceAll(content, "\r\n", "\n")
	if strings.TrimSpace(content) == "" {
		return "", "", false, fmt.Errorf("the SKILL.md content is empty")
	}
	if name != "" && !validSkillName(name) {
		return "", "", false, fmt.Errorf("skill name %q is not a safe folder name", name)
	}
	meta := FrontMatter(content)
	metaName := strings.TrimSpace(meta["name"])
	if name == "" {
		name = metaName
	} else if metaName != "" && metaName != name {
		return "", "", false, fmt.Errorf("the SKILL.md names the skill %q, not %q; use the same name or change the front matter", metaName, name)
	}
	if name == "" {
		return "", "", false, fmt.Errorf("give a name, or put name: in the SKILL.md front matter")
	}
	if !validSkillName(name) {
		return "", "", false, fmt.Errorf("skill name %q is not a safe folder name", name)
	}
	if strings.TrimSpace(meta["description"]) == "" {
		return "", "", false, fmt.Errorf("the SKILL.md needs a front matter block with name and description (--- ... ---)")
	}
	root, err := skillsDir()
	if err != nil {
		return "", "", false, err
	}
	dest := filepath.Join(root, name)
	if _, statErr := os.Stat(dest); statErr == nil {
		if !force {
			return "", "", false, fmt.Errorf("skill %q is already installed at %s; pass force to replace it", name, dest)
		}
		if err := os.RemoveAll(dest); err != nil {
			return "", "", false, fmt.Errorf("could not replace %s: %w", dest, err)
		}
		replaced = true
	} else if !os.IsNotExist(statErr) {
		return "", "", false, statErr
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return "", "", false, err
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	path = filepath.Join(dest, "SKILL.md")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		_ = os.RemoveAll(dest)
		return "", "", false, fmt.Errorf("could not write %s: %w", path, err)
	}
	return name, path, replaced, nil
}
