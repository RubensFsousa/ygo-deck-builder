package cards

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBaixarImagemRecusaVaziaEGrande(t *testing.T) {
	casos := map[string][]byte{
		"vazia":  {},
		"grande": []byte(strings.Repeat("x", 5<<20+1)),
	}
	for nome, corpo := range casos {
		t.Run(nome, func(t *testing.T) {
			srv := servidorFalso(t, &configFalsa{Imagem: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "image/jpeg")
				w.Write(corpo)
			}})
			dir := t.TempDir()
			dest := filepath.Join(dir, "1.jpg")
			if err := clienteDe(srv).BaixarImagem(context.Background(), srv.URL+"/img/1.jpg", dest); err == nil {
				t.Fatal("esperava erro")
			}
			if _, err := os.Stat(dest); !os.IsNotExist(err) {
				t.Errorf("destino existe: %v", err)
			}
			if sobras, _ := filepath.Glob(filepath.Join(dir, "*")); len(sobras) != 0 {
				t.Errorf("sobrou %v", sobras)
			}
		})
	}
}

func TestBaixarImagemNoLimiteDe5MB(t *testing.T) {
	srv := servidorFalso(t, &configFalsa{Imagem: func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write([]byte(strings.Repeat("x", 5<<20)))
	}})
	dest := filepath.Join(t.TempDir(), "1.jpg")
	if err := clienteDe(srv).BaixarImagem(context.Background(), srv.URL+"/img/1.jpg", dest); err != nil {
		t.Fatal(err)
	}
}
