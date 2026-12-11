package cards

import (
	"strings"
	"testing"
)

func catalogoAmostra(t *testing.T) *Catalogo {
	t.Helper()
	cartas := []Carta{
		{ID: 46986420, Nome: "Dark Magician", LinhaTipo: "Normal Monster", TCG: true, Speed: true, Views: 4702312},
		{ID: 38033121, Nome: "Dark Magician Girl", LinhaTipo: "Effect Monster", TCG: true, Speed: true, Views: 3000000},
		{ID: 89631139, Nome: "Blue-Eyes White Dragon", LinhaTipo: "Normal Monster", TCG: true, Speed: true, Views: 4000000},
		{ID: 24317029, Nome: "Gravekeeper's Spy", LinhaTipo: "Effect Monster", TCG: true, Views: 90000},
		{ID: 16762927, Nome: "Gravekeeper's Commandant", LinhaTipo: "Effect Monster", TCG: true, Views: 50000},
		{ID: 25262697, Nome: "Gravekeeper's Recruiter", LinhaTipo: "Effect Monster", TCG: true, Views: 70000},
		{ID: 44095762, Nome: "Mirror Force", LinhaTipo: "Trap Card", TCG: true, Speed: true, Views: 2000000},
		{ID: 26202165, Nome: "Sangan", LinhaTipo: "Effect Monster", TCG: true, Views: 300000},
		{ID: 55144522, Nome: "Pot of Greed", LinhaTipo: "Spell Card", TCG: true, Views: 1500000},
		{ID: 23771716, Nome: "7 Colored Fish", LinhaTipo: "Normal Monster", TCG: true, Speed: true, Views: 100000},
		{ID: 1861629, Nome: "Decode Talker", LinhaTipo: "Link Monster", TCG: true, Views: 800000},
		{ID: 5318639, Nome: "Mystical Space Typhoon", LinhaTipo: "Spell Card", TCG: true, Speed: true, Views: 1200000},
	}
	cat, dup := NovoCatalogo("v1", cartas)
	if len(dup) != 0 {
		t.Fatalf("dup inesperado: %v", dup)
	}
	return cat
}

func catalogoPT(t *testing.T) *Catalogo {
	t.Helper()
	pt := map[string]string{
		"Dark Magician":      "Mago Negro",
		"Dark Magician Girl": "Pequena Maga Negra",
		"Pot of Greed":       "Pote da Ganância",
		"Mirror Force":       "Força do Espelho",
		"Sangan":             "Sangan",
	}
	cartas := catalogoAmostra(t).Cartas()
	for i := range cartas {
		cartas[i].NomePT = pt[cartas[i].Nome]
	}
	cat, dup := NovoCatalogo("v1", cartas)
	if len(dup) != 0 {
		t.Fatalf("dup inesperado: %v", dup)
	}
	return cat
}

func nomes(cs []Achado) []string {
	r := []string{}
	for _, c := range cs {
		r = append(r, c.Nome)
	}
	return r
}

func igual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestNorm(t *testing.T) {
	casos := map[string]string{
		"Gravekeeper's Spy":       "gravekeepers spy",
		"Blue-Eyes White Dragon":  "blue eyes white dragon",
		"blue eyes  white dragon": "blue eyes white dragon",
		"D/D/D":                   "d d d",
		"Número":                  "numero",
		"  Sangan ":               "sangan",
		"Gravekeeper’s Spy":       "gravekeepers spy",
	}
	for in, want := range casos {
		if got := Norm(in); got != want {
			t.Errorf("Norm(%q) = %q, esperado %q", in, got, want)
		}
	}
}

func TestDistancia(t *testing.T) {
	if d := distancia("mirror forse", "mirror force", 3); d != 1 {
		t.Errorf("distancia = %d, esperado 1", d)
	}
	if d := distancia("abc", "xyz", 1); d != 2 {
		t.Errorf("distancia = %d, esperado 2", d)
	}
}

func TestNovoCatalogoDuplicado(t *testing.T) {
	cat, dup := NovoCatalogo("v", []Carta{
		{ID: 1, Nome: "Blue-Eyes", Views: 10, TCG: true},
		{ID: 2, Nome: "Blue Eyes", Views: 50, TCG: true},
	})
	if cat.Len() != 1 {
		t.Fatalf("Len = %d", cat.Len())
	}
	c, ok := cat.PorNome("blue eyes")
	if !ok || c.ID != 2 {
		t.Errorf("ficou %+v", c)
	}
	if len(dup) != 1 || dup[0] != "Blue-Eyes" {
		t.Errorf("dup = %v", dup)
	}
	if cat.Versao() != "v" {
		t.Errorf("versao = %q", cat.Versao())
	}
}

func TestPorNome(t *testing.T) {
	cat := catalogoAmostra(t)
	if c, ok := cat.PorNome("blue eyes white dragon"); !ok || c.Nome != "Blue-Eyes White Dragon" {
		t.Errorf("Blue-Eyes: %+v %v", c, ok)
	}
	if c, ok := cat.PorNome("GRAVEKEEPERS SPY"); !ok || c.Nome != "Gravekeeper's Spy" {
		t.Errorf("Spy: %+v %v", c, ok)
	}
	if _, ok := cat.PorNome("Carta Inventada"); ok {
		t.Error("não deveria achar")
	}
}

func TestParecidas(t *testing.T) {
	cat := catalogoAmostra(t)
	if r := cat.Parecidas("Gravekeper Spy", TCG, 3); len(r) == 0 || r[0].Nome != "Gravekeeper's Spy" {
		t.Errorf("Gravekeper Spy: %v", nomes(r))
	}
	if r := cat.Parecidas("Mirror Forse", TCG, 3); len(r) == 0 || r[0].Nome != "Mirror Force" {
		t.Errorf("Mirror Forse: %v", nomes(r))
	}
	if r := cat.Parecidas("Carta Inventada", TCG, 3); len(r) != 0 {
		t.Errorf("Carta Inventada: %v", nomes(r))
	}
	if r := cat.Parecidas("Sangn", SpeedDuel, 3); len(r) != 0 {
		t.Errorf("Sangn speed: %v", nomes(r))
	}
}

func TestSugerir(t *testing.T) {
	cat := catalogoAmostra(t)
	if r := cat.Sugerir("dark mag", TCG, 8); !igual(nomes(r), []string{"Dark Magician", "Dark Magician Girl"}) {
		t.Errorf("dark mag: %v", nomes(r))
	}
	if r := cat.Sugerir("magician", TCG, 8); !igual(nomes(r), []string{"Dark Magician", "Dark Magician Girl"}) {
		t.Errorf("magician: %v", nomes(r))
	}
	if r := cat.Sugerir("dark magican", TCG, 8); len(r) == 0 || r[0].Nome != "Dark Magician" {
		t.Errorf("dark magican: %v", nomes(r))
	}
	if r := cat.Sugerir("d", TCG, 8); len(r) != 0 {
		t.Errorf("d: %v", nomes(r))
	}
	if r := cat.Sugerir("grave", TCG, 2); len(r) != 2 {
		t.Errorf("grave max 2: %v", nomes(r))
	}
	if r := cat.Sugerir("grave", SpeedDuel, 8); len(r) != 0 {
		t.Errorf("grave speed: %v", nomes(r))
	}
}

func TestSugerirContemAposPalavra(t *testing.T) {
	cat := catalogoAmostra(t)
	// "typhoon" é palavra; "ypho" só está contido.
	if r := cat.Sugerir("ypho", TCG, 8); !igual(nomes(r), []string{"Mystical Space Typhoon"}) {
		t.Errorf("ypho: %v", nomes(r))
	}
}

func TestSugerirEntradaEstranha(t *testing.T) {
	cat := catalogoAmostra(t)
	for _, q := range []string{"'''", "   ", "!!", strings.Repeat("a", 500)} {
		if r := cat.Sugerir(q, TCG, 8); len(r) != 0 {
			t.Errorf("%.10q: %v", q, nomes(r))
		}
	}
	if r := cat.Sugerir("gravekeeper's", TCG, 8); len(r) == 0 {
		t.Error("gravekeeper's não achou nada")
	}
	found := false
	for _, c := range cat.Sugerir("gravekeeper's", TCG, 8) {
		if c.Nome == "Gravekeeper's Spy" {
			found = true
		}
	}
	if !found {
		t.Error("não achou Gravekeeper's Spy")
	}
}

func TestAcharPeloPortugues(t *testing.T) {
	cat := catalogoPT(t)
	a, ok := cat.Achar("Pote da Ganância")
	if !ok || a.Nome != "Pot of Greed" || !a.PeloPT || a.Casado() != "Pote da Ganância" || a.Outro() != "Pot of Greed" {
		t.Errorf("Pote da Ganância: %+v %v", a, ok)
	}
	for _, q := range []string{"pote da ganancia", "POTE DA GANÂNCIA"} {
		if a, ok := cat.Achar(q); !ok || a.Nome != "Pot of Greed" || !a.PeloPT {
			t.Errorf("%q: %+v %v", q, a, ok)
		}
	}
	a, ok = cat.Achar("Pot of Greed")
	if !ok || a.PeloPT || a.Casado() != "Pot of Greed" || a.Outro() != "Pote da Ganância" {
		t.Errorf("Pot of Greed: %+v %v", a, ok)
	}
	if c, ok := cat.PorNome("Mago Negro"); !ok || c.Nome != "Dark Magician" {
		t.Errorf("PorNome Mago Negro: %+v %v", c, ok)
	}
}

func TestNomePTIgualAoInglesFicaVazio(t *testing.T) {
	cat := catalogoPT(t)
	if c, ok := cat.PorNome("Sangan"); !ok || c.NomePT != "" {
		t.Errorf("Sangan: %+v %v", c, ok)
	}
	if a, ok := cat.Achar("Sangan"); !ok || a.PeloPT || a.Outro() != "" {
		t.Errorf("Achar Sangan: %+v %v", a, ok)
	}
}

func TestNomePTColisao(t *testing.T) {
	cat, dup := NovoCatalogo("v", []Carta{
		{ID: 1, Nome: "Alpha", NomePT: "Beta", Views: 10, TCG: true},
		{ID: 2, Nome: "Beta", Views: 1, TCG: true},
		{ID: 3, Nome: "Gamma", NomePT: "Delta", Views: 5, TCG: true},
		{ID: 4, Nome: "Epsilon", NomePT: "Delta", Views: 3, TCG: true},
	})
	if a, ok := cat.Achar("Beta"); !ok || a.Nome != "Beta" || a.PeloPT {
		t.Errorf("Beta: %+v %v", a, ok)
	}
	if c, _ := cat.PorNome("Alpha"); c.NomePT != "" {
		t.Errorf("Alpha NomePT = %q", c.NomePT)
	}
	if a, ok := cat.Achar("Delta"); !ok || a.Nome != "Gamma" {
		t.Errorf("Delta: %+v %v", a, ok)
	}
	if c, _ := cat.PorNome("Epsilon"); c.NomePT != "" {
		t.Errorf("Epsilon NomePT = %q", c.NomePT)
	}
	want := map[string]bool{"Beta (português de Alpha)": true, "Delta (português de Epsilon)": true}
	if len(dup) != 2 || !want[dup[0]] || !want[dup[1]] {
		t.Errorf("dup = %v", dup)
	}
}

func TestTemPT(t *testing.T) {
	if catalogoAmostra(t).TemPT() {
		t.Error("amostra não deveria ter português")
	}
	if !catalogoPT(t).TemPT() {
		t.Error("catalogoPT deveria ter português")
	}
}

func TestSugerirPortugues(t *testing.T) {
	cat := catalogoPT(t)
	if r := cat.Sugerir("mago neg", TCG, 8); len(r) == 0 || r[0].Nome != "Dark Magician" || !r[0].PeloPT || r[0].Casado() != "Mago Negro" {
		t.Errorf("mago neg: %v", nomes(r))
	}
	r := cat.Sugerir("dark mag", TCG, 8)
	if !igual(nomes(r), []string{"Dark Magician", "Dark Magician Girl"}) || r[0].PeloPT || r[0].Outro() != "Mago Negro" {
		t.Errorf("dark mag: %v", nomes(r))
	}
	n := 0
	for _, a := range cat.Sugerir("pot", TCG, 8) {
		if a.Nome == "Pot of Greed" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("pot: Pot of Greed apareceu %d vezes", n)
	}
}

func TestParecidasPortugues(t *testing.T) {
	cat := catalogoPT(t)
	if r := cat.Parecidas("Pote da Ganacia", TCG, 3); len(r) == 0 || r[0].Nome != "Pot of Greed" || !r[0].PeloPT {
		t.Errorf("Pote da Ganacia: %v", nomes(r))
	}
	if r := cat.Parecidas("Mago Negor", SpeedDuel, 3); len(r) == 0 || r[0].Nome != "Dark Magician" || !r[0].PeloPT {
		t.Errorf("Mago Negor: %v", nomes(r))
	}
	n := 0
	for _, a := range cat.Parecidas("Pot of Gred", TCG, 3) {
		if a.Nome == "Pot of Greed" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("Pot of Gred: Pot of Greed apareceu %d vezes", n)
	}
}
