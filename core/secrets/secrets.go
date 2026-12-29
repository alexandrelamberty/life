// Package secrets finds values in a text that look like credentials, and
// hides them behind numbered placeholders that can be put back (decision
// 0144). It knows the usual shapes by pattern: it hides too much rather than
// too little, and still misses a secret nothing around it names.
package secrets

import (
	"cmp"
	"encoding/csv"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Kinds of secrets.
const (
	KindValue = "password, token or key"
	KindURL   = "password in a URL"
	KindKey   = "private key"
	KindToken = "access token"
)

// Span is a secret in a text: text[Start:End].
type Span struct {
	Start, End int
	Kind       string
}

const (
	// words name a secret inside a key: DB_PASSWORD, apiKey, client-secret.
	words = `passw(?:or)?d|passwort|passphrase|passcode|pwd|secret|token|credential|bearer|authorization|unseal|jwt|` +
		`(?:api|access|private|secret|signing|encryption|master|root|recovery|account|storage|shared|license|deploy)[_\-. ]?keys?`
	keyChars = `[A-Za-z0-9_.\-]`
	keyName  = `(?:` + keyChars + `*(?:` + words + `)` + keyChars + `*|\b(?:` + keyChars + `*[_.\-])?pass|[A-Za-z0-9]*[a-z](?-i:Pass))`
)

var (
	// keyValue is a key that names a secret, up to its value.
	keyValue = regexp.MustCompile(`(?i)(` + keyName + `)(["'*` + "`" + `\]]*)[ \t]*(:=|=>|=|:)[*` + "`" + `]*[ \t]*`)
	keyOnly  = regexp.MustCompile(`(?i)^` + keyName + `$`)
	// notSecret are keys that hold something about a secret, not the secret.
	notSecret = regexp.MustCompile(`(?i)(?:[_\-.]|\b)(?:count|limit|length|len|size|ttl|expiry|expires|expires_in|expiration|type|types|url|uri|endpoint|path|file|dir|name|policy|enabled|required|min|max|algorithm|alg|key_id)$|(?-i:[a-z](?:Count|Limit|Length|Size|TTL|Ttl|Expiry|Expires|ExpiresIn|Type|Url|URL|Uri|URI|Endpoint|Path|File|Name|Policy|Enabled|Required))$`)
	// lineStart is what may stand before a key that starts its line.
	lineStart = regexp.MustCompile(`(?i)^[ \t]*(?:[-*+>][ \t]+)*(?:export[ \t]+|set[ \t]+|env[ \t]+|\$env:|\$)?["'*` + "`" + `\[]*$`)

	urlUser   = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.\-]*://[^\s/:@"'<>]*:([^\s"'<>]+)@`)
	pemKey    = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`)
	pemEnd    = regexp.MustCompile(`-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`)
	element   = regexp.MustCompile(`(?i)<([\w:.\-]*(?:` + words + `)[\w:.\-]*)(?:\s[^<>]*)?>([^<]+)</`)
	flag      = regexp.MustCompile(`(?i)--?([\w\-]*(?:` + words + `)[\w\-]*)[ \t]+("[^"\n]*"|'[^'\n]*'|[^\s"'\-][^\s]*)`)
	netrc     = regexp.MustCompile(`\b(?:login|machine|account)[ \t]+\S+\s+password[ \t]+(\S+)`)
	sqlString = regexp.MustCompile(`(?i)\b(?:password|identified[ \t]+by)[ \t]+'([^'\n]+)'`)
	pgpass    = regexp.MustCompile(`(?m)^[^:\s#]+:(?:\d+|\*):[^:\s]+:[^:\s]+:(\S+)[ \t]*\r?$`)
	k8sSecret = regexp.MustCompile(`(?m)^[ \t]*kind:[ \t]*["']?Secret["']?[ \t]*\r?$`)
	k8sData   = regexp.MustCompile(`(?m)^[ \t]*(?:data|stringData):[ \t]*\r?$`)
	tokens    = regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b|\bgh[pousr]_[A-Za-z0-9]{30,}|\bgithub_pat_[A-Za-z0-9_]{30,}|\bglpat-[A-Za-z0-9_\-]{20,}|` +
		`\bxox[abeoprs]-[A-Za-z0-9\-]{10,}|\bsk-[A-Za-z0-9_\-]{20,}|\b[sr]k_(?:live|test)_[A-Za-z0-9]{16,}|\bAIza[A-Za-z0-9_\-]{35}|\bnpm_[A-Za-z0-9]{36}|` +
		`\bhv[sbr]\.[A-Za-z0-9_\-]{20,}|\b[sbr]\.[A-Za-z0-9]{24}\b|\bAGE-SECRET-KEY-1[A-Z0-9]{50,}|\beyJ[A-Za-z0-9_\-]{8,}\.eyJ[A-Za-z0-9_\-]{8,}\.[A-Za-z0-9_\-]*`)
	bearer = regexp.MustCompile(`(?i)\b(?:bearer|basic)[ \t]+([A-Za-z0-9._~+/=\-]{12,})`)

	// reference is a value that names where the secret is, not the secret.
	reference = regexp.MustCompile(`^(?:\$\{[A-Za-z0-9_.]+\}|\$[A-Z_][A-Z0-9_]*|\{\{[^{}]*\}\}|<[A-Za-z][A-Za-z0-9_ \-]*>)$`)
	number    = regexp.MustCompile(`^-?[0-9]+(?:\.[0-9]+)?$`)
	blockMark = regexp.MustCompile(`^[|>][+\-0-9]*[ \t]*(?:#.*)?$`)
	yamlKey   = regexp.MustCompile(`^[ \t]*(?:-[ \t]+)?(?:"[^"]*"|'[^']*'|[^\s:#"'][^:]*):(?:[ \t]+|$)`)
	yamlDash  = regexp.MustCompile(`^[ \t]*-[ \t]+`)
)

// Find returns the secrets in text, in order, none overlapping.
func Find(text string) []Span {
	f := &finder{text: text}
	f.pem()
	for _, m := range urlUser.FindAllStringSubmatchIndex(text, -1) {
		f.add(m[2], m[3], KindURL)
	}
	for _, m := range tokens.FindAllStringIndex(text, -1) {
		f.add(m[0], m[1], KindToken)
	}
	for _, m := range bearer.FindAllStringSubmatchIndex(text, -1) {
		f.add(m[2], m[3], KindToken)
	}
	f.keys()
	for _, m := range element.FindAllStringSubmatchIndex(text, -1) {
		if !notSecret.MatchString(text[m[2]:m[3]]) {
			f.trimmed(m[4], m[5])
		}
	}
	for _, m := range flag.FindAllStringSubmatchIndex(text, -1) {
		if !notSecret.MatchString(text[m[2]:m[3]]) {
			f.trimmed(m[4], m[5])
		}
	}
	for _, re := range []*regexp.Regexp{netrc, sqlString, pgpass} {
		for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
			f.trimmed(m[2], m[3])
		}
	}
	if k8sSecret.MatchString(text) {
		for _, m := range k8sData.FindAllStringIndex(text, -1) {
			f.nested(m[0], f.lineEnd(m[0]))
		}
	}
	f.table()
	return f.merged()
}

type finder struct {
	text  string
	spans []Span
}

func (f *finder) add(start, end int, kind string) {
	if start < end && !reference.MatchString(f.text[start:end]) {
		f.spans = append(f.spans, Span{start, end, kind})
	}
}

// trimmed adds a value without the spaces and quotes around it, unless it
// is no secret at all (empty, a boolean).
func (f *finder) trimmed(start, end int) {
	for start < end && strings.IndexByte(" \t\r\n", f.text[start]) >= 0 {
		start++
	}
	for start < end && strings.IndexByte(" \t\r\n", f.text[end-1]) >= 0 {
		end--
	}
	if end-start >= 2 && strings.IndexByte("\"'`", f.text[start]) >= 0 && f.text[end-1] == f.text[start] {
		start, end = start+1, end-1
	}
	switch strings.ToLower(f.text[start:end]) {
	case "", "true", "false", "null", "none", "nil", "~", "yes", "no", "{}", "[]":
		return
	}
	f.add(start, end, KindValue)
}

func (f *finder) lineEnd(i int) int {
	if n := strings.IndexByte(f.text[i:], '\n'); n >= 0 {
		return i + n
	}
	return len(f.text)
}

func (f *finder) lineStart(i int) int { return strings.LastIndexByte(f.text[:i], '\n') + 1 }

// pem hides the body of private keys, to the end of a text cut short.
func (f *finder) pem() {
	for from := 0; ; {
		m := pemKey.FindStringIndex(f.text[from:])
		if m == nil {
			return
		}
		start, end := from+m[1], len(f.text)
		next := end
		if e := pemEnd.FindStringIndex(f.text[start:]); e != nil {
			end, next = start+e[0], start+e[1]
		}
		// The line breaks next to the markers stay. In JSON they are \n.
		for start < end && (f.text[start] == '\n' || f.text[start] == '\r') {
			start++
		}
		for end > start && (f.text[end-1] == '\n' || f.text[end-1] == '\r') {
			end--
		}
		f.add(start, end, KindKey)
		from = next
	}
}

// keys hides the values of keys that name a secret, as JSON, YAML, TOML,
// .env, INI, connection strings and plain text write them.
func (f *finder) keys() {
	for from := 0; from < len(f.text); {
		m := keyValue.FindStringSubmatchIndex(f.text[from:])
		if m == nil {
			return
		}
		for i := range m {
			m[i] += from
		}
		key, sep, start := f.text[m[2]:m[3]], f.text[m[6]:m[7]], m[1]
		// Go on inside the value: it may hold another key (a=b;password=c).
		from = m[1]
		if notSecret.MatchString(key) {
			continue
		}
		if sep == ":" && strings.HasPrefix(f.text[m[7]:], "//") {
			continue // token://host
		}
		if quote := f.text[m[4]:m[5]]; strings.ContainsAny(quote, `"'`) && strings.TrimSpace(f.text[start:f.lineEnd(start)]) == "" {
			for start < len(f.text) && strings.IndexByte(" \t\r\n", f.text[start]) >= 0 { // JSON: on the next line
				start++
			}
		}
		f.value(m[0], start, key, sep)
	}
}

// value hides the value at start of the key at keyAt.
func (f *finder) value(keyAt, start int, key, sep string) {
	t := f.text
	eol := f.lineEnd(start)
	rest := t[start:eol]
	for _, q := range []string{`"""`, `'''`} {
		if strings.HasPrefix(rest, q) {
			if n := strings.Index(t[start+3:], q); n >= 0 {
				f.add(start+3, start+3+n, KindValue)
				return
			}
		}
	}
	if start < len(t) && (t[start] == '"' || t[start] == '\'' || t[start] == '`') {
		if end := closing(t, start, eol); end > 0 {
			f.quoted(start+1, end, strings.HasPrefix(strings.ToLower(key), "authorization"))
			return
		}
	}
	line := lineStart.MatchString(t[f.lineStart(keyAt):keyAt])
	trim := strings.TrimSpace(rest)
	if trim != "" && (trim[0] == '{' || trim[0] == '[') && !strings.HasPrefix(trim, "{{") {
		f.brackets(start + strings.Index(rest, trim))
		return
	}
	if sep == ":" && line && (trim == "" || strings.HasPrefix(trim, "#") || blockMark.MatchString(trim)) {
		if blockMark.MatchString(trim) {
			f.block(f.lineStart(keyAt), eol)
		} else {
			f.nested(f.lineStart(keyAt), eol)
		}
		return
	}
	if number.MatchString(strings.TrimRight(trim, ",;")) && strings.HasSuffix(strings.ToLower(key), "tokens") {
		return // max_tokens: 4096
	}
	end := eol
	if !line {
		if n := strings.IndexAny(rest, " \t&;,\"'`<>)}]|"); n >= 0 {
			end = start + n
		}
		// "the token: a word" in a sentence hides the word, no more.
	} else if n := strings.IndexAny(rest, "|"); n >= 0 && strings.HasPrefix(strings.TrimSpace(t[f.lineStart(keyAt):keyAt]), "|") {
		end = start + n // a Markdown table
	}
	f.trimmed(start, end)
}

// quoted hides a quoted value; "Bearer x" keeps its scheme.
func (f *finder) quoted(start, end int, auth bool) {
	if auth {
		if n := strings.IndexByte(f.text[start:end], ' '); n > 0 {
			start += n + 1
		}
	}
	switch strings.ToLower(f.text[start:end]) {
	case "true", "false", "null", "none":
		return
	}
	f.add(start, end, KindValue)
}

// closing is where the string opened at start ends, before limit; -1 when
// it does not.
func closing(t string, start, limit int) int {
	for i := start + 1; i < limit; i++ {
		switch t[i] {
		case '\\':
			i++
		case t[start]:
			return i
		}
	}
	return -1
}

// brackets hides every value in the list or object that opens at start.
func (f *finder) brackets(start int) {
	t, depth := f.text, 0
	for i := start; i < len(t); i++ {
		switch c := t[i]; {
		case c == '{' || c == '[':
			depth++
		case c == '}' || c == ']':
			if depth--; depth == 0 {
				return
			}
		case c == '"' || c == '\'':
			end := closing(t, i, len(t))
			if end < 0 {
				f.trimmed(i, len(t))
				return
			}
			after := strings.TrimLeft(t[end+1:], " \t\r\n")
			if !strings.HasPrefix(after, ":") { // not a key
				f.trimmed(i, end+1)
			}
			i = end
		case strings.IndexByte(" \t\r\n,:=", c) < 0:
			end := i
			for end < len(t) && strings.IndexByte(",:}]\r\n", t[end]) < 0 {
				end++
			}
			if end >= len(t) || t[end] != ':' {
				f.trimmed(i, end)
			}
			i = end - 1
		}
	}
}

// under calls fn for the lines after eol that belong to the YAML key whose
// line starts at keyLine: indented deeper, or list items at its level.
func (f *finder) under(keyLine, eol int, fn func(start, end int)) {
	depth := indent(f.text[keyLine:])
	for eol < len(f.text) {
		start := eol + 1
		eol = f.lineEnd(start)
		line := f.text[start:eol]
		if strings.TrimSpace(line) == "" {
			continue
		}
		if d := indent(line); d < depth || (d == depth && !yamlDash.MatchString(line)) {
			return
		}
		fn(start, eol)
	}
}

func indent(s string) int { return len(s) - len(strings.TrimLeft(s, " \t")) }

// block hides a YAML block scalar (key: |), all its lines as one value.
func (f *finder) block(keyLine, eol int) {
	first, last := -1, -1
	f.under(keyLine, eol, func(start, end int) {
		if first < 0 {
			first = start + indent(f.text[start:end])
		}
		last = end
	})
	if first >= 0 {
		f.trimmed(first, last)
	}
}

// nested hides the values of the keys and list items under a YAML key.
func (f *finder) nested(keyLine, eol int) {
	f.under(keyLine, eol, func(start, end int) {
		line := f.text[start:end]
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			return
		}
		if m := yamlKey.FindString(line); m != "" {
			start += len(m)
		} else if m := yamlDash.FindString(line); m != "" {
			start += len(m)
		}
		if v := strings.TrimSpace(f.text[start:end]); !blockMark.MatchString(v) {
			f.trimmed(start, end)
		}
	})
}

// table hides the columns of a CSV file whose header names a secret (a
// password manager's export).
func (f *finder) table() {
	eol := f.lineEnd(0)
	header := strings.TrimPrefix(strings.TrimRight(f.text[:eol], "\r"), "\ufeff")
	if eol == len(f.text) {
		return
	}
	for _, sep := range []rune{',', ';', '\t'} {
		r := csv.NewReader(strings.NewReader(header))
		r.Comma = sep
		cols, err := r.Read()
		if err != nil || len(cols) < 2 {
			continue
		}
		secret := map[int]bool{}
		for i, c := range cols {
			if c = strings.TrimSpace(c); keyOnly.MatchString(c) && !notSecret.MatchString(c) || strings.EqualFold(c, "totp") || strings.EqualFold(c, "otpauth") {
				secret[i] = true
			}
		}
		if len(secret) == 0 {
			continue
		}
		f.columns(eol+1, byte(sep), secret)
		return
	}
}

// columns hides the fields of the columns in secret, from the line at i on.
func (f *finder) columns(i int, sep byte, secret map[int]bool) {
	t := f.text
	for col := 0; i < len(t); {
		start := i
		if t[i] == '"' { // to the closing quote; "" is a quote inside
			for i++; i < len(t); i++ {
				if t[i] == '"' {
					if i+1 < len(t) && t[i+1] == '"' {
						i++
						continue
					}
					break
				}
			}
		}
		for i < len(t) && t[i] != sep && t[i] != '\n' {
			i++
		}
		if secret[col] {
			f.trimmed(start, i)
		}
		col++
		if i < len(t) {
			if t[i] == '\n' {
				col = 0
			}
			i++
		}
	}
}

// merged sorts the spans and joins those that overlap.
func (f *finder) merged() []Span {
	slices.SortFunc(f.spans, func(a, b Span) int { return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(b.End, a.End)) })
	var out []Span
	for _, s := range f.spans {
		if n := len(out); n > 0 && s.Start < out[n-1].End {
			out[n-1].End = max(out[n-1].End, s.End)
			continue
		}
		out = append(out, s)
	}
	return out
}

var placeholder = regexp.MustCompile(`⟦secret (\d+)⟧`)

// HasPlaceholder reports whether text holds a placeholder.
func HasPlaceholder(text string) bool { return placeholder.MatchString(text) }

// Masked is a text with its secrets hidden: ⟦secret 1⟧, ⟦secret 2⟧, … in
// order. The same text always gets the same placeholders.
type Masked struct {
	Text   string
	Count  int
	first  int // number of the first placeholder
	values []string
}

// Mask hides the secrets of text.
func Mask(text string) Masked {
	m := Masked{first: 1}
	// A text that holds a placeholder of its own keeps it: count on from it.
	for _, p := range placeholder.FindAllStringSubmatch(text, -1) {
		if n, err := strconv.Atoi(p[1]); err == nil && n < 1<<30 {
			m.first = max(m.first, n+1)
		}
	}
	var b strings.Builder
	at := 0
	for _, s := range Find(text) {
		b.WriteString(text[at:s.Start])
		fmt.Fprintf(&b, "⟦secret %d⟧", m.first+len(m.values))
		m.values = append(m.values, text[s.Start:s.End])
		at = s.End
	}
	b.WriteString(text[at:])
	m.Text, m.Count = b.String(), len(m.values)
	return m
}

// Unmask puts the secrets back into text, a changed copy of m.Text. A
// placeholder m does not have is an error.
func (m Masked) Unmask(text string) (string, error) {
	var bad string
	out := placeholder.ReplaceAllStringFunc(text, func(p string) string {
		n, err := strconv.Atoi(placeholder.FindStringSubmatch(p)[1])
		switch {
		case err == nil && n >= m.first && n < m.first+len(m.values):
			return m.values[n-m.first]
		case err == nil && n < m.first && strings.Contains(m.Text, p):
			return p // the text's own
		}
		bad = p
		return p
	})
	if bad != "" {
		return "", fmt.Errorf("%s stands for no hidden value of this file", bad)
	}
	return out, nil
}

// credentialFile are names of files that hold credentials.
var credentialFile = regexp.MustCompile(`(?i)^(?:\.env(?:\..+)?|.+\.env|\.netrc|_netrc|\.pgpass|\.htpasswd|\.npmrc|\.pypirc|\.git-credentials|` +
	`id_(?:rsa|dsa|ecdsa|ed25519)|.+\.(?:pem|key|p12|pfx|jks|keystore|kdbx|ppk|ovpn)|credentials(?:\..+)?|secrets?(?:\..+)?|kubeconfig)$`)

// Suspect says why the file called name, with that text ("" when it is not
// text), may hold credentials; nil when nothing points to it. It never
// returns a value.
func Suspect(name, text string) []string {
	var why []string
	for _, s := range Find(text) {
		if !slices.Contains(why, s.Kind) {
			why = append(why, s.Kind)
		}
	}
	base := path.Base(name)
	example := regexp.MustCompile(`(?i)\.(?:example|sample|template|dist)$`).MatchString(base)
	if len(why) == 0 && !example && credentialFile.MatchString(base) {
		why = append(why, "its name")
	}
	return why
}
