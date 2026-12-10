package cards

import (
	"sort"
	"strings"
)

// maxRunasSugerir é o tamanho máximo, em runas, do texto usado em Sugerir.
const maxRunasSugerir = 64

// entrada é um nome no índice: o da carta c.cartas[carta], em inglês ou, se
// pt, em português.
type entrada struct {
	carta int
	pt    bool
}

// Catalogo é o conjunto de cartas em memória, com índices para busca por nome,
// sugestão e semelhança. É imutável depois de NovoCatalogo, então vários
// goroutines podem lê-lo ao mesmo tempo.
type Catalogo struct {
	versao   string
	cartas   []Carta // ordenadas por Views decrescente (desempate por ID)
	temPT    bool
	entradas []entrada      // um por nome, por carta e, dentro dela, inglês antes do português
	porNorm  map[string]int // Norm do nome -> índice em entradas

	// por entrada
	norm   []string
	espaco []string // " " + nome normalizado, para achar palavras que começam com o texto
	runas  [][]rune // nome normalizado em runas

	// por formato: índices de entradas (crescentes, logo por Views decrescente)
	// e os mesmos índices agrupados pelo tamanho do nome em runas.
	doFormato map[Formato][]int
	porTam    map[Formato]map[int][]int
}

// NovoCatalogo monta o catálogo, preenchendo NomeNorm. Se dois nomes em inglês
// têm o mesmo NomeNorm, fica o de mais Views e os nomes descartados voltam em
// dup. Depois, cada NomePT vazio, igual ao inglês da própria carta ou que
// colide com outro nome já reservado é esvaziado; a colisão entra em dup como
// "<NomePT> (português de <Nome>)". O slice recebido não é alterado.
func NovoCatalogo(versao string, cartas []Carta) (cat *Catalogo, dup []string) {
	ordenadas := make([]Carta, len(cartas))
	copy(ordenadas, cartas)
	for i := range ordenadas {
		ordenadas[i].NomeNorm = Norm(ordenadas[i].Nome)
	}
	sort.SliceStable(ordenadas, func(i, j int) bool {
		if ordenadas[i].Views != ordenadas[j].Views {
			return ordenadas[i].Views > ordenadas[j].Views
		}
		return ordenadas[i].ID < ordenadas[j].ID
	})

	c := &Catalogo{
		versao:    versao,
		porNorm:   make(map[string]int, len(ordenadas)),
		doFormato: map[Formato][]int{},
		porTam:    map[Formato]map[int][]int{TCG: {}, SpeedDuel: {}},
	}
	// Primeiro reserva os nomes em inglês.
	reservado := make(map[string]bool, len(ordenadas))
	for _, carta := range ordenadas {
		if reservado[carta.NomeNorm] {
			dup = append(dup, carta.Nome) // a anterior tem mais Views (ou igual)
			continue
		}
		reservado[carta.NomeNorm] = true
		c.cartas = append(c.cartas, carta)
	}
	// Depois aceita os nomes em português, por ordem de carta.
	for i := range c.cartas {
		carta := &c.cartas[i]
		n := Norm(carta.NomePT)
		switch {
		case n == "" || n == carta.NomeNorm:
			carta.NomePT = ""
		case reservado[n]:
			dup = append(dup, carta.NomePT+" (português de "+carta.Nome+")")
			carta.NomePT = ""
		default:
			reservado[n] = true
			c.temPT = true
		}
	}
	for i, carta := range c.cartas {
		c.adicionar(i, false, carta.NomeNorm, carta)
		if carta.NomePT != "" {
			c.adicionar(i, true, Norm(carta.NomePT), carta)
		}
	}
	return c, dup
}

// adicionar põe um nome (já normalizado) da carta i nos índices.
func (c *Catalogo) adicionar(i int, pt bool, n string, carta Carta) {
	e := len(c.entradas)
	c.entradas = append(c.entradas, entrada{i, pt})
	c.porNorm[n] = e
	r := []rune(n)
	c.norm = append(c.norm, n)
	c.runas = append(c.runas, r)
	c.espaco = append(c.espaco, " "+n)
	for _, f := range []Formato{TCG, SpeedDuel} {
		if carta.NoFormato(f) {
			c.doFormato[f] = append(c.doFormato[f], e)
			c.porTam[f][len(r)] = append(c.porTam[f][len(r)], e)
		}
	}
}

// Versao devolve a versão da base que originou o catálogo.
func (c *Catalogo) Versao() string { return c.versao }

// Len devolve o número de cartas.
func (c *Catalogo) Len() int { return len(c.cartas) }

// Cartas devolve uma cópia das cartas, para gravar em arquivo.
func (c *Catalogo) Cartas() []Carta {
	r := make([]Carta, len(c.cartas))
	copy(r, c.cartas)
	return r
}

// Achar acha a carta pelo nome, em inglês ou em português, ignorando
// maiúsculas, acentos e pontuação e o formato.
func (c *Catalogo) Achar(nome string) (Achado, bool) {
	e, ok := c.porNorm[Norm(nome)]
	if !ok {
		return Achado{}, false
	}
	return c.achado(e), true
}

// PorNome acha a carta pelo nome normalizado, em inglês ou em português,
// ignorando o formato.
func (c *Catalogo) PorNome(nome string) (Carta, bool) {
	a, ok := c.Achar(nome)
	return a.Carta, ok
}

// TemPT diz se ao menos uma carta tem nome em português.
func (c *Catalogo) TemPT() bool { return c.temPT }

// NomesPT devolve id -> NomePT só das cartas que têm nome em português.
func (c *Catalogo) NomesPT() map[int64]string {
	m := make(map[int64]string)
	for i := range c.cartas {
		if c.cartas[i].NomePT != "" {
			m[c.cartas[i].ID] = c.cartas[i].NomePT
		}
	}
	return m
}

func (c *Catalogo) achado(e int) Achado {
	en := c.entradas[e]
	return Achado{Carta: c.cartas[en.carta], PeloPT: en.pt}
}

// Parecidas devolve até max cartas do formato f com nome parecido, por
// distância de edição, ordenadas por distância e depois por Views. Cada carta
// aparece uma vez, pelo nome mais próximo.
func (c *Catalogo) Parecidas(nome string, f Formato, max int) []Achado {
	if max <= 0 {
		return nil
	}
	return c.achadosPorIdx(c.parecidasIdx(Norm(nome), f, max))
}

// parecidasIdx devolve até max entradas, sem repetir carta.
func (c *Catalogo) parecidasIdx(norm string, f Formato, max int) []int {
	q := []rune(norm)
	if len(q) == 0 {
		return nil
	}
	limite := len(q) / 4
	if limite < 2 {
		limite = 2
	}
	type achado struct{ idx, dist int }
	var achados []achado
	tams := c.porTam[f]
	for tam := len(q) - limite; tam <= len(q)+limite; tam++ {
		for _, i := range tams[tam] {
			if d := distanciaR(q, c.runas[i], limite); d <= limite {
				achados = append(achados, achado{i, d})
			}
		}
	}
	sort.Slice(achados, func(a, b int) bool {
		if achados[a].dist != achados[b].dist {
			return achados[a].dist < achados[b].dist
		}
		return achados[a].idx < achados[b].idx // índice menor = mais Views, inglês antes
	})
	vistas := map[int]bool{}
	var r []int
	for _, a := range achados {
		if len(r) >= max {
			break
		}
		carta := c.entradas[a.idx].carta
		if !vistas[carta] {
			vistas[carta] = true
			r = append(r, a.idx)
		}
	}
	return r
}

// Sugerir devolve até max cartas do formato f para o campo "Adicionar carta":
// nome (inglês ou português) que começa com o texto, palavra que começa com o
// texto, contém o texto e, se ainda faltar, nomes parecidos. Em cada grupo, por
// Views decrescente; cada carta aparece uma vez.
func (c *Catalogo) Sugerir(q string, f Formato, max int) []Achado {
	if max <= 0 {
		return nil
	}
	if rs := []rune(q); len(rs) > maxRunasSugerir {
		q = string(rs[:maxRunasSugerir])
	}
	n := Norm(q)
	if len([]rune(n)) < 2 {
		return nil
	}
	vistas := map[int]bool{} // por carta
	var res []int
	adicionar := func(e int) {
		carta := c.entradas[e].carta
		if !vistas[carta] {
			vistas[carta] = true
			res = append(res, e)
		}
	}
	grupo := func(casa func(e int) bool) {
		for _, e := range c.doFormato[f] {
			if len(res) >= max {
				return
			}
			if casa(e) {
				adicionar(e)
			}
		}
	}
	grupo(func(e int) bool { return strings.HasPrefix(c.norm[e], n) })
	grupo(func(e int) bool { return strings.Contains(c.espaco[e], " "+n) })
	grupo(func(e int) bool { return strings.Contains(c.norm[e], n) })
	if len(res) < max {
		for _, e := range c.parecidasIdx(n, f, max) {
			if len(res) >= max {
				break
			}
			adicionar(e)
		}
	}
	return c.achadosPorIdx(res)
}

func (c *Catalogo) achadosPorIdx(idx []int) []Achado {
	r := make([]Achado, len(idx))
	for k, e := range idx {
		r[k] = c.achado(e)
	}
	return r
}
