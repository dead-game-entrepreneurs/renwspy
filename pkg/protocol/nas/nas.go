// Package nas is the wire format of Nintendo Wi-Fi Connection's account
// server (NAS) that DS and Wii games call before GameSpy: form values in a
// base64 variant, UTF-16 names and replies as base64 pairs. Described in
// docs/services/nas.md.
package nas

import (
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
)

// Encoding is DWC's base64: '.' and '-' for 62 and 63, '*' for padding.
var Encoding = base64.NewEncoding("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789.-").WithPadding('*')

var rawEncoding = Encoding.WithPadding(base64.NoPadding)

// toDWC maps the other spellings servers have accepted to DWC's alphabet:
// standard base64, '>' and '?', and ' ' for a '+' a form decoder unescaped.
var toDWC = strings.NewReplacer("+", ".", "/", "-", "=", "", ">", ".", "?", "-", " ", ".", "*", "")

// MaxUserID is the largest NWC user ID (43 bits).
const MaxUserID = 1<<43 - 1

// DecodeValue decodes one request value.
func DecodeValue(v string) ([]byte, error) {
	b, err := rawEncoding.DecodeString(toDWC.Replace(v))
	if err != nil {
		return nil, fmt.Errorf("nas: value is not DWC base64: %w", err)
	}
	return b, nil
}

// EncodeValue encodes one reply value.
func EncodeValue(b []byte) string { return Encoding.EncodeToString(b) }

// EncodeReply is a reply body: key=value pairs sorted by key, values
// encoded, joined by '&' and ended with a NUL (DWC reads a C string).
func EncodeReply(fields map[string]string) []byte {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b []byte
	for i, k := range keys {
		if i > 0 {
			b = append(b, '&')
		}
		b = append(b, k...)
		b = append(b, '=')
		b = append(b, EncodeValue([]byte(fields[k]))...)
	}
	return append(b, 0)
}

// DecodeReply parses a reply body, for clients and tests.
func DecodeReply(body []byte) (map[string]string, error) {
	s := strings.TrimRight(string(body), "\x00\r\n")
	out := map[string]string{}
	if s == "" {
		return out, nil
	}
	for _, pair := range strings.Split(s, "&") {
		k, v, ok := strings.Cut(pair, "=")
		if !ok {
			return nil, fmt.Errorf("nas: reply pair %q has no '='", pair)
		}
		b, err := DecodeValue(v)
		if err != nil {
			return nil, err
		}
		out[k] = string(b)
	}
	return out, nil
}

// UTF16 decodes a name field (ingamesn, devname, words): little-endian from
// a DS, big-endian from a Wii. A trailing NUL and an odd byte are dropped.
func UTF16(b []byte, bigEndian bool) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		if bigEndian {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		} else {
			u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
		}
	}
	return strings.TrimRight(string(utf16.Decode(u)), "\x00")
}

// EncodeUTF16 encodes a name field.
func EncodeUTF16(s string, bigEndian bool) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		if bigEndian {
			b = append(b, byte(u>>8), byte(u))
		} else {
			b = append(b, byte(u), byte(u>>8))
		}
	}
	return b
}

// Base32 is the user ID spelling in DWC uniquenicks: digits then a-v, most
// significant first, no padding.
func Base32(n uint64) string {
	const digits = "0123456789abcdefghijklmnopqrstuv"
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 32 {
		b = append(b, digits[n%32])
	}
	slices.Reverse(b)
	return string(b)
}

// DateTime is a reply's datetime: UTC as YYYYMMDDhhmmss.
func DateTime(t time.Time) string { return t.UTC().Format("20060102150405") }
