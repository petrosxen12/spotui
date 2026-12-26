// Package safetext neutralizes untrusted text before it reaches a terminal. Playlist and
// display names are chosen by arbitrary Spotify users, so a raw escape sequence in one
// could otherwise restyle, spoof, or reprogram the terminal of anyone who sees it.
package safetext

import (
	"reflect"
	"strings"
	"unicode"
)

// Clean drops control characters and bidirectional overrides. Other format characters
// (such as the zero-width joiner used by emoji) are kept.
func Clean(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) {
			return -1
		}
		return r
	}, value)
}

// CleanStrings applies Clean to every settable string reachable from the pointer target,
// through structs, slices, and nested pointers.
func CleanStrings(target any) {
	cleanValue(reflect.ValueOf(target))
}

func cleanValue(value reflect.Value) {
	switch value.Kind() {
	case reflect.Pointer:
		if !value.IsNil() {
			cleanValue(value.Elem())
		}
	case reflect.Struct:
		for i := range value.NumField() {
			cleanValue(value.Field(i))
		}
	case reflect.Slice, reflect.Array:
		for i := range value.Len() {
			cleanValue(value.Index(i))
		}
	case reflect.String:
		if value.CanSet() {
			value.SetString(Clean(value.String()))
		}
	}
}
