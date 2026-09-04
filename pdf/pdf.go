package pdf

import (
	"fmt"
	"os"

	"github.com/jung-kurt/gofpdf"
)

const (
	PdfOutput = "deck.pdf"

	CardW = 59.0
	CardH = 86.0
)

func GeneratePDF(pdfList []string) error {
	pdf := gofpdf.New("P", "mm", "A4", "")

	pageW, pageH := 210.0, 297.0

	spaceX := 3.0
	spaceY := 3.0

	totalW := 3*CardW + 2*spaceX
	totalH := 3*CardH + 2*spaceY

	marginLeft := (pageW - totalW) / 2
	marginTop := (pageH - totalH) / 2

	pdf.AddPage()

	for i, img := range pdfList {
		row := (i / 3) % 3
		col := i % 3

		x := marginLeft + float64(col)*(CardW+spaceX)
		y := marginTop + float64(row)*(CardH+spaceY)

		if _, err := os.Stat(img); err != nil {
			fmt.Println("Aviso: arquivo não encontrado, pulando ->", img)
		} else {
			pdf.Image(img, x, y, CardW, CardH, false, "", 0, "")
		}

		if (i+1)%9 == 0 && i+1 < len(pdfList) {
			pdf.AddPage()
		}
	}

	return pdf.OutputFileAndClose(PdfOutput)
}
