package team

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"
)

// ErrReservedHost reports a remote engram refuses to key because its host is
// "alias", which would collide with the projects/alias/<name>/ namespace
// AliasKey owns. It is its own error so the UI can name the real cause — git
// answered correctly here — instead of reporting it as "git could not say".
var ErrReservedHost = errors.New("remote host is reserved")

// NormalizeRemote canonicalizes a git remote URL into a stable "host/path" key
// used to match the same project across machines regardless of clone path or URL
// form. It accepts scheme (https/ssh/git), scp-like, and authenticated variants,
// stripping the scheme, userinfo, port, ".git" suffix, and surrounding slashes,
// and lowercasing host and path. For example all of
//
//	https://github.com/Acme/App.git
//	git@github.com:acme/app.git
//	ssh://git@github.com:2222/acme/app
//
// normalize to "github.com/acme/app".
func NormalizeRemote(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("empty remote URL")
	}

	var host, path string
	if i := strings.Index(s, "://"); i >= 0 {
		// scheme://[user@]host[:port]/path
		rest := s[i+3:]
		host, path = rest, ""
		if j := strings.Index(rest, "/"); j >= 0 {
			host, path = rest[:j], rest[j+1:]
		}
		host = stripUserinfo(host)
		if strings.HasPrefix(host, "[") {
			// [IPv6 literal][:port]: the address is inside the brackets, and its
			// own colons are not a port separator.
			end := strings.Index(host, "]")
			if end < 0 {
				return "", fmt.Errorf("unrecognized remote URL: %q", raw)
			}
			h, err := bracketHost(host[1:end], raw)
			if err != nil {
				return "", err
			}
			host = h
		} else if j := strings.Index(host, ":"); j >= 0 { // strip :port
			host = host[:j]
		}
	} else if strings.Contains(s, ":") {
		// scp-like [user@]host:path. The userinfo ends at the last '@' before
		// the first ':', as git reads it, so an '@' in the path (app@2.git) is
		// left to the path. user:pass@host:path is not something git accepts in
		// this form, but it is tolerated: there the first ':' sits inside the
		// userinfo, and what gives it away is an '@' before the first '/' with
		// the host's ':' still to come after it.
		hostPath := s
		if at := strings.LastIndex(s[:strings.Index(s, ":")], "@"); at >= 0 {
			hostPath = s[at+1:]
		} else {
			head := s
			if slash := strings.Index(s, "/"); slash >= 0 {
				head = s[:slash]
			}
			if at := strings.LastIndex(head, "@"); at >= 0 && strings.Contains(head[at+1:], ":") {
				hostPath = s[at+1:]
			}
		}
		if strings.HasPrefix(hostPath, "[") {
			// [IPv6 literal]:path, as git reads it.
			end := strings.Index(hostPath, "]:")
			if end < 0 {
				return "", fmt.Errorf("unrecognized remote URL: %q", raw)
			}
			h, err := bracketHost(hostPath[1:end], raw)
			if err != nil {
				return "", err
			}
			host, path = h, hostPath[end+2:]
		} else {
			j := strings.Index(hostPath, ":")
			if j < 0 {
				return "", fmt.Errorf("unrecognized remote URL: %q", raw)
			}
			host, path = hostPath[:j], hostPath[j+1:]
		}
	} else {
		return "", fmt.Errorf("unrecognized remote URL: %q", raw)
	}

	path = strings.Trim(path, "/")
	path = strings.TrimSuffix(path, ".git")
	path = strings.Trim(path, "/")

	// A trailing dot is the root label of an FQDN and means the same host; a
	// trailing space is never meaningful. Both are trimmed for the reason
	// NormalizeAlias refuses them in a name: NTFS strips them, so "alias." and
	// "alias " would be distinct directories here and one directory once a
	// teammate checks the store out on Windows — collapsing into the very
	// namespace the reserved-host check below exists to keep separate.
	//
	// The path gets the same treatment, per segment, because the key becomes a
	// directory path in the store and the collapse is identical there: without
	// it "github.com/acme/app." and "github.com/acme/app" are two projects/
	// buckets on the author's machine and one on a teammate's Windows checkout,
	// and applyPull's byKey would cross-place two unrelated projects' memories —
	// the same failure the reserved host exists to prevent, reached through the
	// other half of the key.
	//
	// A path segment that is a Windows *device* name (con, nul, lpt1 …) is
	// knowingly not refused, unlike in NormalizeAlias. An alias is a name the
	// user invents and can change on request; a remote is not, so refusing
	// github.com/acme/con would strand a real repository over a checkout
	// platform its owner may never use. Trimming loses nothing; refusing would.
	host = strings.TrimRight(strings.ToLower(host), ". ")
	path, err := trimPathSegments(strings.ToLower(path))
	if err != nil {
		return "", fmt.Errorf("remote URL %q refused: %v", raw, err)
	}

	if host == "" {
		return "", fmt.Errorf("remote URL has no host: %q", raw)
	}
	if path == "" {
		return "", fmt.Errorf("remote URL has no path: %q", raw)
	}
	if host == "alias" {
		// projects/alias/<name>/ is engram's namespace for alias-derived keys
		// (AliasKey), and a remote whose host is literally "alias" — an
		// ssh_config Host of that name — normalizes straight into it. For a
		// single-segment path the collision is exact, not adjacent:
		// "alias:acme" gives "alias/acme", which *is* AliasKey("acme"). Two
		// unrelated projects would then share one store bucket, and applyPull's
		// byKey would list both memory dirs under that key and cross-place each
		// project's memories into the other.
		//
		// So this is refused, and refused with its own error rather than a
		// generic one: ClassifyRemote turns it into RemoteReserved so the
		// dialogs can say what actually happened and how to fix it. An earlier
		// pass let it through on the argument that IsAliasKey only decides a
		// caption — true for multi-segment paths, where the remote lands in a
		// subdirectory the alias bucket never reads, and false for exactly the
		// case above.
		return "", fmt.Errorf("%w: %q is engram's alias-key namespace — rename the ssh alias", ErrReservedHost, host)
	}
	return host + "/" + path, nil
}

// bracketHost reads the inside of a [bracketed] host, which is only ever an
// IPv6 literal. It is spelled one way (::1, never 0:0:0:0:0:0:0:1) so two
// clones that write the same address differently share one key, and a zone
// (%eth0), which names a local interface and differs between machines, is
// dropped. Anything else in brackets is refused: it would reach the key
// unchecked, since only the path half goes through trimPathSegments.
func bracketHost(inner, raw string) (string, error) {
	addr, err := netip.ParseAddr(inner)
	if err != nil || !addr.Is6() {
		return "", fmt.Errorf("unrecognized remote URL: %q", raw)
	}
	return addr.WithZone("").String(), nil
}

// stripUserinfo drops a leading "user@" (or "user:pass@") from a host segment.
func stripUserinfo(host string) string {
	if i := strings.LastIndex(host, "@"); i >= 0 {
		return host[i+1:]
	}
	return host
}

// trimPathSegments strips trailing dots and spaces from each segment of a
// normalized key's path, so two spellings NTFS would merge into one directory
// are one key here too. Three kinds of segment never reach the key. An empty
// one (a doubled slash) and "." are dropped: neither names a directory, and
// filepath.Clean dropped "." at placement anyway, so a remote written as
// host/srv/./app keys the bucket its memories were already placed in. ".." is
// refused, because dropping it would rewrite the path — "acme/../app" became
// "acme/app", another repository's bucket, which is exactly what Clean did at
// placement before this refusal existed. A segment that is only dots or spaces
// is refused because NTFS would strip it to nothing. Both are a refusal engram
// makes of an answer git gave, and the message says which segment.
func trimPathSegments(path string) (string, error) {
	parts := strings.Split(path, "/")
	out := parts[:0]
	for _, raw := range parts {
		if raw == "" || raw == "." {
			continue
		}
		if raw == ".." {
			return "", fmt.Errorf("a \"..\" path segment would rewrite the key")
		}
		seg := strings.TrimRight(raw, ". ")
		if seg == "" {
			return "", fmt.Errorf("path segment %q is only dots or spaces", raw)
		}
		out = append(out, seg)
	}
	return strings.Join(out, "/"), nil
}
