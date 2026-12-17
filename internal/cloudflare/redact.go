package cloudflare

import (
	"bytes"
	"cmp"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// redact keeps the connector's existing replacements for vendor responses,
// including encoded token forms and credential text in JSON keys.
func redact(value any, credentials ...[]byte) any {
	seen := make(map[string]struct{})
	for _, credential := range credentials {
		if len(credential) == 0 {
			continue
		}
		for _, form := range credentialForms(credential) {
			seen[form] = struct{}{}
			seen[strings.ReplaceAll(form, "/", "\\/")] = struct{}{}
		}
	}
	forms := make([]string, 0, len(seen))
	for form := range seen {
		forms = append(forms, form)
	}
	slices.SortFunc(forms, func(a, b string) int {
		if order := cmp.Compare(len(b), len(a)); order != 0 {
			return order
		}
		return cmp.Compare(a, b)
	})
	if len(forms) == 0 {
		return value
	}
	pairs := make([]string, 0, 2*len(forms))
	for _, form := range forms {
		pairs = append(pairs, form, "[已隐藏]")
	}
	replace := strings.NewReplacer(pairs...)
	var walk func(any) any
	walk = func(value any) any {
		switch v := value.(type) {
		case string:
			return replace.Replace(v)
		case []any:
			for i, item := range v {
				v[i] = walk(item)
			}
			return v
		case map[string]any:
			out := make(map[string]any, len(v))
			for key, item := range v {
				out[replace.Replace(key)] = walk(item)
			}
			return out
		case json.Number:
			if clean := replace.Replace(string(v)); clean != string(v) {
				return clean
			}
		}
		return value
	}
	return walk(value)
}

func credentialForms(value []byte) []string {
	raw := string(value)
	forms := []string{raw}
	add := func(form string) {
		if len(form) >= 8 {
			forms = append(forms, form)
		}
	}
	if strings.ContainsAny(raw, "\r\n") {
		add(strings.NewReplacer("\r", "", "\n", "").Replace(raw))
	}
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		add(encoding.EncodeToString(value))
	}
	// Include the complete sextets contained in the token when its
	// bytes occur inside a larger base64-encoded field.
	for offset := 0; offset < 3; offset++ {
		padded := append(make([]byte, offset), value...)
		first, last := (offset*8+5)/6, len(padded)*8/6
		if last > first {
			add(base64.RawStdEncoding.EncodeToString(padded)[first:last])
			add(base64.RawURLEncoding.EncodeToString(padded)[first:last])
		}
		clear(padded)
	}
	add(base32.StdEncoding.EncodeToString(value))
	add(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(value))
	hexadecimal := hex.EncodeToString(value)
	add(hexadecimal)
	add(strings.ToUpper(hexadecimal))

	add(percentEncode(value, "0123456789ABCDEF", false))
	add(percentEncode(value, "0123456789abcdef", false))
	add(percentEncode(value, "0123456789ABCDEF", true))

	plainJSON := jsonEscape(raw, false)
	add(plainJSON)
	add(jsonEscape(raw, true))
	var ascii strings.Builder
	for _, r := range plainJSON {
		if r < 0x80 {
			ascii.WriteRune(r)
		} else {
			for _, word := range utf16.Encode([]rune{r}) {
				const digits = "0123456789abcdef"
				ascii.WriteString("\\u")
				ascii.WriteByte(digits[word>>12])
				ascii.WriteByte(digits[(word>>8)&15])
				ascii.WriteByte(digits[(word>>4)&15])
				ascii.WriteByte(digits[word&15])
			}
		}
	}
	add(ascii.String())

	add(strings.ReplaceAll(raw, "'", "'\\''"))
	add(strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "$", "\\$", "`", "\\`").Replace(raw))
	if utf8.Valid(value) {
		words := utf16.Encode([]rune(raw))
		little, big := make([]byte, 0, 2*len(words)), make([]byte, 0, 2*len(words))
		for _, word := range words {
			little = append(little, byte(word), byte(word>>8))
			big = append(big, byte(word>>8), byte(word))
		}
		add(string(little))
		add(string(big))
		clear(little)
		clear(big)
		clear(words)
	}
	return forms
}

func percentEncode(value []byte, digits string, plusForSpace bool) string {
	var encoded strings.Builder
	for _, b := range value {
		switch {
		case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9', b == '-', b == '.', b == '_', b == '~':
			encoded.WriteByte(b)
		case b == ' ' && plusForSpace:
			encoded.WriteByte('+')
		default:
			encoded.WriteByte('%')
			encoded.WriteByte(digits[b>>4])
			encoded.WriteByte(digits[b&15])
		}
	}
	return encoded.String()
}

func jsonEscape(value string, escapeHTML bool) string {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(escapeHTML)
	_ = encoder.Encode(value)
	quoted := strings.TrimSuffix(buffer.String(), "\n")
	return quoted[1 : len(quoted)-1]
}
