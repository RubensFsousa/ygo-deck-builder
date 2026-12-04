// Package deck lê listas de cartas digitadas à mão, de forma tolerante.
package deck

import (
	"bufio"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// Entrada é uma linha válida da lista. Linha começa em 1, contando as ignoradas.
type Entrada struct {
	Linha int
	Qtd   int
	Nome  string
}

// ErroDeLinha descreve uma linha que não pôde ser aceita.
type ErroDeLinha struct {
	Linha  int
	Motivo string
}

var (
	reQtdX      = regexp.MustCompile(`(?i)^(\d+)\s*x\s+(.+)$`)
	reXQtd      = regexp.MustCompile(`(?i)^x(\d+)\s+(.+)$`)
	reNomeXQtd  = regexp.MustCompile(`(?i)^(.+?)\s+x\s*(\d+)$`)
	reNomeParen = regexp.MustCompile(`^(.+?)\s*\((\d+)\)$`)
	reQtdEspaco = regexp.MustCompile(`^(\d+)\s+(.+)$`)
)

// Parse lê a lista. existe diz se um nome (como digitado) é uma carta do
// catálogo; pode ser nil.
func Parse(r io.Reader, existe func(nome string) bool) ([]Entrada, []ErroDeLinha) {
	var entradas []Entrada
	var erros []ErroDeLinha

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	n := 0
	for sc.Scan() {
		n++
		linha := sc.Text()
		if n == 1 {
			linha = strings.TrimPrefix(linha, "\ufeff")
		}
		linha = strings.TrimSpace(linha)
		if linha == "" || strings.HasPrefix(linha, "#") || strings.HasPrefix(linha, "//") {
			continue
		}

		qtd, nome := 1, linha
		if existe != nil && existe(linha) {
			// nome exato do catálogo: vale como digitado
		} else if q, nm, ok := separa(linha, existe != nil); ok {
			qtd, nome = q, nm
		}

		if qtd < 1 || qtd > 99 {
			erros = append(erros, ErroDeLinha{Linha: n, Motivo: "quantidade deve ser de 1 a 99"})
			continue
		}
		entradas = append(entradas, Entrada{Linha: n, Qtd: qtd, Nome: nome})
	}
	if err := sc.Err(); err != nil {
		erros = append(erros, ErroDeLinha{Linha: n + 1, Motivo: "erro de leitura: " + err.Error()})
	}
	return entradas, erros
}

// separa tenta as formas de quantidade, na ordem; a forma "3 Nome" só vale com catálogo.
func separa(linha string, comCatalogo bool) (int, string, bool) {
	formas := []struct {
		re        *regexp.Regexp
		qtd, nome int
	}{
		{reQtdX, 1, 2},
		{reXQtd, 1, 2},
		{reNomeXQtd, 2, 1},
		{reNomeParen, 2, 1},
	}
	if comCatalogo {
		formas = append(formas, struct {
			re        *regexp.Regexp
			qtd, nome int
		}{reQtdEspaco, 1, 2})
	}
	for _, f := range formas {
		if m := f.re.FindStringSubmatch(linha); m != nil {
			q, err := strconv.Atoi(m[f.qtd])
			if err != nil {
				q = 100 // número grande demais: fora do intervalo
			}
			return q, strings.TrimSpace(m[f.nome]), true
		}
	}
	return 0, "", false
}
