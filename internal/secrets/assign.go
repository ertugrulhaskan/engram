package secrets

import (
	"encoding/base64"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// genericRule names both assignment rules: the base64-shaped one in the rule
// table and mixedSecretAssignment. One name, because to the person reading the
// finding they are the same thing — a secret-named key holding a value.
const genericRule = "generic-secret-assignment"

// secretKeywords are the substrings that make a key name a secret.
var secretKeywords = []string{
	"password", "passwd", "secret", "token", "credential",
	"apikey", "api_key", "api-key", "access_key", "private_key",
}

// referenceValue reports whether a matched value is a placeholder or a
// reference rather than a secret: a run of one or two distinct characters
// (xxxxxxxx, ********), or an IDENTIFIER that names the secret without holding
// it — CONSTANT_CASE (DB_PASSWORD_FROM_VAULT) or a dotted path (config.apiKey)
// that contains a secret word and no digit.
//
// The identifier shape is what keeps this narrow. "Contains a secret word, no
// digit" alone also matched weak real passwords like mysecretpassword or
// my-token-value-here, which the guard has always reported; a miss here is
// permanent (the value lands in git), so anything that isn't plainly an
// identifier is still treated as a secret.
func referenceValue(v string) bool {
	if distinctRunes(v) <= 2 {
		return true
	}
	if strings.ContainsAny(v, "0123456789") || !identifierShaped(v) {
		return false
	}
	lv := strings.ToLower(v)
	for _, k := range secretKeywords {
		if strings.Contains(lv, k) {
			return true
		}
	}
	return false
}

// identifierShaped reports whether v reads as a code identifier: letters only
// (plus "_" and "."), and either CONSTANT_CASE with an underscore or a dotted
// path. camelCase is deliberately not enough: MySecretPassword is as likely a
// real password as a variable name, and the guard has always reported it.
func identifierShaped(v string) bool {
	var upper, lower bool
	for _, r := range v {
		switch {
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsLower(r):
			lower = true
		case r == '_' || r == '.':
		default:
			return false
		}
	}
	switch {
	case upper && !lower && strings.Contains(v, "_"):
		return true // CONSTANT_CASE
	case strings.Contains(v, "."):
		return true // dotted path
	default:
		return false
	}
}

// assignmentKey finds the key and separator of a key = value / key: value pair,
// up to the quote that may open the value (captured, so the value can be read to
// the quote that closes it). The value is read by assignedValue, not by this
// pattern, on purpose: a pattern that also consumed the value matched leftmost
// and without overlap, so an ordinary key swallowed a secret-named pair sitting
// in its value ("Note: password=…", "Run: API_TOKEN=… ./start", a URL's
// "https:" before "?password=…") and nothing ever looked inside it.
//
// Markdown emphasis around the key or the colon is allowed — "**Password:** x"
// and "**Password**: x" are how memories often write a credential. So is a
// code span around the value ("Password: `x`"): its backtick opens the value
// the way a quote does.
var assignmentKey = regexp.MustCompile("([A-Za-z_][\\w.-]*)[*_]{0,3}[\"']?\\s*[:=][*_]{0,3}\\s*([\"'`]?)")

// assignedValueMin is the shortest value judged: Abc123! is a real password, so
// plausibleSecretValue does the filtering, not the length. The rule table's
// assignment rule only accepts a base64-shaped value of 12 or more characters,
// so a password with a symbol in its first twelve characters, or under twelve
// long, matched nothing there.
//
// assignedValueMax bounds how much of an unbroken run is read as one value. A
// password is far shorter; the bound is what keeps a megabyte of wrapped base64
// under a secret-named key from being re-read for every key found inside it.
const (
	assignedValueMin = 6
	assignedValueMax = 512
)

// mixedSecretAssignment returns the first assignment whose key names a secret
// and whose value reads as one, or "".
func mixedSecretAssignment(s string) string {
	for _, ix := range assignmentKey.FindAllStringSubmatchIndex(s, -1) {
		key, quote := s[ix[2]:ix[3]], s[ix[4]:ix[5]]
		if !keyNamesSecret(key) {
			continue
		}
		// "pass" alone is also a plain word, and prose puts a code span after
		// it ("second pass: `>pull`"). Measured on a tree of real notes, every
		// code-span value this rule found under it was that. DB_PASS and
		// "password" are not words, so a code span under those is still read.
		if quote == "`" && strings.EqualFold(key, "pass") {
			continue
		}
		rest := s[ix[1]:]
		value := assignedValue(rest, quote)
		if !secretValue(value) {
			// A Unicode space other than the no-break space (Scan has made that
			// one a plain space) may sit where a space was ("password:\u3000x").
			// The key pattern skips ASCII spaces only, so the value above began
			// with that space, and may be nothing else. Read again from the
			// first character that is not a space. Second, so that what the
			// first reading flags is never lost.
			if past := strings.TrimLeftFunc(rest, unicode.IsSpace); past != rest {
				// The quote that opens the value may come after that space too
				// ("password:\u3000\"x\""): the key pattern never reached it,
				// and read unquoted the value ended at it, empty.
				q := quote
				if q == "" && past != "" && strings.ContainsRune("\"'`", rune(past[0])) &&
					(past[0] != '`' || !strings.EqualFold(key, "pass")) {
					q, past = past[:1], past[1:]
				}
				value = assignedValue(past, q)
			}
		}
		if secretValue(value) {
			return s[ix[0]:ix[1]] + value
		}
	}
	return ""
}

// secretValue reports whether an assigned value is long enough to judge and
// reads as a secret. The length is in characters, as the pattern this replaced
// counted it: in bytes, a zero-width space in front of "true" made it six long.
func secretValue(value string) bool {
	return utf8.RuneCountInString(value) >= assignedValueMin && plausibleSecretValue(value)
}

// assignedValue reads the value that starts rest. It runs to the next space,
// tab or line break: the ASCII ones only, the set the pattern this replaced
// ended a value at, plus the no-break space, which Scan turns into a space
// before any rule runs. Any other Unicode space is part of the value, as it was
// there. Ending at those too read "Password:\u3000x" as an empty value, and a
// line the scan had always flagged went through clean.
// A value opened by a quote or a backtick ends at that same
// character, so the others and "*" can all be part of it ("P@ss*word1"); a
// space still ends it first, so a quoted passphrase is judged on its first
// word, as it always was (read whole, quoted prose with a digit in it would be
// flagged). An unquoted
// one ends at any quote or backtick, which there closes whatever span the pair
// sits in (`password: string`), and loses the "*" around it, which is markdown
// emphasis ("**Password: x**", "password: **required**"); a "*" inside it stays
// (Hunter*2025x). Stopping
// at the first of any of these, as the value used to, judged such a password on
// the piece in front: too short to count, or letters only.
func assignedValue(rest, quote string) string {
	end, closed := len(rest), false
	for i, r := range rest {
		if i >= assignedValueMax || r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' {
			end = i
			break
		}
		if quote != "" && string(r) == quote {
			end, closed = i, true
			break
		}
		if quote == "" && (r == '"' || r == '\'' || r == '`') {
			end = i
			break
		}
	}
	if quote != "" && !closed {
		// Never closed before the value ran out, so it is not a quoted value:
		// read it as an unquoted one. Kept as it was, whatever trailed it
		// ("config.apiKey**", `$TOKEN"`) became part of the value, and a
		// reference stopped looking like one.
		return assignedValue(rest, "")
	}
	value := rest[:end]
	if quote == "" {
		value = strings.Trim(value, "*")
	}
	return value
}

// keyNamesSecret reports whether an identifier names a secret: it contains a
// secret keyword, or one of its segments is exactly "pass", "pwd" or "pw" — so
// DB_PASS, dbPwd and "pw:" count, while bypass, passport and compass do not.
func keyNamesSecret(key string) bool {
	lk := strings.ToLower(key)
	for _, k := range secretKeywords {
		if strings.Contains(lk, k) {
			return true
		}
	}
	for _, seg := range identSegments(key) {
		if seg == "pass" || seg == "pwd" || seg == "pw" {
			return true
		}
	}
	return false
}

// identSegments splits an identifier on _ . - and on lower→upper camelCase
// boundaries, lowercased: "DB_PASS" → [db pass], "dbPwd" → [db pwd].
func identSegments(key string) []string {
	var segs []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			segs = append(segs, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	rs := []rune(key)
	for i, r := range rs {
		switch {
		case r == '_' || r == '.' || r == '-':
			flush()
		case unicode.IsUpper(r) && i > 0 && unicode.IsLower(rs[i-1]):
			flush()
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
	}
	flush()
	return segs
}

// plausibleSecretValue reports whether an assigned value reads as a secret
// rather than code, a reference or a placeholder. It needs a letter plus a digit
// or a symbol — what passwords are made of, and what an identifier reference
// (newPassword) or a plain word (required) lacks.
//
// Every exclusion matches the WHOLE shape of a reference, never a substring or
// a single character: a miss here lands a credential in git for good, and the
// first version, which refused any value containing "your", "example", a
// bracket, or starting with "%", waved through real passwords like
// Yourbaby123!, P@ss(word)1x and %Secret123!x.
func plausibleSecretValue(v string) bool {
	// Trailing ",", ";", ")" and ":" close a line of code, not a password:
	// `'x-api-key': config.apiKey,`, `fn(tokens: TokenSet, …)` and
	// `refresh(tokens: TokenSet): Promise<…>` all matched on them, measured
	// against a real tree of memories. Whatever remains is still judged.
	if codeReference(v) { // before trimming: a call keeps its ")" (getSecret())
		return false
	}
	v = strings.TrimRight(v, ",;):")
	if v == "" || referenceValue(v) || codeReference(v) || placeholder(v) {
		return false
	}
	if isoDate.MatchString(v) {
		return false
	}
	var letter, digit, symbol bool
	for _, r := range v {
		switch {
		case unicode.IsLetter(r):
			letter = true
		case unicode.IsDigit(r):
			digit = true
		// A quote or backtick is not the symbol that makes a value a password.
		// A quoted value is read to its closing quote, so it can hold the other
		// quote, and in prose that is an apostrophe: credential: "Bachelor's
		// Degree" would otherwise be letters plus a symbol.
		case !strings.ContainsRune("_-./'\"`", r):
			symbol = true
		}
	}
	return letter && (digit || symbol)
}

// codeShapes are values that point at a secret in code or config: an env-var
// reference ($DB_PASS, ${DB_PASS}, %DB_PASS%), a templating or placeholder
// wrapper (<your-token>, {{ .Values.x }}), a call or method call
// (z.string().min(8), getSecret()), an index or generic (Optional[str],
// os.environ["KEY"]), or a URL or filesystem path.
var codeShapes = []*regexp.Regexp{
	regexp.MustCompile(`^\$(?:\{|[A-Z_][A-Z0-9_]*$)`),
	regexp.MustCompile(`^%[A-Za-z_][A-Za-z0-9_]*%$`),
	regexp.MustCompile(`^<[^<>]*>$`),
	regexp.MustCompile(`^\{\{.*\}\}$|\$\{[A-Za-z_][\w.]*\}`),
	regexp.MustCompile(`^[A-Za-z_]\w*(?:\.[A-Za-z_]\w*|\([^()]*\))*\([^()]*\)(?:\.[A-Za-z_]\w*|\([^()]*\))*$`),
	regexp.MustCompile(`^[A-Za-z_][\w.]*\[.*\]$`),
	regexp.MustCompile(`^[a-z][a-z0-9+.-]*://`),
	regexp.MustCompile(`^(?:~|\.\.?)/|^/[^/]+/`),
	regexp.MustCompile(`^(?:process\.env|os\.environ|os\.getenv|getenv)\b`),
}

func codeReference(v string) bool {
	for _, re := range codeShapes {
		if re.MatchString(v) {
			return true
		}
	}
	return false
}

// placeholder reports a value that is filler rather than a credential: masked
// runs (xxxx, ****, ...) or a separator-joined phrase built from placeholder
// words (your-token-here, example_key) with no digit. Words count only as whole
// tokens, so Yourbaby123! or MyExample#Pass9 are still reported.
func placeholder(v string) bool {
	lv := strings.ToLower(v)
	if strings.Contains(lv, "xxxx") || strings.Contains(v, "****") || strings.Contains(v, "...") {
		return true
	}
	if strings.ContainsAny(v, "0123456789") {
		return false
	}
	for _, tok := range strings.FieldsFunc(lv, func(r rune) bool { return strings.ContainsRune("-_ ()[]<>", r) }) {
		switch tok {
		case "your", "example", "placeholder", "redacted", "dummy", "sample", "changeme":
			return true
		}
	}
	return false
}

var isoDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)

func distinctRunes(s string) int {
	seen := map[rune]bool{}
	for _, r := range s {
		seen[r] = true
	}
	return len(seen)
}

// authHeader finds an HTTP Authorization header with its scheme and credential,
// as a memory quotes one from a curl command or a request dump. It is anchored on
// the header name: "Basic" and "Bearer" alone are ordinary words ("Basic
// infrastructure-as-code"), and a rule on them would fire on prose.
var authHeader = regexp.MustCompile("(?i:authorization)[\"']?\\s*[:=]\\s*[\"']?\\s*((?i:basic|bearer|token))\\s+([^\\s\"'`]{8,})")

// curlUser finds curl's -u / --user argument, user:password, anywhere after curl
// on the line: a URL with a query string ("?a=1&b=2") often comes first, so the
// gap may hold any character. The password runs to the next whitespace or quote.
var curlUser = regexp.MustCompile("\\bcurl\\b.*?\\s(?:-u|--user)[\\s=]+[\"']?([^\\s\"':]+):([^\\s\"'`]{6,})")

// bearerMinLen is the shortest Bearer or Token value reported. Under it, a word
// with a digit after the scheme ("Bearer token123") is as likely as a credential.
const bearerMinLen = 12

// commandSubstitution reports a value that opens a shell command substitution:
// `Bearer $(vault-read-token)`, `curl -u admin:$(pass show ci)`. The value is cut
// at the first space, so only the opening is there to go by. Checked for these
// two positions only, and not added to codeShapes: after a secret-named key,
// "$(" can open a real password, and that layer reports it.
func commandSubstitution(v string) bool { return strings.HasPrefix(v, "$(") }

// bracedPlaceholder reports a value wrapped whole in one pair of braces or
// square brackets, the way API docs write a slot: `Bearer {access_token}`,
// `Bearer [YOUR_TOKEN]`. codeShapes has the <…> and {{…}} forms; these two are
// checked for a bearer value only, where a generated token never has the shape.
var bracedPlaceholder = regexp.MustCompile(`^(?:\{[^{}]*\}|\[[^\[\]]*\])$`)

// bearerCredential reports whether v, the value after a Bearer or Token scheme,
// reads as a credential. The header already says what the value is, so the
// question is only whether it is a real one:
//
//   - not a reference or a placeholder, in any of the shapes above;
//   - not a hyphenated phrase ("the Authorization: Bearer flow-with-refresh-
//     tokens-v2 is used"): three or more separator-joined pieces of which at most
//     one is not a plain word;
//   - and either a letter with a digit or symbol (plausibleSecretValue), or a
//     single unbroken run that test alone would turn away: digits only, or
//     letters only when long enough to be generated (bearerPlainMinLen).
func bearerCredential(v string) bool {
	v = strings.TrimRight(v, ",;):.\\") // sentence punctuation, or a shell line continuation
	if len(v) < bearerMinLen || commandSubstitution(v) || bracedPlaceholder.MatchString(v) ||
		codeReference(v) || placeholder(v) || referenceValue(v) || numberedPlaceholder(v) || phrase(v) {
		return false
	}
	if plausibleSecretValue(v) {
		return true
	}
	// What is left has no letter-plus-digit mix: digits only, or letters only.
	// Digits are never a word, so they count from the ordinary minimum; letters
	// need the longer run.
	digits, letters := true, true
	for _, r := range v {
		switch {
		case r >= '0' && r <= '9':
			letters = false
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z':
			digits = false
		default:
			return false
		}
	}
	return digits || (letters && len(v) >= bearerPlainMinLen)
}

// curlPassword reports whether v, the password half of curl's -u user:password,
// is a real one. The position already says it is a password, so a value made of
// letters alone counts (correcthorsebattery), which plausibleSecretValue would
// turn away. Only what is plainly not a password is left out: a reference, a
// placeholder, a command substitution, or a word that stands in for one.
func curlPassword(v string) bool {
	v = strings.TrimRight(v, ",;)\\")
	if len(v) < 6 || commandSubstitution(v) || codeReference(v) || placeholder(v) || referenceValue(v) || numberedPlaceholder(v) {
		return false
	}
	switch strings.ToLower(v) {
	case "password", "passwd", "secret", "apikey", "api_key", "api-key", "mypassword", "changeme":
		return false
	}
	return true
}

// bearerPlainMinLen is the shortest all-letter bearer value reported: long enough
// that it is not a word ("internationalization" is 20 letters).
const bearerPlainMinLen = 24

// phrase reports a value that is words joined by separators and not a token: at
// least three pieces, all but at most one of them letters only and in one case.
// A generated value mixes digits or cases inside its pieces, so a UUID or a
// dotted token is not a phrase.
func phrase(v string) bool {
	pieces := strings.FieldsFunc(v, func(r rune) bool { return r == '-' || r == '_' || r == '.' })
	if len(pieces) < 3 {
		return false
	}
	words := 0
	for _, p := range pieces {
		if p == strings.ToLower(p) || p == strings.ToUpper(p) {
			if !strings.ContainsFunc(p, func(r rune) bool { return !unicode.IsLetter(r) }) {
				words++
			}
		}
	}
	return words >= len(pieces)-1
}

// contextCredential returns the first credential on s that is named by its
// position, with the rule that names it, or "". A value has to read as a secret
// (plausibleSecretValue), so `Authorization: Bearer $TOKEN`, `Bearer <token>`,
// `curl -u user:password` and `curl -u "$USER:$PASS"` stay clean, and so do a
// placeholder that carries a number (`Bearer YOUR_API_TOKEN_HERE_1234`) and a
// command substitution (`Bearer $(vault-read-token)`).
func contextCredential(s string) (rule, match string) {
	for _, m := range authHeader.FindAllStringSubmatch(s, -1) {
		if strings.EqualFold(m[1], "basic") {
			if basicCredential(m[2]) {
				return "http-authorization-header", m[0]
			}
			continue
		}
		if bearerCredential(m[2]) {
			return "http-authorization-header", m[0]
		}
	}
	for _, m := range curlUser.FindAllStringSubmatch(s, -1) {
		if curlPassword(m[2]) {
			return "curl-user-password", m[0]
		}
	}
	return "", ""
}

// basicCredential reports whether v is the value of a Basic Authorization header
// that holds a real credential: base64 that decodes to printable user:password,
// with a password that is not a placeholder word. Decoding is what keeps this
// precise, since base64 of ASCII sits under the entropy bar and has no other
// mark. The documentation example user:password decodes to a placeholder and
// stays clean.
func basicCredential(v string) bool {
	// The match runs to the next whitespace or quote, so the punctuation of the
	// sentence around it comes along ("…Basic YWRtaW46aHVudGVyMg==. then retry").
	v = strings.TrimRightFunc(v, func(r rune) bool {
		return !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '+' || r == '/' || r == '=')
	})
	raw, err := base64.StdEncoding.DecodeString(v)
	if err != nil {
		if raw, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(v, "=")); err != nil {
			return false
		}
	}
	_, pass, ok := strings.Cut(string(raw), ":")
	if !ok || len(pass) < 4 {
		return false
	}
	for _, r := range pass {
		if r < 0x20 || r > 0x7e {
			return false // not text: v was not base64 of a credential
		}
	}
	switch strings.ToLower(pass) {
	case "password", "passwd", "pass", "secret", "token":
		return false
	}
	return !placeholder(pass) && !referenceValue(pass) && !codeReference(pass)
}

// numberedPlaceholder reports a placeholder or a reference that carries digits,
// which placeholder and referenceValue both let through on purpose: under a
// secret-named key a digit is what separates Yourbaby123! from your-token-here.
// A bearer token is generated, not chosen, so there the words decide:
// YOUR_API_TOKEN_HERE_1234 and example-token-12345678 are filler.
func numberedPlaceholder(v string) bool {
	letters := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return -1
		}
		return r
	}, v)
	letters = strings.Trim(letters, "_-.")
	if letters == "" {
		return false // all digits: nothing left to read as words
	}
	return placeholder(letters) || referenceValue(letters)
}

// discordToken is the shape of a Discord bot token: three dot-joined base64url
// parts (the bot's id, a timestamp, an HMAC). The dots split it into runs shorter
// than the entropy layer reads, so only its shape can catch it. The shape alone
// also fits a dotted identifier (MyApplicationConfigLoader.method.someLongName…),
// so checkedToken decodes the first part: in a token it is the bot's numeric id,
// 17 to 20 digits, which is 23 to 27 base64 characters (the pattern takes 23–26).
var discordToken = regexp.MustCompile(`\b([MNO][A-Za-z0-9_-]{22,25})\.[A-Za-z0-9_-]{6}\.[A-Za-z0-9_-]{27,}`)

// gitlabRunnerToken is glrt- and a generated body. The body's alphabet includes
// "-", so hyphenated prose fits it too ("the glrt-registration-token-flow-for-
// runners"); checkedToken asks for a digit, which a generated body of 20 or more
// characters has and a phrase does not.
var gitlabRunnerToken = regexp.MustCompile(`\bglrt-([0-9A-Za-z_-]{20,})`)

// checkedToken returns the first token on s whose shape is too loose to report on
// a regex alone, once a check on the match confirms it, with its rule name; or "".
func checkedToken(s string) (rule, match string) {
	for _, m := range discordToken.FindAllStringSubmatch(s, -1) {
		id, err := base64.RawURLEncoding.DecodeString(m[1])
		if err != nil || len(id) < 15 {
			continue
		}
		digits := true
		for _, c := range id {
			if c < '0' || c > '9' {
				digits = false
				break
			}
		}
		if digits {
			return "discord-bot-token", m[0]
		}
	}
	for _, m := range gitlabRunnerToken.FindAllStringSubmatch(s, -1) {
		if strings.ContainsAny(m[1], "0123456789") {
			return "gitlab-token", m[0]
		}
	}
	return "", ""
}
