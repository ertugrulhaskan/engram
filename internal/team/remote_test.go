package team

import (
	"strings"
	"testing"
)

func TestNormalizeRemote(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"scp with .git", "git@github.com:acme/app.git", "github.com/acme/app"},
		{"scp without .git", "git@github.com:acme/app", "github.com/acme/app"},
		{"scp bare host (no user)", "github.com:acme/app.git", "github.com/acme/app"},
		{"scp userinfo with colon", "user:pass@github.com:acme/app.git", "github.com/acme/app"},
		{"scp path with an at sign", "git@github.com:acme/app@2.git", "github.com/acme/app@2"},
		{"scp bare host, path with an at sign", "github.com:acme/app@2.git", "github.com/acme/app@2"},
		{"scp bare host, flat path with an at sign", "host:app@2.git", "host/app@2"},
		{"scp userinfo with colon, path with an at sign", "user:pass@github.com:acme/app@2.git", "github.com/acme/app@2"},
		{"https path with an at sign", "https://github.com/acme/app@2.git", "github.com/acme/app@2"},
		{"https userinfo with colon", "https://user:pass@github.com/acme/app.git", "github.com/acme/app"},
		{"https with .git", "https://github.com/acme/app.git", "github.com/acme/app"},
		{"https without .git", "https://github.com/acme/app", "github.com/acme/app"},
		{"https trailing slash", "https://github.com/acme/app/", "github.com/acme/app"},
		{"ssh with user", "ssh://git@github.com/acme/app.git", "github.com/acme/app"},
		{"ssh with port", "ssh://git@github.com:2222/acme/app.git", "github.com/acme/app"},
		{"git scheme", "git://github.com/acme/app.git", "github.com/acme/app"},
		{"mixed case lowercased", "https://GitHub.com/Acme/App.git", "github.com/acme/app"},
		{"nested path", "git@github.com:team/sub/app.git", "github.com/team/sub/app"},
		{"surrounding whitespace", "  https://github.com/acme/app.git  ", "github.com/acme/app"},
		{"dot segment dropped", "ssh://git@host/srv/git/./app.git", "host/srv/git/app"},
		{"doubled slash collapses", "https://github.com/acme//app.git", "github.com/acme/app"},
		{"ssh ipv6 with port", "ssh://git@[::1]:2222/acme/app.git", "::1/acme/app"},
		{"https ipv6", "https://[fd00::5]/acme/app", "fd00::5/acme/app"},
		{"scp ipv6", "git@[fd00::5]:acme/app.git", "fd00::5/acme/app"},
		{"ipv6 spelled long", "ssh://git@[0:0:0:0:0:0:0:1]/acme/app", "::1/acme/app"},
		{"ipv6 zone dropped", "ssh://git@[fe80::1%eth0]/acme/app", "fe80::1/acme/app"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeRemote(tt.in)
			if err != nil {
				t.Fatalf("NormalizeRemote(%q) returned error: %v", tt.in, err)
			}
			if got != tt.want {
				t.Errorf("NormalizeRemote(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestNormalizeRemoteErrors(t *testing.T) {
	for _, in := range []string{
		"",
		"   ",
		"not-a-url",
		"https://github.com/",     // no path
		"https://github.com",      // no path
		"ssh://git@[::1/acme/app", // unclosed IPv6 bracket
		"git@[::1/acme/app",       // unclosed IPv6 bracket, scp form
		"git@[../../x]:p",         // brackets hold only an IPv6 address
		"ssh://git@[github.com]/acme/app",
		"https://[127.0.0.1]/acme/app", // IPv4 is never bracketed
	} {
		if got, err := NormalizeRemote(in); err == nil {
			t.Errorf("NormalizeRemote(%q) = %q, want error", in, got)
		}
	}
	// A ".." segment is refused, not collapsed: dropping it would rewrite the
	// path into another repository's bucket, which is what filepath.Clean did at
	// placement before NormalizeRemote refused it. A segment that is only dots
	// or spaces names no directory on NTFS and is refused too. The message names
	// the segment, since git answered fine and engram declined the answer.
	for in, want := range map[string]string{
		"https://github.com/acme/../app":  "would rewrite the key",
		"git@github.com:acme/.../app.git": "only dots or spaces",
		"https://github.com/acme/ /app":   "only dots or spaces",
	} {
		if got, err := NormalizeRemote(in); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("NormalizeRemote(%q) = %q, %v; want a refusal saying %q", in, got, err, want)
		}
	}
}
