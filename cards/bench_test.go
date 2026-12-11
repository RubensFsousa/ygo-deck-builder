package cards

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"ygo-deck-maker/deck"
)

const arquivoCompleto = "testdata/catalogo-completo.json.gz"

// carregarCompleto lê o catálogo real comprimido; sem o arquivo, pula.
func carregarCompleto(tb testing.TB) *Catalogo {
	tb.Helper()
	f, err := os.Open(arquivoCompleto)
	if errors.Is(err, os.ErrNotExist) {
		tb.Skip("sem " + arquivoCompleto)
	}
	if err != nil {
		tb.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		tb.Fatal(err)
	}
	defer zr.Close()
	var a arquivoCatalogo
	if err := json.NewDecoder(zr).Decode(&a); err != nil {
		tb.Fatal(err)
	}
	cat, _ := NovoCatalogo(a.Versao, a.Cartas)
	return cat
}

var consultasSugerir = []string{"dark mag", "gravekeeper", "dark magican"}

// entradas60 monta 60 entradas: 50 exatas e 10 com erro de digitação.
func entradas60(cat *Catalogo) []deck.Entrada {
	cs := cat.Cartas()
	var es []deck.Entrada
	for i := 0; i < 50; i++ {
		es = append(es, deck.Entrada{Linha: i + 1, Qtd: 1, Nome: cs[(i*97)%len(cs)].Nome})
	}
	for i := 0; i < 10; i++ {
		n := []rune(cs[(i*389+11)%len(cs)].Nome)
		if len(n) > 4 {
			n = append(n[:2], n[3:]...) // apaga uma letra
		}
		es = append(es, deck.Entrada{Linha: 51 + i, Qtd: 1, Nome: string(n) + "x"})
	}
	return es
}

func BenchmarkSugerir(b *testing.B) {
	cat := carregarCompleto(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, q := range consultasSugerir {
			cat.Sugerir(q, TCG, 8)
		}
	}
}

func BenchmarkConferir60(b *testing.B) {
	cat := carregarCompleto(b)
	es := entradas60(cat)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cat.Conferir(es, TCG)
	}
}

func TestDesempenho(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	cat := carregarCompleto(t)
	es := entradas60(cat)

	const n = 20
	ini := time.Now()
	for i := 0; i < n; i++ {
		for _, q := range consultasSugerir {
			cat.Sugerir(q, TCG, 8)
		}
	}
	sug := time.Since(ini) / (n * time.Duration(len(consultasSugerir)))

	ini = time.Now()
	for i := 0; i < n; i++ {
		cat.Conferir(es, TCG)
	}
	conf := time.Since(ini) / n

	// Catálogo bilíngue: ~80% das cartas com nome em português sintético.
	cs := cat.Cartas()
	for i := range cs {
		if i%5 != 0 {
			r := []rune(cs[i].Nome)
			for a, b := 0, len(r)-1; a < b; a, b = a+1, b-1 {
				r[a], r[b] = r[b], r[a]
			}
			cs[i].NomePT = "Carta " + string(r)
		}
	}
	bi, _ := NovoCatalogo(cat.Versao(), cs)
	ini = time.Now()
	for i := 0; i < n; i++ {
		for _, q := range consultasSugerir {
			bi.Sugerir(q, TCG, 8)
		}
	}
	sugBi := time.Since(ini) / (n * time.Duration(len(consultasSugerir)))

	fmt.Printf("Sugerir: %v por consulta (bilíngue: %v); Conferir(60): %v\n", sug, sugBi, conf)
	if sugBi > 10*time.Millisecond {
		t.Errorf("Sugerir bilíngue média %v, meta 10 ms", sugBi)
	}
	if sug > 10*time.Millisecond {
		t.Errorf("Sugerir média %v, meta 10 ms", sug)
	}
	if conf > 200*time.Millisecond {
		t.Errorf("Conferir(60) média %v, meta 200 ms", conf)
	}
}
