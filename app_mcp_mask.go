package main

// What an agent reads of a request goes without its passwords, cookies and
// keys: they are worth nothing to it for finding out what went wrong, and
// what it reads goes to the service that runs it. This goes by names and by
// how keys look, so it is a help and no promise: a secret under a plain name
// gets through.

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/oboo/moho/process"
)

// maskDetail takes the secrets out of d.
func maskDetail(d *process.Detail) {
	d.URL, d.Sent, d.Error = maskText(d.URL), maskText(d.Sent), maskText(d.Error)
	d.ReqHeader, d.RespHeader = maskHeader(d.ReqHeader), maskHeader(d.RespHeader)
	for _, b := range []*[]byte{&d.Req, &d.Resp} {
		if len(*b) > 0 {
			*b = []byte(maskText(string(*b)))
		}
	}
}

// maskHeader is h with the secrets of its values hidden. A cookie keeps its
// name, and a login its kind.
func maskHeader(h http.Header) http.Header {
	if h == nil {
		return nil
	}
	out := make(http.Header, len(h))
	for name, values := range h {
		for _, v := range values {
			switch lower := strings.ToLower(name); {
			case lower == "cookie":
				pairs := strings.Split(v, ";")
				for i := range pairs {
					pairs[i] = maskCookie(pairs[i])
				}
				v = strings.Join(pairs, ";")
			case lower == "set-cookie":
				pair, rest, more := strings.Cut(v, ";")
				v = maskCookie(pair)
				if more {
					v += ";" + rest
				}
			case lower == "authorization" || lower == "proxy-authorization":
				kind, _, ok := strings.Cut(v, " ")
				if v = hiddenSecret; ok {
					v = kind + " " + hiddenSecret
				}
			case secretName(name) != nameOpen && v != "":
				v = hiddenSecret
			default:
				v = maskText(v)
			}
			out[name] = append(out[name], v)
		}
	}
	return out
}

func maskCookie(pair string) string {
	name, value, ok := strings.Cut(pair, "=")
	switch {
	case !ok && strings.TrimSpace(pair) != "": // a value without a name
		return hiddenSecret
	case value == "":
		return pair
	}
	return name + "=" + hiddenSecret
}

// What a name says of its value.
const (
	nameOpen   = iota // nothing to hide
	nameTokens        // tokens: secrets when they are text, a count as a number
	nameSecret
)

var (
	secretWords = wordSet("password passwd passwords pwd passcode passphrase pass secret secrets token auth authorization credential credentials signature sig session sid jwt cookie cookies otp pin csrf xsrf apikey")
	// keyOwners make a secret of the word key after them.
	keyOwners = wordSet("api access private secret auth subscription functions encryption signing account shared master admin service client license")
	// plainEnds are of names about a secret, not of one: token_type.
	plainEnds = wordSet("type count counts limit limits url uri endpoint method methods expires expiry expiration at in length size budget usage details enabled required policy strength")
	// run together, without a sign of where a word ends
	secretRuns = []string{"password", "passwd", "apikey", "accesskey", "privatekey", "secretkey", "clientsecret", "accesstoken", "authtoken", "refreshtoken", "idtoken", "sessionid", "sessiontoken", "sessid", "credential"}
)

func wordSet(s string) map[string]bool {
	set := map[string]bool{}
	for _, w := range strings.Fields(s) {
		set[w] = true
	}
	return set
}

// secretName says whether name, of a header, a parameter or a field, is one
// that secrets go by.
func secretName(name string) int {
	if len(name) > 200 { // no name
		return nameOpen
	}
	words := nameWords(name)
	if len(words) == 0 || plainEnds[words[len(words)-1]] {
		return nameOpen
	}
	found := nameOpen
	for i, w := range words {
		switch {
		case secretWords[w], w == "key" && i > 0 && keyOwners[words[i-1]]:
			return nameSecret
		case w == "tokens":
			found = nameTokens
		}
	}
	if found == nameOpen {
		run := strings.Join(words, "")
		for _, s := range secretRuns {
			if strings.Contains(run, s) {
				return nameSecret
			}
		}
	}
	return found
}

// nameWords are the words of name, small: of access_token, X-Access-Token
// and accessToken the same two.
func nameWords(name string) []string {
	rs := []rune(name)
	var words []string
	start := 0
	end := func(i int) {
		if i > start {
			words = append(words, strings.ToLower(string(rs[start:i])))
		}
		start = i
	}
	for i, r := range rs {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			end(i)
			start = i + 1
		case i > start && unicode.IsUpper(r) && (!unicode.IsUpper(rs[i-1]) || i+1 < len(rs) && unicode.IsLower(rs[i+1])):
			end(i)
		}
	}
	end(len(rs))
	return words
}

var (
	// maskField is a JSON field's name, up to its value.
	maskField = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"\s*:\s*`)
	// maskPair is a parameter of an address or a form, or an attribute.
	maskPair = regexp.MustCompile(`([\w.\-\[\]%]+)=(["']?)([^&\s"'<>;]+)`)
	// maskPart is a part of a multipart form, up to its value's first line.
	maskPart = regexp.MustCompile(`(name="([^"\r\n]*)"[^\r\n]*(?:\r?\n[^\r\n]+)*\r?\n\r?\n)([^\r\n]+)`)
	maskAuth = regexp.MustCompile(`(?i)\b(bearer|basic)(\s+|%20|\+)([\w.~+/\-]{8,}=*)`)
	// maskKeys are keys by how they look.
	maskKeys = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(?:-----END [A-Z ]*PRIVATE KEY-----|$)` +
		`|\beyJ[\w\-]{5,}\.[\w\-]+(?:\.[\w\-]*)*` + // a JWT
		`|\b(?:sk|pk|rk)[-_][\w\-]{16,}` +
		`|\bgh[opusr]_\w{20,}|\bgithub_pat_\w{20,}|\bglpat-[\w\-]{16,}` +
		`|\bxox[a-z]-[\w\-]{10,}|\b(?:AKIA|ASIA)[0-9A-Z]{16}\b|\bAIza[\w\-]{30,}` +
		`|\bnpm_\w{30,}|\bhf_\w{20,}|\bya29\.[\w\-]{20,}|\b[0-9]{6,}:[\w\-]{30,}`)
)

// maskText is s, an address, a body or any text, with its secrets hidden.
// It needs no whole JSON: a stream's or a cut one's is read as far as it goes.
func maskText(s string) string { return maskDeep(s, 0) }

func maskDeep(s string, depth int) string {
	if s == "" {
		return s
	}
	s = maskFields(s, depth)
	s = maskKeys.ReplaceAllString(s, hiddenSecret)
	s = linkLogin.ReplaceAllString(s, "://"+hiddenSecret+"@")
	s = replaceParts(maskPart, s, func(g []string) string {
		if secretName(g[2]) == nameOpen {
			return g[0]
		}
		return g[1] + hiddenSecret
	})
	s = replaceParts(maskAuth, s, func(g []string) string {
		if !strings.ContainsAny(g[3], "0123456789=") { // "basic information"
			return g[0]
		}
		return g[1] + g[2] + hiddenSecret
	})
	return replaceParts(maskPair, s, func(g []string) string {
		name := g[1]
		if plain, err := url.QueryUnescape(name); err == nil {
			name = plain
		}
		// A login's code and a key go by these names in an address or a form.
		if kind := secretName(name); kind == nameOpen && name != "code" && name != "key" || kind == nameTokens && number(g[3]) {
			return g[0]
		}
		return g[1] + "=" + g[2] + hiddenSecret
	})
}

// replaceParts is s with each match of re as fn has it of its groups.
func replaceParts(re *regexp.Regexp, s string, fn func([]string) string) string {
	var b strings.Builder
	at := 0
	for _, m := range re.FindAllStringSubmatchIndex(s, -1) {
		g := make([]string, len(m)/2)
		for i := range g {
			if m[2*i] >= 0 {
				g[i] = s[m[2*i]:m[2*i+1]]
			}
		}
		b.WriteString(s[at:m[0]])
		b.WriteString(fn(g))
		at = m[1]
	}
	if at == 0 {
		return s
	}
	b.WriteString(s[at:])
	return b.String()
}

func number(s string) bool { return s != "" && strings.Trim(s, "0123456789.-+eE") == "" }

// maskFields hides the values of s's JSON fields that secrets go by, and
// those in JSON that is a field's text.
func maskFields(s string, depth int) string {
	var b strings.Builder
	for {
		m := maskField.FindStringSubmatchIndex(s)
		if m == nil || m[1] == len(s) {
			b.WriteString(s)
			return b.String()
		}
		kind := secretName(s[m[2]:m[3]])
		b.WriteString(s[:m[1]])
		s = s[m[1]:]
		switch c := s[0]; {
		case c == '"':
			n := quoted(s)
			switch {
			case kind != nameOpen && n > 2:
				b.WriteString(`"` + hiddenSecret + `"`)
			case depth < 3 && strings.Contains(s[:n], `\"`):
				b.WriteString(maskQuoted(s[:n], depth+1))
			default:
				b.WriteString(s[:n])
			}
			s = s[n:]
		case kind != nameOpen && (c == '{' || c == '['):
			n := maskInside(&b, s)
			s = s[n:]
		case kind == nameSecret && (c == '-' || c >= '0' && c <= '9'):
			b.WriteString(`"` + hiddenSecret + `"`)
			s = strings.TrimLeft(s, "0123456789.-+eE")
		}
	}
}

// quoted is the length of the string s starts with, its quotes included, or
// all of s when it has no end.
func quoted(s string) int {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(s)
}

// maskQuoted is the JSON string q, which may lack its end, with the secrets
// of the JSON in it hidden.
func maskQuoted(q string, depth int) string {
	var text string
	if json.Unmarshal([]byte(q), &text) != nil {
		// Cut short: as it is written, without the slashes of its quotes.
		return maskDeep(strings.ReplaceAll(q, `\"`, `"`), depth)
	}
	masked := maskDeep(text, depth)
	if masked == text {
		return q
	}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if enc.Encode(masked) != nil {
		return `"` + hiddenSecret + `"`
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// maskInside writes the object or list s starts with, every text in it
// hidden but the fields' names, and returns its length.
func maskInside(b *strings.Builder, s string) int {
	deep := 0
	for i := 0; i < len(s); {
		switch s[i] {
		case '"':
			n := quoted(s[i:])
			if rest := strings.TrimLeft(s[i+n:min(i+n+8, len(s))], " \t\r\n"); strings.HasPrefix(rest, ":") {
				b.WriteString(s[i : i+n])
			} else {
				b.WriteString(`"` + hiddenSecret + `"`)
			}
			i += n
			continue
		case '{', '[':
			deep++
		case '}', ']':
			deep--
		}
		b.WriteByte(s[i])
		if i++; deep == 0 {
			return i
		}
	}
	return len(s)
}
