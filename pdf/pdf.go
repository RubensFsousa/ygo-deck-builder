package pdf

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/jung-kurt/gofpdf"
)

const (
	CardW = 59.0
	CardH = 86.0
)

// ErrSemImagens indica que a lista de imagens veio vazia.
var ErrSemImagens = errors.New("nenhuma imagem para o PDF")

// Gerar monta o PDF (A4, 3×3, cartas de 59×86 mm) e o escreve em w.
// Todos os arquivos são conferidos antes; se algo falhar, nada é escrito em w.
func Gerar(w io.Writer, imagens []string) error {
	if len(imagens) == 0 {
		return ErrSemImagens
	}
	for _, img := range imagens {
		if _, err := os.Stat(img); err != nil {
			return fmt.Errorf("imagem não encontrada %s: %w", img, err)
		}
	}

	pdf := gofpdf.New("P", "mm", "A4", "")

	pageW, pageH := 210.0, 297.0
	spaceX := 3.0
	spaceY := 3.0

	totalW := 3*CardW + 2*spaceX
	totalH := 3*CardH + 2*spaceY

	marginLeft := (pageW - totalW) / 2
	marginTop := (pageH - totalH) / 2

	pdf.AddPage()

	for i, img := range imagens {
		row := (i / 3) % 3
		col := i % 3

		x := marginLeft + float64(col)*(CardW+spaceX)
		y := marginTop + float64(row)*(CardH+spaceY)

		pdf.Image(img, x, y, CardW, CardH, false, "", 0, "")

		if (i+1)%9 == 0 && i+1 < len(imagens) {
			pdf.AddPage()
		}
	}

	if err := pdf.Error(); err != nil {
		return err
	}
	if err := pdf.Output(w); err != nil {
		return err
	}
	return pdf.Error()
}
