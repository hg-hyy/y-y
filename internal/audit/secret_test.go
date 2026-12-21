package audit

import "testing"

// TestMaskSecrets checks the inline credential mask: known key shapes and
// name=value pairs are hidden, URL credentials keep the scheme and host,
// and ordinary prose (including words that merely contain a key prefix)
// comes back unchanged.
func TestMaskSecrets(t *testing.T) {
	cases := []struct{ in, want string }{
		{"nothing to hide", "nothing to hide"},
		{"use task-management later", "use task-management later"},
		{"key sk-abcdefgh12345678 here", "key " + secretMask + " here"},
		{"ghp_abcdefghijklmnop1234", secretMask},
		{"Authorization: Bearer abc.def-ghi", secretMask},
		{"password=hunter2 next", secretMask + " next"},
		{"https://alice:s3cret@example.com/x", "https://" + secretMask + "@example.com/x"},
		{"token: abc123 and sk-zzzzzzzz9999", secretMask + " and " + secretMask},
	}
	for _, tc := range cases {
		if got := MaskSecrets(tc.in, false); got != tc.want {
			t.Errorf("MaskSecrets(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if got := MaskSecrets(tc.in, true); got != tc.in {
			t.Errorf("MaskSecrets(%q, reveal) = %q, want unchanged", tc.in, got)
		}
	}
}

// TestSecretSegments checks that the text around a secret stays untouched
// and only the credential run is marked.
func TestSecretSegments(t *testing.T) {
	segs := SecretSegments("run with sk-abcdefgh12345678 now")
	if len(segs) != 3 {
		t.Fatalf("segments = %+v, want 3", segs)
	}
	if segs[0].Text != "run with " || segs[0].Secret {
		t.Errorf("head = %+v", segs[0])
	}
	if segs[1].Text != "sk-abcdefgh12345678" || !segs[1].Secret {
		t.Errorf("secret = %+v", segs[1])
	}
	if segs[2].Text != " now" || segs[2].Secret {
		t.Errorf("tail = %+v", segs[2])
	}
	if HasSecret("plain prose") {
		t.Error("HasSecret(plain prose) = true")
	}
	if !HasSecret("sk-abcdefgh12345678") {
		t.Error("HasSecret(sk-...) = false")
	}
}
