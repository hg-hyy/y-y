package tools

import (
	"strings"
	"testing"
)

func TestScrubEnv(t *testing.T) {
	in := []string{
		"PATH=/usr/bin:/bin",
		"USERPROFILE=C:\\Users\\me",
		"SystemRoot=C:\\Windows",
		"TEMP=C:\\Temp",
		"SSH_AUTH_SOCK=\\\\.\\pipe\\openssh-ssh-agent",
		"GIT_ASKPASS=git-gui--askpass",
		"DEEPSEEK_API_KEY=sk-deepseek",
		"OPENAI_API_KEY=sk-openai",
		"AWS_SECRET_ACCESS_KEY=aws-secret",
		"AWS_ACCESS_KEY_ID=AKIA...",
		"GITHUB_TOKEN=ghp_xxx",
		"NPM_TOKEN=npm_xxx",
		"DB_PASSWORD=hunter2",
		"DBPASSWORD=hunter2",
		"AZURE_CLIENT_SECRET=az-secret",
		"GOOGLE_APPLICATION_CREDENTIALS=C:\\creds.json",
		"MY_APIKEY=abc",
		"SESSION_COOKIE=abc",
		"YY_TOKEN=tok",
		"lowercase_secret=abc",
		"EMPTY=",
		"=orphan",
		"NOEQUALS",
	}
	got := ScrubEnv(in)
	want := []string{
		"PATH=/usr/bin:/bin",
		"USERPROFILE=C:\\Users\\me",
		"SystemRoot=C:\\Windows",
		"TEMP=C:\\Temp",
		"SSH_AUTH_SOCK=\\\\.\\pipe\\openssh-ssh-agent",
		"GIT_ASKPASS=git-gui--askpass",
		"EMPTY=",
		"NOEQUALS",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("ScrubEnv() =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// The input slice is not modified.
	if len(in) != 23 || in[6] != "DEEPSEEK_API_KEY=sk-deepseek" {
		t.Fatalf("ScrubEnv modified its input: %v", in)
	}
	if got := ScrubEnv(nil); len(got) != 0 {
		t.Fatalf("ScrubEnv(nil) = %v", got)
	}
}
