package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const tokensSample = `{"dia": "2026-11-12", "mensagens": 576, "entrada": 1188, "saida": 368487,
"cache_leitura": 153831367, "cache_escrita": 4117001, "total": 158318043}`

var tokensDay = time.Date(2026, 11, 12, 15, 0, 0, 0, time.Local)

func TestParseTokensReadsToday(t *testing.T) {
	tk, ok, err := ParseTokens([]byte(tokensSample), tokensDay)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	want := Tokens{Total: 158318043, Output: 368487, Fresh: 1188 + 4117001, Messages: 576}
	if tk != want {
		t.Errorf("tokens = %+v, want %+v", tk, want)
	}
}

func TestParseTokensIgnoresAnotherDay(t *testing.T) {
	_, ok, err := ParseTokens([]byte(tokensSample), tokensDay.AddDate(0, 0, 1))
	if ok || err != nil {
		t.Errorf("ok=%v err=%v", ok, err)
	}
}

func TestParseTokensRejectsGarbageAndMissingTotal(t *testing.T) {
	if _, _, err := ParseTokens([]byte("{"), tokensDay); err == nil {
		t.Error("broken JSON must fail")
	}
	if _, ok, _ := ParseTokens([]byte(`{"dia":"2026-11-12"}`), tokensDay); ok {
		t.Error("no total must not count")
	}
}

func TestLoadTokens(t *testing.T) {
	dir := t.TempDir()
	if _, ok, err := LoadTokens(filepath.Join(dir, "nada.json"), tokensDay); ok || err != nil {
		t.Errorf("missing: ok=%v err=%v", ok, err)
	}
	path := filepath.Join(dir, "t.json")
	if err := os.WriteFile(path, []byte(tokensSample), 0o600); err != nil {
		t.Fatal(err)
	}
	if tk, ok, err := LoadTokens(path, tokensDay); !ok || err != nil || tk.Total != 158318043 {
		t.Errorf("ok=%v err=%v tk=%+v", ok, err, tk)
	}
	t.Setenv(EnvTokensFile, path)
	if TokensPath() != path {
		t.Errorf("TokensPath() = %q", TokensPath())
	}
}

func TestCompact(t *testing.T) {
	cases := map[int64]string{
		158318043:  "158M",
		4117001:    "4,1M",
		532181:     "532k",
		1188:       "1,2k",
		42:         "42",
		2500000000: "2,5B",
	}
	for n, want := range cases {
		if got := Compact(n); got != want {
			t.Errorf("Compact(%d) = %q, want %q", n, got, want)
		}
	}
}
