package cards

import "ygo-deck-maker/deck"

// maxSugestoes é o número máximo de sugestões para uma carta não encontrada.
const maxSugestoes = 3

// Situacao diz o resultado da conferência de uma linha da lista.
type Situacao int

const (
	Encontrada    Situacao = iota // nome igual a uma carta do formato pedido
	ForaDoFormato                 // nome igual a uma carta, mas que não existe no formato pedido
	NaoEncontrada                 // nenhum nome igual; pode ter sugestões
)

// Linha é o resultado da conferência de uma entrada da lista.
type Linha struct {
	Entrada   deck.Entrada
	Situacao  Situacao
	Carta     Carta    // em Encontrada e ForaDoFormato
	PeloPT    bool     // em Encontrada e ForaDoFormato: o nome casou com o NomePT
	Sugestoes []Achado // em NaoEncontrada: até 3
}

// Conferir confere cada entrada da lista contra o catálogo, no formato f.
// Mantém a ordem e o campo Linha das entradas. Só conta como encontrada a
// carta cujo nome normalizado é igual; aproximações ficam em Sugestoes e
// nunca são aplicadas sem a pessoa escolher.
func (c *Catalogo) Conferir(es []deck.Entrada, f Formato) []Linha {
	linhas := make([]Linha, 0, len(es))
	for _, e := range es {
		l := Linha{Entrada: e}
		if a, ok := c.Achar(e.Nome); ok {
			carta := a.Carta
			l.Carta = carta
			l.PeloPT = a.PeloPT
			l.Situacao = Encontrada
			if !carta.NoFormato(f) {
				l.Situacao = ForaDoFormato
			}
		} else {
			l.Situacao = NaoEncontrada
			l.Sugestoes = c.Parecidas(e.Nome, f, maxSugestoes)
		}
		linhas = append(linhas, l)
	}
	return linhas
}
