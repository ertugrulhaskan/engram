package secrets

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func rulesOf(fs []Finding) []string {
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.Rule)
	}
	return out
}

func hasRule(fs []Finding, rule string) bool {
	for _, f := range fs {
		if f.Rule == rule {
			return true
		}
	}
	return false
}

// A secret-named key inside another assignment's value is still a key. The
// pair regex matched leftmost and did not overlap, so an ordinary key in front
// ("Note:", "Run:", a URL's "https:") took the whole password=… as its value,
// was judged not to name a secret, and nothing looked inside it.
func TestScanFindsAnAssignmentInsideAnotherValue(t *testing.T) {
	for _, line := range []string{
		"Note: password=Abc123!",
		"Run: API_TOKEN=Ab1!cd2 ./start.sh",
		"curl https://api.example.com/v1?password=Abc123!",
		"env: staging, db_pass=Wint3r!x",
		`config: {"password":"Abc123!"}`,
	} {
		if fs := Scan(line, ScopeSecrets); !hasRule(fs, genericRule) {
			t.Errorf("%q: findings %v, want %s", line, rulesOf(fs), genericRule)
		}
	}
	// What the outer pair hid must still pass the same value checks.
	for _, line := range []string{
		"Note: password=required",
		"Run: API_TOKEN=$API_TOKEN ./start.sh",
		"see: https://example.com/docs?token=YOUR_TOKEN",
		"Note: the password: field is validated with z.string().min(8)",
		"hint: token=<your-token>",
		"date: 2026-01-05, token: 2026-01-05",
	} {
		if fs := Scan(line, ScopeSecrets); len(fs) != 0 {
			t.Errorf("%q: unexpected findings %v", line, rulesOf(fs))
		}
	}
}

// A quoted value runs to its closing quote, and an unquoted one may hold "*".
// Both used to stop at the first quote, backtick or "*", so a password holding
// one was judged on the piece before it: too short to count, or letters only.
func TestScanReadsAValueToItsRealEnd(t *testing.T) {
	for _, line := range []string{
		`password: "P@ss*word1"`,
		`password: 'it"s-Abc123'`,
		"password: Hunter*2025x",
		"**Password:** Hunter*2025x",
		"**Password: Wint3r!x**",
		"db_pass = 'P@ss`word1'",
		// A value in a Markdown code span, which is how a memory often writes
		// one. The backtick opens it as a quote does; it used to end the value
		// before its first character.
		"Password: `Hunter2!x`",
		"**Password:** `Abc123!x`",
		"api_token = `Ab1!cd2\"ef`",
	} {
		if fs := Scan(line, ScopeSecrets); !hasRule(fs, genericRule) {
			t.Errorf("%q: findings %v, want %s", line, rulesOf(fs), genericRule)
		}
	}
	for _, line := range []string{
		"password: ********",
		"**password**: **required**",
		"password: *required*",
		"the `password: string` field",
		`password: "" (empty by default)`,
		`credential: "Bachelor's Degree"`,
		`token: "user's choice"`,
		"secret: 'the \"quoted\" word'",
		"password: `string`",
		"token: `config.apiToken`",
		"password: `<your-password>`",
		"secret: `process.env.APP_SECRET`",
		"password: `` (empty)",
		"token: `$TOKEN`",
		// "pass" is also a plain word, and prose puts a code span after it.
		"second pass: `>disconnect`",
		"review pass: `05816d2`",
		// A quote that never closes is not a quoted value: what trails it
		// (emphasis, the wrong quote) must not turn a reference into a secret.
		`api_token="config.apiKey**`,
		`api_token='$TOKEN"`,
		"api_token: `required**",
		"export api_token=\"$TOKEN` and more",
		`'x-api-key': config.apiKey,`,
		"fn(tokens: TokenSet, other: Thing)",
	} {
		if fs := Scan(line, ScopeSecrets); len(fs) != 0 {
			t.Errorf("%q: unexpected findings %v", line, rulesOf(fs))
		}
	}
}

// Text pasted from a chat, a web page or a PDF often has a no-break space after
// "Password:" where a space was. The value is still the value. Reading every
// Unicode space as the end of it left nothing to judge, and the line that the
// scan had always flagged went through clean.
func TestScanReadsAValueAfterANonASCIISpace(t *testing.T) {
	for _, line := range []string{
		"password:\u00a0Abc123!xyz",
		"Password:\u00a0Hunter2!pass",
		"password:\u3000Abc123!xyz",
		"password=\u2003Abc123!xyz",
		"api_key:\u00a0Zx9Qw3Rt7Yu1Io5P",
		"password: \u00a0Abc123!xyz",
		"**Password:**\u00a0Hunter2!pass",
		// And with an ordinary space after it too, which was never read.
		"password:\u00a0 Abc123!xyz",
		"Password:\u00a0\u00a0 Hunter2!pass",
		"token: \"\u00a0 Abc123!xyz\"",
		// A Unicode space other than the no-break space inside a value does
		// not end it, and a value flagged with one in front is not judged
		// again without it.
		"client_secret: Abc12\u20033!xyz",
		"password:\u3000abcdefgh",
		// A quote after such a space opens the value, as after a plain one.
		"password:\u3000\"S3cretValue!\"",
		"api_key=\u2003'Zx9Qw3Rt7Yu1Io5P'",
		"token:\u3000`Abc123!xyz`",
	} {
		if fs := Scan(line, ScopeSecrets); !hasRule(fs, genericRule) {
			t.Errorf("%q: findings %v, want %s", line, rulesOf(fs), genericRule)
		}
	}
	// Prose after such a space is still prose.
	for _, line := range []string{
		"password:\u00a0 see the vault",
		"token:\u00a0 string",
		"password:\u200btrue",
		// And under the bare word "pass", a code span is prose there too.
		"second pass:\u3000`>pull-all`",
	} {
		if fs := Scan(line, ScopeSecrets); len(fs) != 0 {
			t.Errorf("%q: unexpected findings %v", line, rulesOf(fs))
		}
	}
}

// A no-break space is a space to every rule: a line scans exactly as it does
// with a plain space in its place. Read as anything else, it hid the space the
// Authorization, curl and card-number rules match against, so those secrets
// went through clean, and a plain word glued to it after a key was a finding.
func TestScanReadsANoBreakSpaceAsASpace(t *testing.T) {
	for _, line := range []string{
		// Not flagged with a plain space, so not flagged with this one.
		"password: <your\u00a0password\u00a0here>",
		"password:\u00a0required",
		"password:\u00a0abcdefgh",
		"client_secret: Abc12\u00a03!xyz",
		// Flagged with a plain space, so flagged with this one.
		"Authorization: Bearer\u00a0Zx9Qw3Rt7Yu1Io5PaS8dF",
		"curl\u00a0-u\u00a0admin:Hunter2!pass https://example.com",
		"password:\u00a0Hunter2!pass",
		"card 4111\u00a01111\u00a01111\u00a01111",
	} {
		plain := strings.ReplaceAll(line, "\u00a0", " ")
		got, want := Scan(line, ScopeSecretsAndPII), Scan(plain, ScopeSecretsAndPII)
		if !reflect.DeepEqual(rulesOf(got), rulesOf(want)) {
			t.Errorf("%q: findings %v, want %v as for %q", line, rulesOf(got), rulesOf(want), plain)
		}
	}
	// The lines the equivalence rests on: the word is clean, the header and
	// the curl credential are found.
	if fs := Scan("password:\u00a0required", ScopeSecrets); len(fs) != 0 {
		t.Errorf("word after the key: unexpected findings %v", rulesOf(fs))
	}
	for _, line := range []string{
		"Authorization: Bearer\u00a0Zx9Qw3Rt7Yu1Io5PaS8dF",
		"curl\u00a0-u\u00a0admin:Hunter2!pass https://example.com",
	} {
		if fs := Scan(line, ScopeSecrets); len(fs) == 0 {
			t.Errorf("%q: no findings, want one", line)
		}
	}
}

// Project and service-account keys carry "-" and "_" in their body. The rule
// stopped at the first one, so a key with a separator in its first 20
// characters was not an OpenAI key at all, and a short one was nothing.
func TestScanFindsOpenAIKeysWithSeparators(t *testing.T) {
	for _, key := range []string{
		"sk-proj-Ab12-cdEF_gh34-ijKL_mn56",
		"sk-svcacct-Ab12_cdEF-gh34_ijKL-mn56",
		"sk-admin-Ab12-cdEF_gh34-ijKL_mn56",
		"sk-" + strings.Repeat("d", 40),
	} {
		if fs := Scan("OPENAI="+key, ScopeSecrets); len(fs) != 1 || fs[0].Rule != "openai-api-key" {
			t.Errorf("%q: findings %v, want one openai-api-key", key, rulesOf(fs))
		}
	}
	// Not a key: the same letters inside a longer hyphenated name, or a
	// hyphenated name that starts like a key. A generated body of this length
	// has a digit in it; a name made of words does not.
	for _, line := range []string{
		"see task-proj-management-dashboard-notes for the plan",
		"use sk-admin-dashboard-configuration-page for it",
		"sk-proj-management-dashboard-notes",
		"the sk-svcacct-rotation_and_expiry-runbook",
		// A digit alone does not make a name a key: a generated body has
		// capitals in it too.
		"see sk-admin-dashboard-configuration-page-v2",
		"sk-proj-management-dashboard-notes-2026",
		"sk-admin-Dashboard-Configuration-Page",
	} {
		if fs := Scan(line, ScopeSecrets); len(fs) != 0 {
			t.Errorf("%q: a hyphenated name read as a key: %v", line, rulesOf(fs))
		}
	}
	// A name like that still holds a key when 20 letters and digits run
	// unbroken inside it: the rule as it was before reads it, digit or not.
	for _, line := range []string{
		"sk-proj-abcdefghijklmnopqrstuv-more-words",
		"sk-proj-notes-and-then-sk-" + strings.Repeat("d", 24),
	} {
		if fs := Scan(line, ScopeSecrets); !hasRule(fs, "openai-api-key") {
			t.Errorf("%q: findings %v, want openai-api-key", line, rulesOf(fs))
		}
	}
	// Still a key with a letter or "_" stuck to its front, as it always was:
	// the wider body is for a key that stands alone, and must not cost these.
	for _, line := range []string{
		"xsk-proj-HwdhEcCDgerDK2LVHVoV",
		"key_sk-proj-Ot9ouePeS53zJkPOp9ONOHuyi5",
		"_sk-svcacct-rIYDyrOgrKGhPwuJOOf0",
		"xsk-" + strings.Repeat("d", 24),
	} {
		if fs := Scan(line, ScopeSecrets); !hasRule(fs, "openai-api-key") {
			t.Errorf("%q: findings %v, want openai-api-key", line, rulesOf(fs))
		}
	}
}

// A temporary (STS) access key id starts ASIA, not AKIA.
func TestScanFindsTemporaryAWSKeyIDs(t *testing.T) {
	if fs := Scan("session key ASIA"+"IOSFODNN7EXAMPLE", ScopeSecrets); !hasRule(fs, "aws-access-key-id") {
		t.Errorf("findings %v, want aws-access-key-id", rulesOf(fs))
	}
	// An all-caps word run that merely contains ASIA is not one.
	if fs := Scan("region SOUTHEASTASIA"+"PRODUCTIONCLUSTERNODE", ScopeSecrets); len(fs) != 0 {
		t.Errorf("a word run read as a key id: %v", rulesOf(fs))
	}
}

// A card number passes the Luhn check; a millisecond timestamp, an order id or
// any other long digit run fails it nine times in ten. Without the check every
// 13 to 16 digit run was a card in PII scope, which blocked the promote and made
// the override a habit.
func TestCardNumberNeedsALuhnCheck(t *testing.T) {
	for _, line := range []string{
		"card 4111 1111 1111 1111 on file",
		"card 4111-1111-1111-1111",
		"amex 378282246310005",
		"timestamp 1700000000000 then card 5555555555554444",
		// A date or a count written before a spaced card joins its digit run.
		// Checking only the first 16 digits of the run judged the date plus
		// half the card, and the card itself was never looked at.
		"2026-12-08 4111 1111 1111 1111",
		"2026 4111 1111 1111 1111",
		"12 4111 1111 1111 1111",
		"2026-12-08 3782 822463 10005",
		"4111 1111 1111 1111 2026-12-08",
		// Written in fours, a 13, 14 or 15 digit card ends in a short group.
		"2026-12-08 3782 8224 6310 005",
		"ref 12345 3056 9309 0259 04",
		"2026-12-08 4222 2222 2222 2",
		"7 3782-8224-6310-005 12",
	} {
		if fs := Scan(line, ScopeSecretsAndPII); !hasRule(fs, "card-number") {
			t.Errorf("%q: findings %v, want card-number", line, rulesOf(fs))
		}
	}
	for _, line := range []string{
		"timestamp 1700000000000",
		"order 1234567890123456",
		"build 2026 12 07 21 33 02 000",
		"2026-12-08 4111 1111 1111 1112",
		"ids 10000001 20000004 30000004",
		// A short group ends a card, it does not sit inside one: this date and
		// time add up to 14 digits that pass Luhn (2026 12 08 21 33 00).
		"run 7 2026 12 08 21 33 00",
		"2026-12-08 4111 1111 1111 2",
	} {
		if fs := Scan(line, ScopeSecretsAndPII); hasRule(fs, "card-number") {
			t.Errorf("%q: a digit run that is not a card read as one", line)
		}
	}
}

// A long wrapped blob (a base64 attachment, a log dump) joins into one logical
// segment. Building it re-read and re-copied the whole segment for every line,
// so the cost grew with the square of the length: 20,000 lines took over twenty
// seconds and froze the promote guard.
//
// The check is on growth, not on a time limit, so it holds on a slow machine
// and under the race detector: four times the lines may cost about four times
// as long, and the quadratic build cost sixteen.
func TestScanIsLinearOnALongWrappedBlob(t *testing.T) {
	if testing.Short() {
		t.Skip("timing test")
	}
	line := strings.Repeat("Ab1Cd2Ef3Gh4Ij5Kl6Mn7Op8Qr9St0Uv", 3)[:80]
	scan := func(lines int) time.Duration {
		content := strings.Repeat(line+"\n", lines)
		best := time.Duration(0)
		for i := 0; i < 2; i++ { // the better of two, to keep a stray pause out
			start := time.Now()
			Scan(content, ScopeSecretsAndPII)
			if took := time.Since(start); best == 0 || took < best {
				best = took
			}
		}
		return best
	}
	const small, factor = 2500, 4
	base, grown := scan(small), scan(small*factor)
	if ratio := float64(grown) / float64(base); ratio > 2.25*factor {
		t.Errorf("%d lines took %v and %d took %v: %.1f times as long for %d times the lines",
			small, base, small*factor, grown, ratio, factor)
	}
}

// The joined segment is the same text the slower build produced.
func TestLogicalSegmentsOfALongWrap(t *testing.T) {
	a, b, c := strings.Repeat("A1", 20), strings.Repeat("b2", 20), strings.Repeat("C3", 20)
	segs := logicalSegments("intro\nkey: " + a + "\n  " + b + "\n" + c + "\nprose after\nlast\\\n  joined")
	want := []segment{
		{"intro", 1, 1},
		{"key: " + a + b + c, 2, 4},
		{"prose after", 5, 5},
		{"lastjoined", 6, 7},
	}
	if len(segs) != len(want) {
		t.Fatalf("segments = %+v, want %+v", segs, want)
	}
	for i := range want {
		if segs[i] != want[i] {
			t.Errorf("segment %d = %+v, want %+v", i, segs[i], want[i])
		}
	}
}
