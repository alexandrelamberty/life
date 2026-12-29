package secrets

import (
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

const pem = "-----BEGIN RSA PRIVATE KEY-----\nMIIabc\ndef\n-----END RSA PRIVATE KEY-----\n"

// Every value here is made up.
func TestFind(t *testing.T) {
	cases := []struct {
		name, in string
		want     []string
	}{
		{"json", `{"username": "life", "password": "hun\"ter2", "port": 5432}`, []string{`hun\"ter2`}},
		{"json number", `{"password": 12345, "x": 1}`, []string{"12345"}},
		{"json on one line, unquoted", `{password: hunter2, user: x}`, []string{"hunter2"}},
		{"json list", `{"unseal_keys_b64": ["aaa", "bbb"], "n": ["c"]}`, []string{"aaa", "bbb"}},
		{"json object", `{"credentials": {"user": "u", "nested": {"k": "v"}}, "a": "b"}`, []string{"u", "v"}},
		{"json over lines", "{\n  \"api_key\":\n    \"x\",\n  \"token\": \"t0\"\n}", []string{"x", "t0"}},
		{"connection string", `"connection_url": "postgresql://life:hunter2@db:5432/x?sslmode=off"`, []string{"hunter2"}},
		{"url with @ in the password", "postgres://u:p@ss@db/x", []string{"p@ss"}},
		{"url template", `"postgresql://{{username}}:{{password}}@db/x"`, nil},
		{"url without a password", "https://example.com:8080/a and ssh://git@host/x", nil},
		{"env", "DB_USER=life\nDB_PASSWORD=hunter2 # prod\nexport API_KEY='k1'\nDB_PASS=p\n", []string{"hunter2 # prod", "k1", "p"}},
		{"env with spaces in the value", "PASSWORD=correct horse battery\n", []string{"correct horse battery"}},
		{"crlf", "PASSWORD=x1\r\nA=b\r\n", []string{"x1"}},
		{"yaml", "db:\n  user: life\n  password: hunter2\n  secret: \"s\"\n", []string{"hunter2", "s"}},
		{"yaml block", "secret: |\n  line one\n  line two\nnext: x\n", []string{"line one\n  line two"}},
		{"yaml nested", "secrets:\n  first: a1\n  second: 'b2'\nother: c\n", []string{"a1", "b2"}},
		{"yaml list", "tokens:\n- t1\n- t2\nother: c\n", []string{"t1", "t2"}},
		{"kubernetes secret", "kind: Secret\ndata:\n  user: bGlmZQ==\n  x: aHVudGVyMg==\ntype: Opaque\n", []string{"bGlmZQ==", "aHVudGVyMg=="}},
		{"toml", "[db]\npassword = \"hunter2\"\nmulti_secret = \"\"\"\na\nb\"\"\"\n", []string{"hunter2", "\na\nb"}},
		{"connection parameters", "conn: host=db password=hunter2 user=x", []string{"hunter2"}},
		{"query", "https://x.org/a?token=abc&user=me", []string{"abc"}},
		{"camel case", `clientSecret: "a", dbPass: 'b'`, []string{"a", "b"}},
		{"xml", `<user>u</user><dbPassword type="x">hunter2</dbPassword>`, []string{"hunter2"}},
		{"command line", "mysql --user u --password hunter2 db; x --api-key=k9 y", []string{"hunter2", "k9"}},
		{"netrc", "machine h login me password hunter2\n", []string{"hunter2"}},
		{"pgpass", "db.local:5432:life:me:hunter2\n", []string{"hunter2"}},
		{"sql", "CREATE USER a WITH PASSWORD 'hunter2';", []string{"hunter2"}},
		{"private key", pem, []string{"MIIabc\ndef"}},
		{"private key cut short", "-----BEGIN PRIVATE KEY-----\nMIIabc\n", []string{"MIIabc"}},
		{"header", "Authorization: Bearer abcdefghijkl.mnop", []string{"Bearer abcdefghijkl.mnop"}},
		{"header in json", `{"Authorization": "Bearer abc"}`, []string{"abc"}},
		{"known tokens", "a AKIAABCDEFGHIJKLMNOP b ghp_" + strings.Repeat("a", 36) + " c hvs." + strings.Repeat("b", 24),
			[]string{"AKIAABCDEFGHIJKLMNOP", "ghp_" + strings.Repeat("a", 36), "hvs." + strings.Repeat("b", 24)}},
		{"markdown", "- **Password:** hunter2\n- `token`: `t1`\n", []string{"hunter2", "t1"}},
		{"csv", "name,url,password\nA,https://a,hunter2\nB,https://b,\"p,\"\"q\"\n", []string{"hunter2", `p,""q`}},

		{"references", "PASSWORD=${DB_PASSWORD}\nTOKEN=$TOKEN\npassword: {{ vault.pw }}\nsecret: <your secret>\n", nil},
		{"a default in a reference", "PASSWORD=${X:-hunter2}\n", []string{"${X:-hunter2}"}},
		{"about a secret", "max_tokens: 4096\ntoken_type: x\npassword_file: /run/a\nsecret_name: s\ntokenLimit = 3\n", nil},
		{"empty and boolean", "password: \"\"\nuse_token: true\nsecret:\nother: x\n", nil},
		{"plain text", "Water the bonsai when dry. Compass: north. The key: B flat.\n", nil},
		{"code", "func passTheBall() { x := 1 }\nbypass: on\n", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, s := range Find(c.in) {
				got = append(got, c.in[s.Start:s.End])
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("found %q, want %q", got, c.want)
			}
		})
	}
}

func TestMask(t *testing.T) {
	in := `{"user": "life", "password": "hunter2", "url": "pg://a:hunter2@h/x"}`
	m := Mask(in)
	want := `{"user": "life", "password": "⟦secret 1⟧", "url": "pg://a:⟦secret 2⟧@h/x"}`
	if m.Text != want || m.Count != 2 {
		t.Fatalf("masked %d: %s", m.Count, m.Text)
	}
	got, err := m.Unmask(strings.Replace(m.Text, "⟦secret 1⟧", "dummy", 1))
	if err != nil || got != `{"user": "life", "password": "dummy", "url": "pg://a:hunter2@h/x"}` {
		t.Fatalf("unmasked %s, %v", got, err)
	}
	if _, err := m.Unmask("⟦secret 3⟧"); err == nil {
		t.Error("an unknown placeholder passed")
	}
	// A text with a placeholder of its own.
	own := Mask("see ⟦secret 4⟧\npassword: x9\n")
	if own.Text != "see ⟦secret 4⟧\npassword: ⟦secret 5⟧\n" {
		t.Errorf("masked %q", own.Text)
	}
	if got, err := own.Unmask(own.Text); err != nil || got != "see ⟦secret 4⟧\npassword: x9\n" {
		t.Errorf("unmasked %q, %v", got, err)
	}
}

// Unmask undoes Mask, whatever the text.
func TestMaskRoundTrip(t *testing.T) {
	piece := rapid.SampledFrom([]string{"password", "token", ": ", "=", "\"", "'", "\n", "  ", "- ", "{", "}", "[", "]", ",", "\\",
		"a", "é", "http://u:p@h", "-----BEGIN PRIVATE KEY-----", "-----END PRIVATE KEY-----", "|", "<", ">", "\r\n", "⟦secret 1⟧", "kind: Secret", "data:"})
	rapid.Check(t, func(t *rapid.T) {
		in := strings.Join(rapid.SliceOfN(piece, 0, 40).Draw(t, "text"), "")
		m := Mask(in)
		got, err := m.Unmask(m.Text)
		if err != nil || got != in {
			t.Fatalf("%q -> %q -> %q, %v", in, m.Text, got, err)
		}
	})
}

func TestSuspect(t *testing.T) {
	cases := []struct {
		name, text string
		want       []string
	}{
		{"postgres.json", `{"password": "hunter2", "url": "a://b:c@d"}`, []string{KindValue, KindURL}},
		{"a/id_ed25519", "", []string{"its name"}},
		{"deploy.key", pem, []string{KindKey}},
		{".env.example", "PASSWORD=\n", nil},
		{"map.png", "", nil},
		{"notes.txt", "hello", nil},
	}
	for _, c := range cases {
		if got := Suspect(c.name, c.text); !slices.Equal(got, c.want) {
			t.Errorf("Suspect(%s) = %q, want %q", c.name, got, c.want)
		}
	}
}
