package policy

import (
	"reflect"
	"testing"
)

func TestShellSegmentAndPositionalOptionBranches(t *testing.T) {
	if got := shellSegmentTargets("curl http://a.example", maxProgramDepth+1); got != nil {
		t.Fatalf("beyond depth cap returned %v", got)
	}
	if got := shellSegmentTargets("&& ||", 0); len(got) != 0 {
		t.Fatalf("operator-only segment produced %v", got)
	}
	cases := []struct {
		cmd  string
		want []shellTarget
	}{
		{"curl --url=https://cfg.example/a", []shellTarget{{host: "cfg.example"}}},
		{"curl --url http://cfg2.example/b", []shellTarget{{host: "cfg2.example", plaintext: true}}},
		{"curl --url", nil},
		{"curl -o out.txt https://files.example/x", []shellTarget{{host: "files.example"}}},
		{"curl -d@body.json https://api.example/v1", []shellTarget{{host: "api.example"}}},
		{"curl -", nil},
		{"curl --data='http://stray.example' https://real.example", []shellTarget{{host: "real.example"}}},
		{"wget --header=X-Test https://w.example", []shellTarget{{host: "w.example"}}},
	}
	for _, tc := range cases {
		got := shellTargets(tc.cmd)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("shellTargets(%q) = %+v, want %+v", tc.cmd, got, tc.want)
		}
	}
}

func TestNcFtpScpAndBareHostBranches(t *testing.T) {
	if h := transferHostArg([]string{"-p", "9000", "-v", "nc-host.example"}, ncValueOpts); h != "nc-host.example" {
		t.Fatalf("nc host with port opt = %q", h)
	}
	if h := transferHostArg([]string{"-p"}, ncValueOpts); h != "" {
		t.Fatalf("dangling nc -p = %q", h)
	}

	scpOut := scpHosts("scp", []string{"-P", "2222", "user@remote.example:/srv/a.txt", "C:\\local.txt", "D:", "sftp://ftp.example/x"})
	wantScp := []string{"remote.example", "ftp.example"}
	if !reflect.DeepEqual(scpOut, wantScp) {
		t.Fatalf("scpHosts scp = %v, want %v", scpOut, wantScp)
	}
	sftpOut := scpHosts("sftp", []string{"shortalias:2222", "otherdir/local.txt"})
	if !reflect.DeepEqual(sftpOut, []string{"shortalias"}) {
		t.Fatalf("scpHosts sftp = %v", sftpOut)
	}
	// Single-letter remote host with a relative remote path is still remote.
	if got := scpHosts("scp", []string{"x:rel.txt"}); !reflect.DeepEqual(got, []string{"x"}) {
		t.Fatalf("single-letter remote host x:rel.txt should stay remote, got %v", got)
	}

	hostCases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{`dir\file`, ""},
		{"https://u.example:8443/x", "u.example"},
		{"user@singlehost:8080/path", "singlehost"},
		{"http://[2001:db8::1]:9000/x", "2001:db8::1"},
		{"[2001:db8::2]", "2001:db8::2"},
		{"[unclosed", ""},
		{"host.example:notaport", ""},
		{"[2001:db8::3]:443/x", "2001:db8::3"},
		{"host.example:", "host.example"},
		{"127.0.0.1", "127.0.0.1"},
		{"localhost", "localhost"},
		{"singlelabel", ""},
		{"singlelabel:1234", "singlelabel"},
	}
	for _, tc := range hostCases {
		if got := bareHost(tc.in); got != tc.want {
			t.Errorf("bareHost(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if hostFromBareURL(`a\b`) != "" || hostFromBareURL("plainhost") != "" {
		t.Fatal("hostFromBareURL accepted non-host")
	}
	if hostAlias(" [2001:db8::3] ") != "2001:db8::3" || hostAlias("bad host") != "" || hostAlias("") != "" {
		t.Fatal("hostAlias normalization failed")
	}
}

func TestProgramShellTargetsAllBranches(t *testing.T) {
	if programShellTargets("nc", []string{"-v", "nc-host"})[0].host != "nc-host" {
		t.Fatal("nc branch failed")
	}
	if programShellTargets("ftp", []string{"ftp-host.example"})[0].host != "ftp-host.example" {
		t.Fatal("ftp branch failed")
	}
	if programShellTargets("nc", []string{"-q"}) != nil {
		t.Fatal("nc without host should be nil")
	}
	if got := programShellTargets("scp", []string{"host.example:f"}); len(got) != 1 || got[0].plaintext {
		t.Fatalf("scp branch wrong: %+v", got)
	}
	if got := programShellTargets("ssh", []string{"-i", "key.pem", "-oBatchMode=yes", "user@ssh-host.example", "hostname"}); len(got) != 1 || got[0].host != "ssh-host.example" {
		t.Fatalf("ssh args parsing wrong: %+v", got)
	}
	if programShellTargets("ssh", []string{"-i"}) != nil {
		t.Fatal("ssh with only dangling -i should be nil")
	}
	if programShellTargets("unknown-prog", []string{"http://x.example"}) != nil {
		t.Fatal("unknown program branch should be nil")
	}
}
