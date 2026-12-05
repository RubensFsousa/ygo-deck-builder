package cards

import (
	"sort"
	"strings"
)

// maxRunasSugerir é o tamanho máximo, em runas, do texto usado em Sugerir.
const maxRunasSugerir = 64

// Catalogo é o conjunto de cartas em memória, com índices para busca por nome,
// sugestão e semelhança. É imutável depois de NovoCatalogo, então vários
// goroutines podem lê-lo ao mesmo tempo.
type Catalogo struct {
	versao  string
	cartas  []Carta // ordenadas por Views decrescente (desempate por ID)
	porNorm map[string]int

	espaco []string // " " + NomeNorm, para achar palavras que começam com o texto
	runas  [][]rune // NomeNorm em runas

	// por formato: índices (crescentes, logo por Views decrescente) e
	// os mesmos índices agrupados pelo tamanho do NomeNorm em runas.
	doFormato map[Formato][]int
	porTam    map[Formato]map[int][]int
}

// NovoCatalogo monta o catálogo, preenchendo NomeNorm. Se dois nomes têm o
// mesmo NomeNorm, fica o de mais Views e os nomes descartados voltam em dup.
// O slice recebido não é alterado.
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
	for _, carta := range ordenadas {
		if _, existe := c.porNorm[carta.NomeNorm]; existe {
			dup = append(dup, carta.Nome) // a anterior tem mais Views (ou igual)
			continue
		}
		i := len(c.cartas)
		c.porNorm[carta.NomeNorm] = i
		c.cartas = append(c.cartas, carta)
		r := []rune(carta.NomeNorm)
		c.runas = append(c.runas, r)
		c.espaco = append(c.espaco, " "+carta.NomeNorm)
		for _, f := range []Formato{TCG, SpeedDuel} {
			if carta.NoFormato(f) {
				c.doFormato[f] = append(c.doFormato[f], i)
				c.porTam[f][len(r)] = append(c.porTam[f][len(r)], i)
			}
		}
	}
	return c, dup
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

// PorNome acha a carta pelo nome normalizado, ignorando o formato.
func (c *Catalogo) PorNome(nome string) (Carta, bool) {
	i, ok := c.porNorm[Norm(nome)]
	if !ok {
		return Carta{}, false
	}
	return c.cartas[i], true
}

// Parecidas devolve até max cartas do formato f com nome parecido, por
// distância de edição, ordenadas por distância e depois por Views.
func (c *Catalogo) Parecidas(nome string, f Formato, max int) []Carta {
	if max <= 0 {
		return nil
	}
	return c.cartasPorIdx(c.parecidasIdx(Norm(nome), f, max))
}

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
		return achados[a].idx < achados[b].idx // índice menor = mais Views
	})
	if len(achados) > max {
		achados = achados[:max]
	}
	r := make([]int, len(achados))
	for k, a := range achados {
		r[k] = a.idx
	}
	return r
}

// Sugerir devolve até max cartas do formato f para o campo "Adicionar carta":
// começa com o texto, palavra começa com o texto, contém o texto e, se ainda
// faltar, nomes parecidos. Em cada grupo, por Views decrescente.
func (c *Catalogo) Sugerir(q string, f Formato, max int) []Carta {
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
	vistas := map[int]bool{}
	var res []int
	grupo := func(casa func(i int) bool) {
		for _, i := range c.doFormato[f] {
			if len(res) >= max {
				return
			}
			if !vistas[i] && casa(i) {
				vistas[i] = true
				res = append(res, i)
			}
		}
	}
	grupo(func(i int) bool { return strings.HasPrefix(c.cartas[i].NomeNorm, n) })
	grupo(func(i int) bool { return strings.Contains(c.espaco[i], " "+n) })
	grupo(func(i int) bool { return strings.Contains(c.cartas[i].NomeNorm, n) })
	if len(res) < max {
		for _, i := range c.parecidasIdx(n, f, max) {
			if len(res) >= max {
				break
			}
			if !vistas[i] {
				vistas[i] = true
				res = append(res, i)
			}
		}
	}
	return c.cartasPorIdx(res)
}

func (c *Catalogo) cartasPorIdx(idx []int) []Carta {
	r := make([]Carta, len(idx))
	for k, i := range idx {
		r[k] = c.cartas[i]
	}
	return r
}
