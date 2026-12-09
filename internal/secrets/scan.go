// Package secrets scans memory content for credentials before it is shared to a
// team git store. It is pure (no IO, no UI), so engram's promote guard can refuse
// to push a memory that looks like it carries a key.
//
// Three layers, narrowest first: a curated set of high-confidence regexes for
// known key formats, a generic rule for secret-ish variable names, and an entropy
// check for a value that looks generated under a name that gives nothing away.
// Together they catch the common cases, not everything — the guard pairs them with
// an informed override for the rest.
package secrets

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Scope selects which rule classes Scan applies.
type Scope int

const (
	ScopeSecrets       Scope = iota // credentials / API keys / tokens only (default)
	ScopeSecretsAndPII              // also emails and card-like numbers (noisier)
)

// Finding is one match: which rule fired, the 1-based line, and a redacted
// preview (never the full secret).
type Finding struct {
	Rule  string
	Line  int
	Match string
}

type rule struct {
	name string
	re   *regexp.Regexp
	pii  bool
	// pick, when set, returns the part of a match that is the finding, or ""
	// for a match the pattern alone is too loose to trust. The first match it
	// picks from is the finding.
	pick func(match string) string
}

// rules are ordered most-specific first so a value is labelled by its precise
// provider rule before the generic assignment rule can claim it.
var rules = []rule{
	// AKIA is a long-term access key id, ASIA a temporary (STS) one. The other
	// four-letter IAM prefixes (AROA, AIDA, …) name roles, users and policies,
	// which are identifiers, not credentials, so they get no rule. ASIA is also
	// an ordinary run of capitals, hence its word boundaries. No digit is asked
	// for: about 1 real id in 28 has none (16 base32 characters), and the only
	// text this costs is an all-capitals word of exactly 20 letters starting ASIA.
	{name: "aws-access-key-id", re: regexp.MustCompile(`AKIA[0-9A-Z]{16}|\bASIA[0-9A-Z]{16}\b`)},
	{name: "github-token", re: regexp.MustCompile(`gh[oprsu]_[0-9A-Za-z]{36}`)},
	{name: "github-fine-grained-pat", re: regexp.MustCompile(`github_pat_[0-9A-Za-z_]{22,}`)},
	{name: "anthropic-api-key", re: regexp.MustCompile(`sk-ant-[0-9A-Za-z_-]{20,}`)},
	// A project, service-account or admin key carries "-" and "_" in its body;
	// a legacy key does not. One class for both stopped at the first separator,
	// so such a key was only ever an unnamed high-entropy string, or nothing
	// when it was short.
	// Two shapes. A key that stands alone may hold "-" and "_" in its body, which
	// project and service-account keys do. The second shape is the rule as it was
	// before (openAILegacy), kept whole so nothing it caught is lost: no boundary,
	// and a body of letters and digits only. It still reads the "sk-" inside a
	// word, so "task-" or "risk-" followed by 20 letters and digits is flagged,
	// as it always was. openAIKey then drops a hyphenated name from the first.
	{name: "openai-api-key", re: regexp.MustCompile(`\bsk-(?:proj|svcacct|admin)-[A-Za-z0-9_-]{20,}|` + openAILegacy.String()), pick: openAIKey},
	{name: "stripe-secret-key", re: regexp.MustCompile(`[sr]k_(?:live|test)_[A-Za-z0-9]{16,}`)},
	{name: "google-api-key", re: regexp.MustCompile(`AIza[0-9A-Za-z_-]{35}`)},
	{name: "slack-token", re: regexp.MustCompile(`xox[baprs]-[0-9A-Za-z-]{10,}`)},
	// An app-level token has its own prefix, and its long hex tail keeps it under
	// the entropy bar, so without a rule it passed all three layers.
	{name: "slack-app-token", re: regexp.MustCompile(`\bxapp-\d+-[A-Z0-9]+-\d+-[A-Za-z0-9]{32,}\b`)},
	{name: "slack-webhook", re: regexp.MustCompile(`https://hooks\.slack\.com/services/[A-Za-z0-9/]+`)},
	{name: "url-credentials", re: regexp.MustCompile(`[a-z][a-z0-9+.-]*://[^\s:/@]*:[^\s/@]+@`)},
	{name: "private-key-block", re: regexp.MustCompile(`-----BEGIN (?:RSA |EC |OPENSSH |DSA |PGP |ENCRYPTED )?PRIVATE KEY(?: BLOCK)?-----`)},
	{name: "jwt", re: regexp.MustCompile(`eyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`)},
	// Prefixed provider tokens. The prefix is what makes each high-confidence, and
	// it is why a BARE 32- or 64-hex value gets no rule: with no prefix it cannot be
	// told from a git SHA or a file hash, which memories are full of. A named one
	// (TWILIO_AUTH_TOKEN=…) is caught by the assignment rules below.
	{name: "gitlab-token", re: regexp.MustCompile(`glpat-[0-9A-Za-z_-]{20,}`)},
	{name: "shopify-token", re: regexp.MustCompile(`shp(?:at|ss|ca|pa)_[a-fA-F0-9]{32}`)},
	{name: "digitalocean-token", re: regexp.MustCompile(`do[opr]_v1_[a-f0-9]{64}`)},
	{name: "mailgun-api-key", re: regexp.MustCompile(`\bkey-[0-9a-f]{32}\b`)},
	{name: "twilio-api-key", re: regexp.MustCompile(`\bSK[0-9a-fA-F]{32}\b`)},
	{name: "huggingface-token", re: regexp.MustCompile(`\bhf_[A-Za-z0-9]{30,}\b`)},
	{name: "npm-token", re: regexp.MustCompile(`\bnpm_[A-Za-z0-9]{36}\b`)},
	{name: genericRule, re: regexp.MustCompile(`(?i)([\w.-]*(?:secret|token|passw(?:or)?d|api[_-]?key|access[_-]?key|private[_-]?key|client[_-]?secret)[\w.-]*)["']?\s*[:=]\s*["']?([A-Za-z0-9/+=_-]{12,})`)},
	{name: "email-address", re: regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`), pii: true},
	// The pattern finds a whole run of digit groups; cardIn picks the card out of
	// it, Luhn-checked. Without the check every 13 to 16 digit run was a card, and
	// a millisecond timestamp or an order id is far more common in a memory. One
	// random number in ten passes the check, so it thins those out; it does not
	// end them.
	{name: "card-number", re: regexp.MustCompile(`\b\d(?:[ -]?\d){12,}\b`), pii: true, pick: cardIn},
}

// openAILegacy is the openai-api-key rule as it stood before it read "-" and
// "_" in a key's body.
var openAILegacy = regexp.MustCompile(`sk-(?:proj|svcacct|admin)?-?[A-Za-z0-9]{20,}`)

// openAIKey returns the key in a match of the openai-api-key rule, or "" when
// the match is a name. The wider body class also fits a hyphenated name that
// starts like a key ("sk-admin-dashboard-configuration-page-v2"). A generated
// body has a digit and a capital letter in it: of 20 random characters about 1
// in 30 has no digit and almost none has no capital, and real project keys run
// past 100. So a match without both is a key only where the older,
// separator-free shape still reads one inside it, which is exactly what was
// flagged before.
func openAIKey(m string) string {
	digit, capital := false, false
	for i := 0; i < len(m); i++ {
		switch c := m[i]; {
		case c >= '0' && c <= '9':
			digit = true
		case c >= 'A' && c <= 'Z':
			capital = true
		}
	}
	if digit && capital {
		return m
	}
	return openAILegacy.FindString(m)
}

// cardShape is a card number as it sits at the front of a digit run: 13 to 16
// digits, each optionally followed by one space or dash.
var cardShape = regexp.MustCompile(`\b(?:\d[ -]?){13,16}\b`)

// cardGroupMin is the shortest group a card is written in (4-4-4-4, 4-6-5,
// 4-6-4), all but its last: in fours, a 15 digit card ends in a group of three.
// A shorter group anywhere else belongs to a date or a time, not a card.
const cardGroupMin = 4

// cardIn returns the card number inside run, a run of digits in groups that
// are one space or dash apart, or "" when it holds none.
//
// Two readings, because a run is often more than the card: "2026-12-08 4111
// 1111 1111 1111" is one run. The first is cardShape from the run's start, the
// reading this rule has always had. The second is every stretch of whole groups
// that adds up to a card's length, so a date or a count written in front does
// not hide the card behind it. Only the last group of a stretch may be shorter
// than cardGroupMin. Either reading must pass the Luhn check.
func cardIn(run string) string {
	for _, m := range cardShape.FindAllString(run, -1) {
		if luhnValid(m) {
			return strings.TrimRight(m, " -")
		}
	}
	// Group boundaries: start[i] is where group i begins, end[i] where it ends.
	var start, end []int
	for i := 0; i < len(run); i++ {
		if run[i] == ' ' || run[i] == '-' {
			continue
		}
		if i == 0 || run[i-1] == ' ' || run[i-1] == '-' {
			start = append(start, i)
			end = append(end, i)
		}
		end[len(end)-1] = i + 1
	}
	for i := range start {
		digits := 0
		for j := i; j < len(start); j++ {
			size := end[j] - start[j]
			if digits += size; digits > 16 {
				break
			}
			if digits >= 13 && luhnValid(run[start[i]:end[j]]) {
				return run[start[i]:end[j]]
			}
			if size < cardGroupMin {
				break // a short group can end a card, not continue one
			}
		}
	}
	return ""
}

// luhnValid reports whether the digits in s pass the Luhn checksum every
// payment card number carries; spaces and dashes between them are skipped.
func luhnValid(s string) bool {
	sum, n := 0, 0
	for i := len(s) - 1; i >= 0; i-- {
		c := s[i]
		if c < '0' || c > '9' {
			continue
		}
		d := int(c - '0')
		if n%2 == 1 {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
		n++
	}
	return n > 0 && sum%10 == 0
}

// segment is one unit of text handed to the rules, tagged with the 1-based source
// line it starts on — so a match spanning a wrap still reports where it began.
type segment struct {
	text string
	line int // 1-based line the segment starts on — the line a finding reports
	end  int // 1-based line it ends on; equal to line unless a wrap joined more
}

// Scan returns the secrets found in content (empty when clean).
//
// Two passes over the same rules. The first sees physical lines, which keeps the
// precision the rules were tuned for. The second sees *logical* lines, with the
// breaks that merely wrap a token removed, so a credential split across lines is
// still caught — a structural gap no extra regex could close.
//
// A finding the physical pass already reported is not repeated: when nothing in
// the content is wrapped the two passes produce identical results and the second
// contributes nothing at all, which is what keeps this from changing established
// behavior.
func Scan(content string, scope Scope) []Finding {
	// Normalise CRLF before segmenting. Both segmenters split on "\n", which
	// leaves a trailing \r on every line of a CRLF file — and that is enough to
	// disable the logical pass outright: neither the backslash continuation nor
	// the token-run join can see past it, so a credential split across two CRLF
	// lines is found by neither pass and reaches the store. Replacing the pair
	// keeps line numbering intact, and team.sameContent normalises the same way,
	// so a CRLF memory is already a real case elsewhere in the codebase.
	content = strings.ReplaceAll(content, "\r\n", "\n")
	// A no-break space is a space to every rule. Text pasted from a web page,
	// a chat or a document carries one where a space was typed. Read as
	// anything else, it hid the space the Authorization, curl and card-number
	// rules match against, so a bearer token or a "-u user:pass" after one went
	// through clean, and it glued a plain word to the key in front of it
	// ("password:\u00a0required" was a finding). Findings carry no byte offsets,
	// so replacing it moves nothing a finding reports.
	content = strings.ReplaceAll(content, "\u00a0", " ")
	type key struct {
		rule string
		line int
	}
	out := scanSegments(physicalSegments(content), scope)
	seen := make(map[key]bool, len(out))
	for _, f := range out {
		seen[key{f.Rule, f.Line}] = true
	}
	// A logical finding reports the line its segment *starts* on, which is not
	// where the secret necessarily sits — so keying the dedup on that line alone
	// let one secret be reported twice, the second time against a line holding
	// nothing. A logical hit is a duplicate when the physical pass already named
	// that rule anywhere the segment spans.
	for _, seg := range logicalSegments(content) {
		for _, f := range scanSegments([]segment{seg}, scope) {
			dup := false
			for ln := seg.line; ln <= seg.end && !dup; ln++ {
				dup = seen[key{f.Rule, ln}]
			}
			if dup {
				continue
			}
			seen[key{f.Rule, f.Line}] = true
			out = append(out, f)
		}
	}
	// Keep the report in source order; the wrapped findings are discovered last
	// but belong beside their neighbours. Stable, so same-line findings keep the
	// most-specific-rule-first order the rule table gives them.
	sort.SliceStable(out, func(i, j int) bool { return out[i].Line < out[j].Line })
	return out
}

// scanSegments applies every in-scope rule to each segment. The generic
// assignment rule is suppressed on a segment a precise provider rule already
// matched, so one secret is not reported twice.
func scanSegments(segs []segment, scope Scope) []Finding {
	var out []Finding
	for _, seg := range segs {
		providerHit, namedHit := false, false
		for _, r := range rules {
			if r.pii && scope != ScopeSecretsAndPII {
				continue
			}
			if r.name == genericRule {
				if providerHit {
					continue // the precise provider rule already named this secret
				}
				// Report the first match whose value is not a reference or a
				// placeholder. Every match is checked, not just the first: a line
				// that opens with DB_PASSWORD=DB_PASSWORD_FROM_VAULT must not hide a
				// real ADMIN_SECRET=… after it.
				// A value directly followed by "(" is a function call
				// (password: fetchPassword()), not a value.
				for _, ix := range r.re.FindAllStringSubmatchIndex(seg.text, -1) {
					value, end := seg.text[ix[4]:ix[5]], ix[5]
					if referenceValue(value) || (end < len(seg.text) && seg.text[end] == '(') {
						continue
					}
					out = append(out, Finding{Rule: r.name, Line: seg.line, Match: redact(seg.text[ix[0]:ix[1]])})
					namedHit = true
					break
				}
				continue
			}
			if m := firstMatch(r, seg.text); m != "" {
				out = append(out, Finding{Rule: r.name, Line: seg.line, Match: redact(m)})
				if !r.pii {
					namedHit, providerHit = true, true
				}
			}
		}
		// Token shapes too loose for a bare regex, each confirmed by a check on
		// the match (checkedToken), then credentials named by where they sit, not
		// by a key: an Authorization header and curl's -u user:password.
		if !namedHit {
			if name, m := checkedToken(seg.text); m != "" {
				out = append(out, Finding{Rule: name, Line: seg.line, Match: redact(m)})
				namedHit = true
			}
		}
		if !namedHit {
			if name, m := contextCredential(seg.text); m != "" {
				out = append(out, Finding{Rule: name, Line: seg.line, Match: redact(m)})
				namedHit = true
			}
		}
		// The second assignment rule, for what the first's base64-only 12+ value
		// class structurally misses: passwords with symbols or under 12 characters.
		if !namedHit {
			if m := mixedSecretAssignment(seg.text); m != "" {
				out = append(out, Finding{Rule: genericRule, Line: seg.line, Match: redact(m)})
				namedHit = true
			}
		}
		// The entropy layer is the last resort: it only speaks when no rule named
		// a secret on this segment, so a recognized key is never reported twice.
		//
		// Note what redact leaves visible here. For a provider key the surviving
		// prefix is a format marker (AKIA, ghp_) and carries nothing secret; for an
		// unnamed value there is no marker, so those four characters are four
		// characters of the value itself. Kept deliberately: the finding is shown
		// only to the person whose file it already is, it is never logged, and
		// without them there is nothing to locate the value by. Four characters do
		// not meaningfully narrow a search for the rest.
		if !namedHit {
			if m := highEntropyRun(seg.text); m != "" {
				out = append(out, Finding{Rule: "high-entropy-string", Line: seg.line, Match: redact(m)})
			}
		}
	}
	return out
}

// firstMatch returns the first match of r in text, or "" when there is none. A
// rule with a pick reports what it picks out of the first match it accepts.
func firstMatch(r rule, text string) string {
	if r.pick == nil {
		return r.re.FindString(text)
	}
	for _, m := range r.re.FindAllString(text, -1) {
		if found := r.pick(m); found != "" {
			return found
		}
	}
	return ""
}

// The entropy layer catches what the pattern layers structurally cannot: a
// blandly-named variable holding a raw generated value, matched by neither a
// provider format nor a secret-ish identifier. A promote pushes to git, where a
// leaked credential is effectively permanent, so this is the one path where a
// false negative cannot be walked back.
//
// Thresholds are set by measurement, not taste — TestEntropyCorpus re-runs that
// measurement against any real corpus. Shannon entropy of a string is bounded by
// log2(len), so entropyMinLen and entropyMin are not independent: at 28 characters
// the ceiling is 4.81, which is what keeps the bar reachable for real keys while
// hex-shaped text (SHAs, UUIDs — around 4.0 at best) stays under it without
// special-casing.
const (
	entropyMinLen = 28
	entropyMin    = 4.4
)

// entropyCandidate finds the runs the entropy layer judges: unbroken stretches of
// the credential alphabet long enough to be a generated value.
var entropyCandidate = regexp.MustCompile(`[A-Za-z0-9+/=_-]{` + itoa(entropyMinLen) + `,}`)

// highEntropyRun returns the first run in s that looks generated rather than
// written, or "" when none does.
func highEntropyRun(s string) string {
	for _, run := range entropyCandidate.FindAllString(s, -1) {
		if looksGenerated(run) {
			return run
		}
	}
	return ""
}

// looksGenerated reports whether a run reads as machine-made.
//
// Entropy alone is not enough, and measuring a real corpus is what showed why: a
// filesystem path is one unbroken run (`/` and `-` are both base64 characters),
// it mixes case, and at 55-70 characters it scores 4.45-4.62 — above any bar a
// 28-character key could also clear, since that length caps entropy at 4.81.
// Raising the threshold would trade those false positives for missed keys, so the
// discriminator has to be structural instead: a path or a slug is separator-joined
// words, where a credential is one opaque token.
func looksGenerated(run string) bool {
	if shannon(run) < entropyMin {
		return false
	}
	if wordComposed(run) {
		return false
	}
	var lower, upper, digit bool
	for _, r := range run {
		switch {
		case r >= 'a' && r <= 'z':
			lower = true
		case r >= 'A' && r <= 'Z':
			upper = true
		case r >= '0' && r <= '9':
			digit = true
		}
	}
	// Two of the three classes: enough to exclude a lowercase slug or an
	// all-caps constant, without demanding a shape real keys may not have.
	n := 0
	for _, ok := range []bool{lower, upper, digit} {
		if ok {
			n++
		}
	}
	return n >= 2
}

// wordComposed reports whether a run is built out of separator-joined words —
// the shape of a path (`/Users/someone/workspace`), a slugified title, or a
// dotless URL fragment, none of which are credentials however well they score.
//
// A word here is a digit-free piece of word-ish length. Digit-free is cheap for
// text and awkward for a token, since digits are 16% of the base64 alphabet; the
// length bound matters because a long digit-free stretch does turn up inside real
// keys by chance, and counting one as a word would let the veto reject a genuine
// key.
//
// Lengths are byte counts, which is exact here for the same reason it is in
// tailRun: this only ever sees entropyCandidate matches, and that alphabet is
// ASCII.
//
// The counts are measured, not chosen. Against 200,000 synthetic values per
// format, requiring three words rejected 1 real key in 360 — far too many for a
// guard whose misses are permanent — while five rejected between 1 in 200,000 and
// 1 in 12,000, and still silenced every path and slug tested. Requiring fewer
// words but no digits anywhere was tried and is strictly worse: it rejects real
// keys 90x more often and vetoes nothing extra.
func wordComposed(run string) bool {
	pieces := strings.FieldsFunc(run, isSeparator)
	if len(pieces) < wordPieces {
		return false
	}
	words := 0
	for _, p := range pieces {
		if len(p) >= wordMinLen && len(p) <= wordMaxLen && !strings.ContainsAny(p, "0123456789") {
			words++
		}
	}
	return words >= wordPieces
}

// wordPieces is how many word-shaped pieces make a run text rather than a token;
// wordMinLen and wordMaxLen bound what counts as a word at all — wide enough for
// "src" and "instructions", narrow enough that neither a two-character fragment
// nor a long lucky stretch of a key counts toward the veto. Five is comfortably
// under what real text carries: the paths this was measured against ran to six
// and eight words, and a run has to reach 28 characters before it is judged at
// all, which is already several words long.
const (
	wordPieces = 5
	wordMinLen = 3
	wordMaxLen = 14
)

// isSeparator reports whether r joins pieces rather than belonging to a value.
// All five are in the credential alphabet — that is exactly why a path survives
// entropyCandidate as one run — so the veto reads the same characters the
// candidate pattern does, just structurally.
func isSeparator(r rune) bool {
	return r == '-' || r == '_' || r == '/' || r == '+' || r == '='
}

// shannon is the Shannon entropy of s in bits per character.
func shannon(s string) float64 {
	if s == "" {
		return 0
	}
	var counts [256]int
	for i := 0; i < len(s); i++ {
		counts[s[i]]++
	}
	n := float64(len(s))
	e := 0.0
	for _, c := range counts {
		if c == 0 {
			continue
		}
		p := float64(c) / n
		e -= p * math.Log2(p)
	}
	return e
}

// itoa keeps the candidate pattern in sync with entropyMinLen, so the two cannot
// drift apart when the threshold is retuned.
func itoa(n int) string { return strconv.Itoa(n) }

// physicalSegments is one segment per line, exactly as the scanner always read
// content.
func physicalSegments(content string) []segment {
	lines := strings.Split(content, "\n")
	segs := make([]segment, len(lines))
	for i, ln := range lines {
		segs[i] = segment{text: ln, line: i + 1, end: i + 1}
	}
	return segs
}

// wrapRun is the shortest credential-alphabet run that can sit either side of a
// wrapped value, and longWrapRun the length at which such a run is convincing on
// its own. Between the two, a digit is required — which is what separates a token
// fragment from an English word, since ordinary prose fuses otherwise ("continues"
// and "understanding" are both long enough to look like a wrap without this).
const (
	wrapRun     = 8
	longWrapRun = 16
)

// tokenLike reports whether a run of credential characters reads as part of a
// split secret rather than a word ending a sentence. Credentials carry digits or
// run long; English words seldom do either.
func tokenLike(run string) bool {
	if len(run) < wrapRun {
		return false
	}
	if len(run) >= longWrapRun {
		return true
	}
	return strings.ContainsAny(run, "0123456789")
}

// logicalSegments rebuilds content with the line breaks that merely wrap a single
// value removed, so a rule can see the whole value. Every segment keeps the line
// its first character came from, which is the line a spanning match reports.
//
// A break is a wrap when the previous line ends with an explicit backslash
// continuation, or when a run of credential characters ends one line and another
// begins the next — after leading indentation is dropped, so a YAML block scalar
// joins the way a soft-wrapped paste does.
func logicalSegments(content string) []segment {
	lines := strings.Split(content, "\n")
	var segs []segment
	// cur is built in a byte buffer and read from its end. As a string it was
	// re-copied on every join and converted to runes on every line, so a long
	// wrapped blob (a base64 attachment, a log dump) cost its whole length again
	// for each of its lines: 20,000 lines took over twenty seconds.
	cur, start, end := []byte(lines[0]), 1, 1
	for i := 1; i < len(lines); i++ {
		next := strings.TrimLeft(lines[i], " \t")
		if n := len(cur); n > 0 && cur[n-1] == '\\' {
			cur = append(cur[:n-1], next...)
			end = i + 1
			continue
		}
		if tokenLike(string(cur[len(cur)-tailRun(cur, longWrapRun):])) && tokenLike(next[:headRun(next)]) {
			cur = append(cur, next...)
			end = i + 1
			continue
		}
		segs = append(segs, segment{text: string(cur), line: start, end: end})
		cur, start, end = append(cur[:0:0], lines[i]...), i+1, i+1
	}
	return append(segs, segment{text: string(cur), line: start, end: end})
}

// isWrapChar reports whether r can appear inside a wrapped credential — the
// base64/token alphabet, which deliberately excludes whitespace and punctuation
// that would end a value.
func isWrapChar(r rune) bool {
	return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' ||
		r == '+' || r == '/' || r == '=' || r == '_' || r == '-'
}

// tailRun counts the credential characters ending s, up to limit. Bytes are exact
// here: the credential alphabet is ASCII, and no byte of a multibyte character
// is in it, so the run stops at one just as it did when this read runes. The
// cap is what keeps one long wrapped value linear: tokenLike asks nothing of a
// run past longWrapRun, and counting further meant walking back through the
// whole joined value for every line added to it.
func tailRun(s []byte, limit int) int {
	n := 0
	for n < len(s) && n < limit && isWrapChar(rune(s[len(s)-1-n])) {
		n++
	}
	return n
}

// headRun counts the credential characters starting s.
func headRun(s string) int {
	n := 0
	for _, r := range s {
		if !isWrapChar(r) {
			break
		}
		n++
	}
	return n
}

// redact keeps only a short recognizable prefix (enough to tell an AWS key from a
// JWT) and masks the rest, capped so a long value can't be reconstructed and no
// trailing characters of the secret leak.
func redact(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= 4 {
		return strings.Repeat("•", len(r))
	}
	dots := len(r) - 4
	if dots > 8 {
		dots = 8
	}
	return string(r[:4]) + strings.Repeat("•", dots)
}
