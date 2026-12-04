package cards

import (
	"strings"
	"unicode"
)

// semAcento mapeia letras latinas acentuadas comuns para a letra base.
var semAcento = map[rune]string{
	'à': "a", 'á': "a", 'â': "a", 'ã': "a", 'ä': "a", 'å': "a", 'ā': "a", 'ă': "a", 'ą': "a",
	'ç': "c", 'ć': "c", 'č': "c",
	'ď': "d", 'đ': "d",
	'è': "e", 'é': "e", 'ê': "e", 'ë': "e", 'ē': "e", 'ė': "e", 'ę': "e", 'ě': "e",
	'ì': "i", 'í': "i", 'î': "i", 'ï': "i", 'ī': "i", 'į': "i", 'ı': "i",
	'ł': "l", 'ĺ': "l", 'ľ': "l",
	'ñ': "n", 'ń': "n", 'ň': "n",
	'ò': "o", 'ó': "o", 'ô': "o", 'õ': "o", 'ö': "o", 'ø': "o", 'ō': "o", 'ő': "o",
	'ř': "r", 'ŕ': "r",
	'ś': "s", 'š': "s", 'ş': "s",
	'ť': "t", 'ţ': "t",
	'ù': "u", 'ú': "u", 'û': "u", 'ü': "u", 'ū': "u", 'ů': "u", 'ű': "u", 'ų': "u",
	'ý': "y", 'ÿ': "y",
	'ź': "z", 'ž': "z", 'ż': "z",
	'æ': "ae", 'œ': "oe", 'ß': "ss",
}

// Norm normaliza um nome de carta para comparação: minúsculas, '-' e '/'
// viram espaço, pontuação comum e acentos somem, e os espaços são juntados.
func Norm(nome string) string {
	var b strings.Builder
	b.Grow(len(nome))
	espaco := true // evita espaço no começo
	pendente := false
	escreve := func(s string) {
		if pendente {
			b.WriteByte(' ')
			pendente = false
		}
		b.WriteString(s)
		espaco = false
	}
	for _, r := range nome {
		r = unicode.ToLower(r)
		switch r {
		case '-', '/':
			if !espaco {
				pendente = true
			}
			continue
		case '\'', '"', ':', ',', '.', '!', '?', '&', '’', '‘', '“', '”':
			continue
		}
		if unicode.IsSpace(r) {
			if !espaco {
				pendente = true
			}
			continue
		}
		if s, ok := semAcento[r]; ok {
			escreve(s)
			continue
		}
		escreve(string(r))
	}
	return b.String()
}

// distancia é a distância de Levenshtein em runas. Devolve limite+1 quando
// a distância passa do limite.
func distancia(a, b string, limite int) int {
	return distanciaR([]rune(a), []rune(b), limite)
}

func distanciaR(a, b []rune, limite int) int {
	if len(a) < len(b) {
		a, b = b, a
	}
	if len(a)-len(b) > limite {
		return limite + 1
	}
	if len(b) == 0 {
		return len(a)
	}
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		min := cur[0]
		for j := 1; j <= len(b); j++ {
			custo := 1
			if a[i-1] == b[j-1] {
				custo = 0
			}
			v := prev[j-1] + custo
			if x := prev[j] + 1; x < v {
				v = x
			}
			if x := cur[j-1] + 1; x < v {
				v = x
			}
			cur[j] = v
			if v < min {
				min = v
			}
		}
		if min > limite {
			return limite + 1
		}
		prev, cur = cur, prev
	}
	if prev[len(b)] > limite {
		return limite + 1
	}
	return prev[len(b)]
}
