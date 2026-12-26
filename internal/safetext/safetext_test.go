package safetext

import "testing"

func TestCleanRemovesTerminalControls(t *testing.T) {
	for input, want := range map[string]string{
		"\x1b]0;pwned\x07Mix": "]0;pwnedMix",
		"\x1b[31mred":         "[31mred",
		"a\u009b2Jb\nc\r":     "a2Jbc",
		"evil\u202egpj":       "evilgpj",
		"Beyoncé 👩‍🎤 東京":      "Beyoncé 👩‍🎤 東京",
	} {
		if got := Clean(input); got != want {
			t.Errorf("Clean(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestCleanStringsWalksNestedValues(t *testing.T) {
	type artist struct{ Name string }
	value := struct {
		Title   string
		Artists []artist
		Next    *artist
	}{"a\x1b", []artist{{"b\x1b"}}, &artist{"c\x1b"}}

	CleanStrings(&value)

	if value.Title != "a" || value.Artists[0].Name != "b" || value.Next.Name != "c" {
		t.Fatalf("CleanStrings left control characters: %+v", value)
	}
}
