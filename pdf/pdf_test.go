package pdf

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func jpegDeTeste(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 59, 86))
	for y := 0; y < 86; y++ {
		for x := 0; x < 59; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 30, B: 30, A: 255})
		}
	}
	caminho := filepath.Join(t.TempDir(), "carta.jpg")
	f, err := os.Create(caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := jpeg.Encode(f, img, nil); err != nil {
		t.Fatal(err)
	}
	return caminho
}

var reMarcaPagina = regexp.MustCompile(`/Type /Page[^s]`)

func paginas(b []byte) int {
	return len(reMarcaPagina.FindAll(b, -1))
}

func TestGerarPaginas(t *testing.T) {
	img := jpegDeTeste(t)
	casos := []struct{ imagens, esperado int }{{1, 1}, {9, 1}, {10, 2}, {18, 2}}
	for _, c := range casos {
		lista := make([]string, c.imagens)
		for i := range lista {
			lista[i] = img
		}
		var buf bytes.Buffer
		if err := Gerar(&buf, lista); err != nil {
			t.Fatalf("%d imagens: %v", c.imagens, err)
		}
		if got := paginas(buf.Bytes()); got != c.esperado {
			t.Errorf("%d imagens: %d páginas, esperava %d", c.imagens, got, c.esperado)
		}
	}
}

func TestGerarSemImagens(t *testing.T) {
	var buf bytes.Buffer
	err := Gerar(&buf, nil)
	if !errors.Is(err, ErrSemImagens) {
		t.Fatalf("erro = %v, esperava ErrSemImagens", err)
	}
	if buf.Len() != 0 {
		t.Errorf("escreveu %d bytes, esperava 0", buf.Len())
	}
}

func TestGerarArquivoFaltando(t *testing.T) {
	faltando := filepath.Join(t.TempDir(), "nao-existe.jpg")
	var buf bytes.Buffer
	err := Gerar(&buf, []string{jpegDeTeste(t), faltando})
	if err == nil || !strings.Contains(err.Error(), faltando) {
		t.Fatalf("erro = %v, esperava conter %q", err, faltando)
	}
	if buf.Len() != 0 {
		t.Errorf("escreveu %d bytes antes de conferir", buf.Len())
	}
}
