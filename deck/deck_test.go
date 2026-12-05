package deck

import (
	"reflect"
	"strings"
	"testing"
)

func conhece(nome string) bool {
	switch nome {
	case "7 Colored Fish", "Sangan", "Exodia the Forbidden One":
		return true
	}
	return false
}

func TestParse(t *testing.T) {
	casos := []struct {
		nome     string
		entrada  string
		existe   func(string) bool
		esperado []Entrada
		erros    []int
	}{
		{"qtd_x", "2x Chaos Sorcerer", nil, []Entrada{{1, 2, "Chaos Sorcerer"}}, nil},
		{"qtd_espaco_x", "2 x Chaos Sorcerer", nil, []Entrada{{1, 2, "Chaos Sorcerer"}}, nil},
		{"qtd_X", "2X Chaos Sorcerer", nil, []Entrada{{1, 2, "Chaos Sorcerer"}}, nil},
		{"x_qtd", "x3 Sangan", nil, []Entrada{{1, 3, "Sangan"}}, nil},
		{"nome_x_qtd", "Sangan x3\nSangan x 3", nil, []Entrada{{1, 3, "Sangan"}, {2, 3, "Sangan"}}, nil},
		{"nome_parenteses", "Sangan (3)", nil, []Entrada{{1, 3, "Sangan"}}, nil},
		{"qtd_espaco_com_catalogo", "3 Sangan", conhece, []Entrada{{1, 3, "Sangan"}}, nil},
		{"qtd_espaco_sem_catalogo", "3 Sangan", nil, []Entrada{{1, 1, "3 Sangan"}}, nil},
		{"numero_no_nome", "7 Colored Fish", conhece, []Entrada{{1, 1, "7 Colored Fish"}}, nil},
		{"x_no_nome_sem_qtd", "Exodia the Forbidden One", nil, []Entrada{{1, 1, "Exodia the Forbidden One"}}, nil},
		{"apostrofo_hifen", "3x Gravekeeper's Spy\n1x Black Luster Soldier - Envoy of the Beginning", nil,
			[]Entrada{{1, 3, "Gravekeeper's Spy"}, {2, 1, "Black Luster Soldier - Envoy of the Beginning"}}, nil},
		{"vazia_e_comentario", "\n# main\n// side\n1x Sangan", nil, []Entrada{{4, 1, "Sangan"}}, nil},
		{"crlf_e_bom", "\ufeff2x Sangan\r\n1x Pot of Greed\r\n", nil,
			[]Entrada{{1, 2, "Sangan"}, {2, 1, "Pot of Greed"}}, nil},
		{"tab", "\t2x\tSangan  ", nil, []Entrada{{1, 2, "Sangan"}}, nil},
		{"qtd_zero", "0x Sangan", nil, nil, []int{1}},
		{"qtd_100", "1x Sangan\nSangan x100", nil, []Entrada{{1, 1, "Sangan"}}, []int{2}},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			got, erros := Parse(strings.NewReader(c.entrada), c.existe)
			if !reflect.DeepEqual(got, c.esperado) {
				t.Errorf("entradas = %+v, esperado %+v", got, c.esperado)
			}
			var linhas []int
			for _, e := range erros {
				linhas = append(linhas, e.Linha)
				if e.Motivo != "quantidade deve ser de 1 a 99" {
					t.Errorf("motivo = %q", e.Motivo)
				}
			}
			if !reflect.DeepEqual(linhas, c.erros) {
				t.Errorf("erros nas linhas %v, esperado %v", linhas, c.erros)
			}
		})
	}
}

func TestParseLinhaLonga(t *testing.T) {
	nome := strings.Repeat("a", 200000)
	got, _ := Parse(strings.NewReader(nome+"\n1x Sangan"), nil)
	if len(got) != 2 {
		t.Fatalf("len = %d, esperado 2", len(got))
	}
}
