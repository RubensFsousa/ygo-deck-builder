package cards

import (
	"testing"

	"ygo-deck-maker/deck"
)

func TestConferir(t *testing.T) {
	cat := catalogoAmostra(t)
	entradas := []deck.Entrada{
		{Linha: 1, Qtd: 1, Nome: "gravekeepers spy"},
		{Linha: 3, Qtd: 2, Nome: "Mirror Forse"},
		{Linha: 4, Qtd: 1, Nome: "Carta Inventada"},
		{Linha: 6, Qtd: 3, Nome: "Dark Magician"},
		{Linha: 7, Qtd: 1, Nome: "Sangan"},
	}

	linhas := cat.Conferir(entradas, SpeedDuel)
	if len(linhas) != len(entradas) {
		t.Fatalf("len = %d, esperado %d", len(linhas), len(entradas))
	}
	for i, l := range linhas {
		if l.Entrada != entradas[i] {
			t.Errorf("linha %d: Entrada = %+v, esperado %+v", i, l.Entrada, entradas[i])
		}
	}

	// gravekeepers spy: só TCG, então fora do formato Speed Duel.
	if l := linhas[0]; l.Situacao != ForaDoFormato || l.Carta.Nome != "Gravekeeper's Spy" {
		t.Errorf("gravekeepers spy (speed): %+v", l)
	}
	// A mesma entrada no formato TCG é encontrada.
	if l := cat.Conferir(entradas[:1], TCG)[0]; l.Situacao != Encontrada || l.Carta.Nome != "Gravekeeper's Spy" {
		t.Errorf("gravekeepers spy (tcg): %+v", l)
	}

	// Mirror Forse: não é igual a nada, então é sugerida Mirror Force.
	if l := linhas[1]; l.Situacao != NaoEncontrada || len(l.Sugestoes) == 0 ||
		l.Sugestoes[0].Nome != "Mirror Force" || len(l.Sugestoes) > 3 {
		t.Errorf("Mirror Forse: %+v", l)
	}

	// Carta Inventada: não encontrada e sem sugestões.
	if l := linhas[2]; l.Situacao != NaoEncontrada || len(l.Sugestoes) != 0 {
		t.Errorf("Carta Inventada: %+v", l)
	}

	// Dark Magician: encontrada no Speed Duel.
	if l := linhas[3]; l.Situacao != Encontrada || l.Carta.Nome != "Dark Magician" {
		t.Errorf("Dark Magician: %+v", l)
	}

	// Sangan: só TCG, então fora do formato Speed Duel.
	if l := linhas[4]; l.Situacao != ForaDoFormato || l.Carta.Nome != "Sangan" {
		t.Errorf("Sangan: %+v", l)
	}
}

func TestConferirVazio(t *testing.T) {
	cat := catalogoAmostra(t)
	if r := cat.Conferir(nil, TCG); len(r) != 0 {
		t.Errorf("lista vazia: %d linhas", len(r))
	}
}

func TestConferirPortugues(t *testing.T) {
	cat := catalogoPT(t)
	linhas := cat.Conferir([]deck.Entrada{
		{Linha: 1, Qtd: 3, Nome: "Pote da Ganancia"},
		{Linha: 2, Qtd: 1, Nome: "Mago Negor"},
	}, TCG)
	if l := linhas[0]; l.Situacao != Encontrada || !l.PeloPT || l.Carta.Nome != "Pot of Greed" {
		t.Errorf("Pote da Ganancia: %+v", l)
	}
	if l := linhas[1]; l.Situacao != NaoEncontrada || len(l.Sugestoes) == 0 || l.Sugestoes[0].Casado() != "Mago Negro" {
		t.Errorf("Mago Negor: %+v", l)
	}
}
