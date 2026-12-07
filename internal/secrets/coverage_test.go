package secrets

import (
	"encoding/base64"
	"strings"
	"testing"
)

// discordFixture builds a string in the shape of a Discord bot token for the
// given bot id: base64url of the id, a 6-character part, a 27-character part. It
// is assembled here and not written out, like the other provider fixtures below,
// so the source holds nothing a secret scanner would take for a real token.
func discordFixture(id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(id)) + "." + strings.Repeat("Ab", 3) + "." + strings.Repeat("Zn9", 9)
}

// Credentials the scanner used to miss, so the promote guard waved them into a
// shared git repo where a leak is effectively permanent. Each is a common real
// shape: a password with symbols or under 12 characters (the generic rule's
// value class was base64-only, 12+), a key named with a keyword it lacked
// (PASS, PWD, CREDENTIAL), or a provider token with no rule of its own.
func TestScanCatchesFormerlyMissedCredentials(t *testing.T) {
	cases := []struct{ name, content string }{
		{"password with symbols", `DB_PASSWORD=P@ssw0rd!2024xyz`},
		{"short password with symbol", `PASSWORD=Summer2024!`},
		{"quoted yaml password", `password: "P@ssw0rd123"`},
		{"symbol early in value", `password: Hunter2!Hunter2!Hunter2`},
		{"token with dollar", `export TOKEN="ab12$cd34ef56gh78"`},
		{"PASS keyword", `DB_PASS=Tr0ub4dor3xyzabc`},
		{"pwd keyword", `pwd=Zx9fQk2LmN8vTr4Y`},
		{"credential keyword", `smtp_credential: Xk3!pQ9#mW`},
		{"gitlab pat in prose", "the deploy uses glpat-" + strings.Repeat("Ab3_", 5) + " for CI"},
		{"shopify", "shpat_" + strings.Repeat("0a1b2c3d", 4)},
		{"digitalocean", "dop_v1_" + strings.Repeat("0123456789abcdef", 4)},
		{"mailgun", "key-" + strings.Repeat("0123456789abcdef", 2)},
		{"twilio api key", "SK" + strings.Repeat("0123456789ABCDEF", 2)},
		{"hugging face", "hf_" + strings.Repeat("AbCdEfGhIjKlMnOpQ", 2)},
		{"npm", "npm_" + strings.Repeat("A1b2C3d4E5f6", 3)},
		// Weak but real values the guard has always reported — the reference
		// filter must not swallow them for merely containing a secret word.
		{"lowercase password with the word in it", `password=mysecretpassword`},
		{"dashed token with the word in it", `API_TOKEN=my-token-value-here`},
		// Passwords the first reference filter swallowed by substring.
		{"contains your", `DB_PASSWORD=Yourbaby123!`},
		{"contains parentheses", `PASSWORD=P@ss(word)1x`},
		{"contains example", `password: MyExample#Pass9`},
		{"starts with percent", `password=%Secret123!x`},
		// A real secret after a reference on the same line.
		{"secret after a reference", `DB_PASSWORD=DB_PASSWORD_FROM_VAULT ADMIN_SECRET=correcthorsebatterystaple`},
		// camelCase values the old rule reported must still be reported.
		{"camelCase password", `password: MySecretPassword`},
		{"camelCase api key", `API_KEY=NextApiKeyValue`},
		// Markdown bold keys, the way memories often write them.
		{"bold key, colon inside", `**Password:** Summer2024!`},
		{"bold key, colon outside", `**DB password**: Tr0ub4dor&3`},
		{"braces inside a password", `password: Pa$$w0rd}}x`},
		// Short real passwords.
		{"seven characters", `password: Abc123!`},
		{"short DB_PASS", `DB_PASS=Hunt3r!`},
		{"short, bold key", `**Password:** s3cr3t#1`},
		// Dots, parentheses or an env-ish word inside a real password.
		{"dot and parens inside", `password: P@ss.word(1)x`},
		{"call-like inside", `password: Abc.def(1)!`},
		{"getenv inside", `password: Mygetenv123!`},
		// Shapes with no secret-named key, so no layer saw them.
		{"slack app-level token", "slack app token xapp-1-A0ABC12DEF3-1000000000042-" + strings.Repeat("0123456789abcdef", 4)},
		{"gitlab runner token", "runner registered with glrt-" + strings.Repeat("Ab3_", 5)},
		{"basic auth header, then a full stop", `send Authorization: Basic YWRtaW46aHVudGVyMg==. then retry`},
		{"basic auth header, in brackets", `[Authorization: Basic YWRtaW46aHVudGVyMg==]!`},
		{"discord bot token", "bot token " + discordFixture("198622483471925248")},
		{"basic auth header", `curl -H 'Authorization: Basic ZGVwbG95OnE3WGs5TG0yUnA0' https://ci.example.com`},
		{"basic auth header, unpadded", `Authorization: Basic YWRtaW46aHVudGVyMg`},
		{"bearer header, short hex", `Authorization: Bearer 8f3a9c1e7b2d4a6f5e0c`},
		{"token scheme header", `"Authorization": "Token 9944b09199c62bcf9418ad846dd0e4bbdfc6ee4b"`},
		{"curl -u", `Run: curl -u admin:S3cr3tP4ssw0rd https://api.example.com/v1`},
		{"curl --user, quoted", `curl -s --user "deploy:q7Xk9Lm2Rp4" https://ci.example.com`},
		{"curl -u after a URL with a query string", `curl "https://api.example.com/x?a=1&b=2" -u admin:S3cr3tP4ssw0rd`},
		{"curl -u after a pipe into curl", `echo hi | curl -d @- https://api.example.com -u admin:S3cr3tP4ssw0rd`},
		{"bearer header, twelve characters", `curl -H "Authorization: Bearer abcDEF123456" https://api.example.com`},
		{"bearer header, digits only", `Authorization: Bearer 123456789012345678901234`},
		{"bearer header, sixteen digits", `Authorization: Bearer 1234567890123456`},
		{"bearer header, before a line continuation", `curl -H "Authorization: Bearer 8f3a9c1e7b2d4a6f5e0c\` + "\n" + `  https://api.example.com`},
		{"curl -u, letters only", `curl -u admin:correcthorsebattery https://api.example.com`},
		{"bearer header, letters only", `Authorization: Bearer abcdefghijklmnopqrstuvwxyzabcdef`},
		{"bearer header, a UUID", `Authorization: Bearer 550e8400-e29b-41d4-a716-446655440000`},
		{"bearer header, then a full stop", `use Authorization: Bearer 8f3a9c1e7b2d4a6f5e0c.`},
		{"discord bot token, 17-digit id", "bot token " + discordFixture("12345678901234567")},
		{"pw key", `db login: pw: Summer2024!x`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if fs := Scan(c.content, ScopeSecrets); len(fs) == 0 {
				t.Errorf("no finding for %q", c.content)
			}
		})
	}
}

// What a memory says ABOUT secrets must stay clean, or the guard cries wolf and
// people learn to press the override by habit — which is worse than a miss.
// Config references, code, types, placeholders, prose, and hashes.
func TestScanLeavesSecretTalkAlone(t *testing.T) {
	clean := []string{
		`password: ${DB_PASSWORD}`,
		`token: process.env.GITHUB_TOKEN`,
		`api_key = os.environ["OPENAI_API_KEY"]`,
		`password: z.string().min(8)`,
		`password: Optional[str] = None`,
		`token: <your-token-here>`,
		`secret: {{ .Values.secret }}`,
		`password: required`,
		`token: string | null`,
		`password: newPassword`,
		`DB_PASSWORD=DB_PASSWORD_FROM_VAULT`,
		`password=******** (redacted)`,
		`token: xxxxxxxxxxxxxxxx`,
		`The password must be at least 12 characters and contain a symbol.`,
		`bypass=enabled-for-tests`,
		`passport: renewed-2026`,
		`commit 3f2a9c1d8e7b6a5f4e3d2c1b0a9f8e7d6c5b4a39 fixed the token refresh`,
		`sha256 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef`,
		`md5 9e107d9d372bb6826bd81d3542a419d6`,
		`see https://docs.example.com/auth/tokens for how rotation works`,
		// Code inside memories — the two shapes a measurement against a real tree
		// of memories flagged before the trailing-punctuation and reference checks.
		`  'x-api-key': config.widgetsApiKey,`,
		`  fetchItems(tokens: TokenSet, projectId: string): Promise<Item[]>`,
		`  refresh(tokens: TokenSet): Promise<TokenSet>`,
		`token = getSecret()`,
		`password: fetchPassword()`,
		// Authorization headers and curl -u that hold no credential.
		`Authorization: Bearer $TOKEN`,
		`Authorization: Bearer ${ACCESS_TOKEN}`,
		`Authorization: Bearer <token>`,
		`Authorization: Bearer {access_token}`,
		`-H "Authorization: Bearer $(gcloud auth print-access-token)"`,
		`Authorization: Bearer your-access-token-here`,
		`Authorization: Bearer access_token_from_login`,
		`Authorization: Basic <base64 of user:password>`,
		`Authorization: Basic dXNlcjpwYXNzd29yZA==`,     // user:password, the documentation example
		`Authorization: Basic dXNlcm5hbWU6cGFzc3dvcmQ=`, // username:password
		`the Authorization header carries a Bearer token issued at login`,
		`Basic infrastructure-as-code setup, see the Bearer flow below`,
		`curl -u user:password https://api.example.com`,
		`curl -u "$USER:$PASS" https://api.example.com`,
		`curl -u username:<password> https://api.example.com`,
		`curl -u admin: https://api.example.com`,
		`curl -sS -u "${CI_USER}:${CI_TOKEN}" https://ci.example.com`,
		`curl https://example.com/a:b -o out.txt`,
		`pw: 100`,
		// The Discord shape on a dotted identifier: 25 characters, 6, then 27 or more.
		`MyApplicationConfigLoader.method.someLongFunctionNameThatGoesOnAndOn is logged`,
		`NotificationServiceClient.Method.handleIncomingWebhookPayloadForUser`,
		// glrt- followed by hyphenated prose, not a generated body.
		`the glrt-registration-token-flow-for-runners-is documented`,
		// Placeholders that carry a number.
		`Authorization: Bearer YOUR_API_TOKEN_HERE_1234`,
		`Authorization: Bearer example-token-12345678`,
		`Authorization: Token your_token_goes_here_42`,
		// Command substitutions, and a value too short to be a bearer token.
		`curl -H "Authorization: Bearer $(vault-read-token)" https://api.example.com`,
		`curl -u admin:$(get-password) https://api.example.com`,
		`curl -u "admin:$(pass show ci/deploy)" https://api.example.com`,
		`Authorization: Bearer token123`,
		`Authorization: Bearer [YOUR_ACCESS_TOKEN]`,
		// A hyphenated phrase after the scheme, with a digit in it.
		`the Authorization: Bearer flow-with-refresh-tokens-v2 is used`,
		`Authorization: Bearer token_from_step_3_above`,
		// One word, however long.
		`Authorization: Bearer internationalization`,
		`Authorization: Bearer your-token-here-abc\`,
		// Words that stand in for a curl password.
		`curl -u admin:changeme https://api.example.com`,
		`curl -u myuser:mypassword https://api.example.com`,
		`curl -u user:your-password-here https://api.example.com`,
		`Authorization: Bearer {{access_token}}`,
	}
	for _, c := range clean {
		if fs := Scan(c, ScopeSecrets); len(fs) != 0 {
			t.Errorf("false positive on %q: %+v", c, fs)
		}
	}
}
