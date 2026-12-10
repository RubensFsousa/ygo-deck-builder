// Package cards fala com a API do YGOPRODeck e guarda o catálogo de cartas.
package cards

// Formato é um formato de jogo aceito pelo site.
type Formato string

const (
	TCG       Formato = "tcg"
	SpeedDuel Formato = "speed"
)

// FormatoDe converte "tcg" e "speed"; qualquer outro valor devolve false.
func FormatoDe(s string) (Formato, bool) {
	switch Formato(s) {
	case TCG:
		return TCG, true
	case SpeedDuel:
		return SpeedDuel, true
	}
	return "", false
}

// Nome devolve o nome do formato como aparece na interface.
func (f Formato) Nome() string {
	switch f {
	case TCG:
		return "TCG"
	case SpeedDuel:
		return "Speed Duel"
	}
	return string(f)
}

// Carta é uma carta da base do YGOPRODeck, só com os campos usados.
type Carta struct {
	ID         int64
	Nome       string
	NomeNorm   string // preenchido pelo catálogo
	NomePT     string // nome em português; vazio se não há ou se é igual ao inglês
	LinhaTipo  string
	TCG, Speed bool
	Views      int64
	ImagemURL  string // card_images[0].image_url
}

// NoFormato diz se a carta existe no formato f.
func (c Carta) NoFormato(f Formato) bool {
	switch f {
	case TCG:
		return c.TCG
	case SpeedDuel:
		return c.Speed
	}
	return false
}

// Achado é uma carta achada por um dos seus nomes: PeloPT diz se o nome que
// casou foi o português.
type Achado struct {
	Carta
	PeloPT bool
}

// Casado devolve o nome que casou: o NomePT se PeloPT, senão o Nome.
func (a Achado) Casado() string {
	if a.PeloPT {
		return a.NomePT
	}
	return a.Nome
}

// Outro devolve o outro nome da carta; vazio se ela não tem NomePT.
func (a Achado) Outro() string {
	if a.NomePT == "" {
		return ""
	}
	if a.PeloPT {
		return a.Nome
	}
	return a.NomePT
}
