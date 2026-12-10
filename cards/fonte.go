package cards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// ErrSemCatalogo indica que o catálogo ainda não foi carregado.
var ErrSemCatalogo = errors.New("a lista de cartas ainda não foi carregada")

// errSoPT marca a falha do download só do português (o catálogo segue como está).
var errSoPT = errors.New("cards: nomes em português indisponíveis")

// MsgSemCatalogo é o texto mostrado ao usuário enquanto não há catálogo.
const MsgSemCatalogo = "A lista de cartas ainda não foi carregada. Tente de novo em alguns minutos."

// Opcoes configura a Fonte.
type Opcoes struct {
	Cliente     *Cliente
	Arquivo     string        // ex.: /data/catalogo.json
	DirImagens  string        // ex.: /data/cards
	Log         *slog.Logger  // padrão slog.Default()
	Renovacao   time.Duration // padrão 24 h
	SemCatalogo time.Duration // padrão 10 min
}

// Fonte guarda o catálogo atual, o arquivo em disco e o cache de imagens.
// Catalogo e Imagem são seguros para uso concorrente, inclusive durante Renovar.
type Fonte struct {
	o     Opcoes
	atual atomic.Pointer[Catalogo]
	renMu sync.Mutex // serializa Renovar
	// ptPendente: o último download do português falhou; Manter reage sem o renMu.
	ptPendente atomic.Bool
}

type arquivoCatalogo struct {
	Versao string  `json:"versao"`
	Cartas []Carta `json:"cartas"`
}

// NovaFonte carrega o arquivo, se existir. Não usa a rede. Um arquivo
// corrompido é registrado no log e ignorado: a próxima Renovar o refaz.
func NovaFonte(o Opcoes) (*Fonte, error) {
	if o.Cliente == nil {
		return nil, errors.New("cards: Opcoes.Cliente é obrigatório")
	}
	if o.Arquivo == "" || o.DirImagens == "" {
		return nil, errors.New("cards: Opcoes.Arquivo e Opcoes.DirImagens são obrigatórios")
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.Renovacao <= 0 {
		o.Renovacao = 24 * time.Hour
	}
	if o.SemCatalogo <= 0 {
		o.SemCatalogo = 10 * time.Minute
	}
	f := &Fonte{o: o}
	cat, err := carregar(o.Arquivo)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		o.Log.Warn("catálogo em disco inválido, será baixado de novo", "arquivo", o.Arquivo, "erro", err)
	default:
		f.atual.Store(cat)
	}
	return f, nil
}

func carregar(caminho string) (*Catalogo, error) {
	fh, err := os.Open(caminho)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	var a arquivoCatalogo
	if err := json.NewDecoder(fh).Decode(&a); err != nil {
		return nil, err
	}
	if a.Versao == "" || len(a.Cartas) == 0 {
		return nil, errors.New("arquivo sem versão ou sem cartas")
	}
	cat, _ := NovoCatalogo(a.Versao, a.Cartas)
	return cat, nil
}

// Catalogo devolve o catálogo atual, ou nil se ainda não há.
func (f *Fonte) Catalogo() *Catalogo { return f.atual.Load() }

// Renovar baixa a base só se a versão mudou e junta os nomes em português.
// Se a versão é a mesma mas o catálogo está sem português, baixa só os nomes.
// O catálogo atual só é trocado depois de o arquivo novo estar gravado;
// qualquer falha o mantém.
func (f *Fonte) Renovar(ctx context.Context) error {
	f.renMu.Lock()
	defer f.renMu.Unlock()

	ver, err := f.o.Cliente.Versao(ctx)
	if err != nil {
		return err
	}
	var cartas []Carta
	cur := f.Catalogo()
	if cur != nil && cur.Versao() == ver {
		if cur.TemPT() && !f.ptPendente.Load() {
			return nil
		}
		// Mesma versão, só falta o português: não baixa a base de novo.
		pt, err := f.baixarPT(ctx)
		if err != nil {
			f.ptPendente.Store(true)
			return fmt.Errorf("%w: %w", errSoPT, err)
		}
		cartas = cur.Cartas()
		aplicarNomesPT(cartas, pt)
		f.ptPendente.Store(false)
	} else {
		err = f.o.Cliente.BaixarBase(ctx, func(c Carta) error {
			cartas = append(cartas, c)
			return nil
		})
		if err != nil {
			return err
		}
		if len(cartas) == 0 {
			return errors.New("cards: a base veio sem cartas")
		}
		pt, err := f.baixarPT(ctx)
		switch {
		case err == nil:
			aplicarNomesPT(cartas, pt)
			f.ptPendente.Store(false)
		case ctx.Err() != nil:
			return err
		case cur != nil && cur.TemPT():
			f.o.Log.Warn("não deu para baixar os nomes em português; mantendo os do catálogo atual", "erro", err)
			aplicarNomesPT(cartas, cur.NomesPT())
			f.ptPendente.Store(true)
		default:
			f.o.Log.Warn("não deu para baixar os nomes em português; catálogo só em inglês", "erro", err)
			f.ptPendente.Store(true)
		}
	}
	cat, dups := NovoCatalogo(ver, cartas)
	for _, nome := range dups {
		f.o.Log.Warn("nome repetido no catálogo, descartado", "nome", nome)
	}
	if err := gravar(f.o.Arquivo, cat); err != nil {
		return err
	}
	f.atual.Store(cat)
	f.o.Log.Info("catálogo atualizado", "versao", ver, "cartas", cat.Len(), "portugues", cat.TemPT())
	return nil
}

// baixarPT baixa os nomes em português; um mapa vazio conta como falha.
func (f *Fonte) baixarPT(ctx context.Context) (map[int64]string, error) {
	pt, err := f.o.Cliente.BaixarNomesPT(ctx)
	if err != nil {
		return nil, err
	}
	if len(pt) == 0 {
		return nil, errors.New("cards: nomes em português vieram vazios")
	}
	return pt, nil
}

// aplicarNomesPT preenche NomePT de cada carta (vazio se faltar). Ids do
// português que não existem na base são ignorados.
func aplicarNomesPT(cartas []Carta, pt map[int64]string) {
	for i := range cartas {
		cartas[i].NomePT = pt[cartas[i].ID]
	}
}

// gravar escreve o catálogo de forma atômica: temporário no mesmo diretório e rename.
func gravar(caminho string, cat *Catalogo) (err error) {
	dir := filepath.Dir(caminho)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "*.tmp")
	if err != nil {
		return err
	}
	nome := tmp.Name()
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(nome)
		}
	}()
	if err = json.NewEncoder(tmp).Encode(arquivoCatalogo{Versao: cat.Versao(), Cartas: cat.Cartas()}); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(nome, caminho)
}

// Manter renova o catálogo em laço até ctx terminar: espera SemCatalogo
// enquanto não há catálogo (ou ele está sem português) e Renovacao quando há.
func (f *Fonte) Manter(ctx context.Context) {
	for {
		if err := f.Renovar(ctx); err != nil && ctx.Err() == nil {
			if errors.Is(err, errSoPT) {
				f.o.Log.Warn("nomes em português indisponíveis; catálogo segue em inglês", "erro", err)
			} else {
				f.o.Log.Error("falha ao renovar o catálogo", "erro", err)
			}
		}
		espera := f.o.Renovacao
		if cat := f.Catalogo(); cat == nil || !cat.TemPT() || f.ptPendente.Load() {
			espera = f.o.SemCatalogo
		}
		t := time.NewTimer(espera)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

// Imagem devolve o caminho local do JPEG da carta, baixando-o se faltar.
func (f *Fonte) Imagem(ctx context.Context, c Carta) (string, error) {
	if err := os.MkdirAll(f.o.DirImagens, 0o755); err != nil {
		return "", err
	}
	caminho := filepath.Join(f.o.DirImagens, fmt.Sprintf("%d.jpg", c.ID))
	if err := f.o.Cliente.BaixarImagem(ctx, c.ImagemURL, caminho); err != nil {
		return "", err
	}
	return caminho, nil
}
