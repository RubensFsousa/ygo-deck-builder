// Comando cli gera o deck.pdf a partir de uma lista de cartas.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"ygo-deck-maker/cards"
	"ygo-deck-maker/deck"
	"ygo-deck-maker/pdf"
)

const (
	arquivoCatalogo = "./resources/catalogo.json"
	dirImagens      = "./resources/cards"
	arquivoPDF      = "deck.pdf"
)

func uso() {
	fmt.Fprintln(os.Stderr, "Uso: go run ./cmd/cli [-formato tcg|speed] deck.txt")
}

func main() { os.Exit(executar(os.Args[1:], os.Stdout, os.Stderr)) }

func executar(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("cli", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fmtStr := fs.String("formato", "tcg", "formato: tcg ou speed")
	if err := fs.Parse(args); err != nil || fs.NArg() != 1 {
		uso()
		return 2
	}
	formato, ok := cards.FormatoDe(*fmtStr)
	if !ok {
		fmt.Fprintf(errw, "Formato inválido: %q\n", *fmtStr)
		uso()
		return 2
	}
	arq, err := os.Open(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(errw, "Erro:", err)
		return 1
	}
	defer arq.Close()

	if err := os.MkdirAll(dirImagens, 0o755); err != nil {
		fmt.Fprintln(errw, "Erro:", err)
		return 1
	}
	fonte, err := cards.NovaFonte(cards.Opcoes{
		Cliente:    cards.NovoCliente("", nil, 0),
		Arquivo:    arquivoCatalogo,
		DirImagens: dirImagens,
	})
	if err != nil {
		fmt.Fprintln(errw, "Erro:", err)
		return 1
	}
	ctx := context.Background()
	if err := fonte.Renovar(ctx); err != nil {
		cat := fonte.Catalogo()
		if cat == nil {
			fmt.Fprintln(errw, "Erro: não deu para baixar a lista de cartas:", err)
			return 1
		}
		fmt.Fprintf(out, "Aviso: não deu para atualizar a lista de cartas; usando a versão %s.\n", cat.Versao())
	}
	cat := fonte.Catalogo()
	if cat == nil {
		fmt.Fprintln(errw, "Erro: lista de cartas indisponível")
		return 1
	}

	entradas, errosLinha := deck.Parse(arq, func(nome string) bool {
		_, ok := cat.PorNome(nome)
		return ok
	})
	for _, e := range errosLinha {
		fmt.Fprintf(out, "Linha %d: %s\n", e.Linha, e.Motivo)
	}

	var imagens []string
	for _, l := range cat.Conferir(entradas, formato) {
		e := l.Entrada
		switch l.Situacao {
		case cards.Encontrada:
			if l.PeloPT {
				fmt.Fprintf(out, "✓ %dx %s · %s\n", e.Qtd, l.Carta.NomePT, l.Carta.Nome)
			} else {
				fmt.Fprintf(out, "✓ %dx %s\n", e.Qtd, l.Carta.Nome)
			}
			caminho, err := fonte.Imagem(ctx, l.Carta)
			if err != nil {
				fmt.Fprintf(out, "  Erro na imagem de %s: %v\n", l.Carta.Nome, err)
				continue
			}
			for i := 0; i < e.Qtd; i++ {
				imagens = append(imagens, caminho)
			}
		case cards.ForaDoFormato:
			fmt.Fprintf(out, "✗ %dx %s (não existe no formato %s)\n", e.Qtd, e.Nome, formato.Nome())
		default:
			fmt.Fprintf(out, "✗ %dx %s %s\n", e.Qtd, e.Nome, dica(l.Sugestoes))
		}
	}

	if len(imagens) == 0 {
		fmt.Fprintln(errw, "Erro: nenhuma carta encontrada")
		return 1
	}
	saida, err := os.Create(arquivoPDF)
	if err != nil {
		fmt.Fprintln(errw, "Erro:", err)
		return 1
	}
	err = pdf.Gerar(saida, imagens)
	if cerr := saida.Close(); err == nil {
		err = cerr
	}
	if errors.Is(err, pdf.ErrSemImagens) {
		fmt.Fprintln(errw, "Erro: nenhuma carta encontrada")
		return 1
	}
	if err != nil {
		fmt.Fprintln(errw, "Erro:", err)
		return 1
	}
	fmt.Fprintf(out, "Gerado %s com %d cartas.\n", arquivoPDF, len(imagens))
	return 0
}

// dica monta o texto de sugestões de uma carta não encontrada.
func dica(s []cards.Achado) string {
	if len(s) == 0 {
		return "(nenhuma carta parecida)"
	}
	if len(s) > 3 {
		s = s[:3]
	}
	nomes := make([]string, len(s))
	for i, c := range s {
		nomes[i] = c.Casado()
	}
	txt := nomes[0]
	if len(nomes) > 1 {
		txt = strings.Join(nomes[:len(nomes)-1], ", ") + " ou " + nomes[len(nomes)-1]
	}
	return "(você quis dizer: " + txt + "?)"
}
