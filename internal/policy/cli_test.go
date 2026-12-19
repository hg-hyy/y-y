package policy

import (
	"encoding/json"
	"testing"
)

func bashCommandArgs(command string) string {
	b, _ := json.Marshal(map[string]string{"command": command})
	return string(b)
}

// TestExternalCLIRedLines covers the external CLI rules: read-only forms of
// dbx / playwright-cli / agent-desktop run, sensitive subcommands ask
// (IsDangerousCommand), dbx's --allow-dangerous-sql is refused, and ordinary
// commands are untouched.
func TestExternalCLIRedLines(t *testing.T) {
	allowed := []string{
		"dbx --version",
		"dbx doctor --json",
		"dbx capabilities --json",
		"dbx connections list --json",
		"dbx schema list local --json",
		"dbx schema describe local users --json",
		`dbx query local "select count(*) as total from users" --json`,
		`dbx query local "select * from users" --limit 50 --format csv`,
		"dbx context local --tables users,orders",
		"dbx agent status",
		`sudo dbx query local "select 1" --json`,
		"playwright-cli --help",
		"playwright-cli snapshot",
		"playwright-cli screenshot --json",
		"playwright-cli console",
		"agent-desktop --version",
		"agent-desktop status",
		"agent-desktop permissions --guide",
		"ls -la",
		"go test ./...",
		"git status",
		"npm install",
		"rm -rf ./build",
	}
	for _, cmd := range allowed {
		args := bashCommandArgs(cmd)
		if p := Explain("bash", args); p != nil {
			t.Errorf("Explain(%q) refused: %s", cmd, p.Code)
		}
		if IsDangerousCommand("bash", args) {
			t.Errorf("IsDangerousCommand(%q) = true, want false", cmd)
		}
	}

	asks := []string{
		`dbx query local "update users set name='Ada' where id=1" --allow-writes`,
		`dbx query local --file .\query.sql --allow-writes`,
		"dbx open",
		"dbx agent setup --skills-dir /tmp/skills",
		"dbx something-unknown",
		"playwright-cli open https://example.com",
		"playwright-cli click e2",
		"playwright-cli type e2 hello",
		"playwright-cli install --skills=agents",
		"playwright-cli attach",
		"playwright-cli eval document.cookie",
		"playwright-cli upload e1 ./secret.txt",
		"agent-desktop click --json",
		"agent-desktop type --text hello",
		`powershell -Command "dbx query local 'update x' --allow-writes"`,
		"cmd /c dbx query local --allow-writes",
		"env DBX_DATA_DIR=/tmp dbx query local --allow-writes",
		"playwright-cli snapshot && playwright-cli click e2",
	}
	for _, cmd := range asks {
		args := bashCommandArgs(cmd)
		if p := Explain("bash", args); p != nil {
			t.Errorf("Explain(%q) refused: %s", cmd, p.Code)
		}
		if !IsDangerousCommand("bash", args) {
			t.Errorf("IsDangerousCommand(%q) = false, want true", cmd)
		}
	}

	refused := []string{
		`dbx query local "alter table users add column note text" --allow-writes --allow-dangerous-sql`,
		`dbx query local "drop table users" --allow-dangerous-sql`,
		`powershell -Command "dbx query local 'drop table users' --allow-dangerous-sql"`,
	}
	for _, cmd := range refused {
		p := Explain("bash", bashCommandArgs(cmd))
		if p == nil {
			t.Errorf("Explain(%q) was allowed", cmd)
			continue
		}
		if p.Code != "DBX_DANGEROUS_SQL" {
			t.Errorf("Explain(%q) code = %q, want DBX_DANGEROUS_SQL", cmd, p.Code)
		}
	}

	// ssh runs on a remote host: the local CLI table does not apply.
	if IsDangerousCommand("ssh", `{"command":"dbx query local --allow-writes"}`) {
		t.Error("ssh dbx command was flagged as a local CLI call")
	}
}
