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
