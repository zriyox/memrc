package text

import (
	"slices"
	"strings"
	"testing"
)

func TestTokens(t *testing.T) {
	for in, want := range map[string][]string{
		"测试库":           {"测试", "试库"},
		"库":             {"库"},
		"use my_app_db": {"use", "myappdb", "my", "app", "db"},
		"改用 C 库":        {"改用", "c", "库"},
		"Größe naïve":   {"größe", "naïve"},
		"проверка":      {"проверка"},
		"用pnpm装":        {"用", "pnpm", "装"},
		"_":             nil,
		"":              nil,
		"\"*-😀":         nil,
	} {
		if got := Tokens(in); !slices.Equal(got, want) {
			t.Errorf("Tokens(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHasKey(t *testing.T) {
	fake := "sk-" + strings.Repeat("a1", 12)
	if !HasKey("the key is " + fake) {
		t.Error("missed a key")
	}
	for _, fine := range []string{
		"commit cec658b1f0aa3be5d0c7f7a8c1e9d2b3a4f5e6d7",
		"sha256:" + strings.Repeat("ab12", 16),
		"risk" + "-based-and-a-whole-lot-more-words",
	} {
		if HasKey(fine) {
			t.Errorf("%q isn't a key", fine)
		}
	}
	dashes := strings.Repeat("-", 5)
	begin, end := dashes+"BEGIN RSA PRIVATE KEY"+dashes, dashes+"END RSA PRIVATE KEY"+dashes
	for in, want := range map[string]string{
		"x " + fake + " y":                       "x *** y",
		"x\n" + begin + "\nMIIE\n" + end + "\ny": "x\n***\ny",
		"x\n" + begin + "\nMIIE\ncut off":        "x\n***",
	} {
		if got := HideKeys(in); got != want {
			t.Errorf("HideKeys(%q) = %q, want %q", in, got, want)
		}
	}
}
