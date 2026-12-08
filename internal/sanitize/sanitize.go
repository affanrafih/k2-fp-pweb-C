// Package sanitize membersihkan input teks dari pengguna sebelum disimpan.
package sanitize

import (
	"regexp"
	"strings"
	"unicode"
)

var htmlTag = regexp.MustCompile(`<[^>]*>?`)

// Text menghapus tag HTML dan karakter kontrol, merapikan spasi, lalu trim.
// Dipakai untuk field teks bebas seperti nama dan alamat.
func Text(s string) string {
	s = htmlTag.ReplaceAllString(s, "")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// EscapeLike meng-escape karakter wildcard agar aman dipakai di pola LIKE.
func EscapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}
