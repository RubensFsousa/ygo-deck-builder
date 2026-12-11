package cards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// APIBase é o endereço da API do YGOPRODeck.
const APIBase = "https://db.ygoprodeck.com/api/v7"

// limitador espaça as requisições: uma a cada intervalo.
type limitador struct {
	mu        sync.Mutex
	intervalo time.Duration
	proxima   time.Time
}

// esperar reserva a próxima vaga e espera por ela, ou devolve ctx.Err().
func (l *limitador) esperar(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	l.mu.Lock()
	agora := time.Now()
	vaga := l.proxima
	if vaga.Before(agora) {
		vaga = agora
	}
	l.proxima = vaga.Add(l.intervalo)
	l.mu.Unlock()

	espera := vaga.Sub(agora)
	if espera <= 0 {
		return nil
	}
	t := time.NewTimer(espera)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Cliente é o cliente HTTP da API do YGOPRODeck.
type Cliente struct {
	http    *http.Client
	apiBase string
	lim     *limitador
}

// NovoCliente cria o cliente. Valores zerados usam APIBase, um http.Client
// com timeout de 10 s e o intervalo de 100 ms (no máximo 10 requisições por segundo).
func NovoCliente(apiBase string, h *http.Client, intervalo time.Duration) *Cliente {
	if apiBase == "" {
		apiBase = APIBase
	}
	if h == nil {
		h = &http.Client{Timeout: 10 * time.Second}
	}
	if intervalo == 0 {
		intervalo = 100 * time.Millisecond
	}
	return &Cliente{http: h, apiBase: strings.TrimRight(apiBase, "/"), lim: &limitador{intervalo: intervalo}}
}

// get espera a vez, faz o GET e confere o status 200. O chamador fecha o corpo.
func (c *Cliente) get(ctx context.Context, url string) (*http.Response, error) {
	return c.getCom(ctx, c.http, url)
}

func (c *Cliente) getCom(ctx context.Context, h *http.Client, url string) (*http.Response, error) {
	if err := c.lim.esperar(ctx); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := h.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("cards: %s respondeu %d", url, resp.StatusCode)
	}
	return resp, nil
}

// Versao devolve o database_version atual da base.
func (c *Cliente) Versao(ctx context.Context) (string, error) {
	resp, err := c.get(ctx, c.apiBase+"/checkDBVer.php")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var r []struct {
		Versao string `json:"database_version"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return "", fmt.Errorf("cards: resposta de versão inválida: %w", err)
	}
	if len(r) == 0 || r[0].Versao == "" {
		return "", errors.New("cards: resposta de versão vazia")
	}
	return r[0].Versao, nil
}

type cartaJSON struct {
	ID       int64  `json:"id"`
	Nome     string `json:"name"`
	Tipo     string `json:"type"`
	Raca     string `json:"race"`
	Atributo string `json:"attribute"`
	Nivel    *int   `json:"level"`
	Link     *int   `json:"linkval"`
	ATK      *int   `json:"atk"`
	DEF      *int   `json:"def"`
	Imagens  []struct {
		URL string `json:"image_url"`
	} `json:"card_images"`
	Misc []struct {
		Views   int64    `json:"views"`
		Formats []string `json:"formats"`
	} `json:"misc_info"`
}

func (j *cartaJSON) carta() Carta {
	c := Carta{ID: j.ID, Nome: j.Nome, LinhaTipo: j.linhaTipo()}
	if len(j.Imagens) > 0 {
		c.ImagemURL = j.Imagens[0].URL
	}
	if len(j.Misc) > 0 {
		c.Views = j.Misc[0].Views
		for _, f := range j.Misc[0].Formats {
			switch f {
			case "TCG":
				c.TCG = true
			case "Speed Duel":
				c.Speed = true
			}
		}
	}
	return c
}

func (j *cartaJSON) linhaTipo() string {
	if !strings.Contains(j.Tipo, "Monster") {
		return j.Tipo + " · " + j.Raca
	}
	partes := []string{j.Tipo, j.Raca, j.Atributo}
	switch {
	case j.Link != nil:
		partes = append(partes, "Link "+strconv.Itoa(*j.Link))
	case j.Nivel != nil:
		partes = append(partes, "Nível "+strconv.Itoa(*j.Nivel))
	}
	switch {
	case j.ATK != nil && j.DEF != nil:
		partes = append(partes, fmt.Sprintf("%d/%d", *j.ATK, *j.DEF))
	case j.ATK != nil:
		partes = append(partes, "ATK "+strconv.Itoa(*j.ATK))
	}
	return strings.Join(partes, " · ")
}

// BaixarBase baixa a base inteira (cardinfo.php?misc=yes) em fluxo, chamando
// fn a cada carta. Um erro de fn interrompe a leitura e é devolvido.
func (c *Cliente) BaixarBase(ctx context.Context, fn func(Carta) error) error {
	return c.baixarData(ctx, c.apiBase+"/cardinfo.php?misc=yes", func(dec *json.Decoder) error {
		var j cartaJSON
		if err := dec.Decode(&j); err != nil {
			return fmt.Errorf("cards: carta inválida: %w", err)
		}
		return fn(j.carta())
	})
}

// BaixarNomesPT baixa os nomes em português (cardinfo.php?language=pt) em
// fluxo e devolve id -> nome. Itens sem nome são ignorados.
//
// A base em português às vezes usa como id principal o de outra arte da carta
// (Dark Magician é 46986420 em inglês e 46986414 em português), então os ids
// das artes (card_images) também entram no mapa. O id principal de uma carta
// sempre ganha do id de arte de outra.
func (c *Cliente) BaixarNomesPT(ctx context.Context) (map[int64]string, error) {
	nomes := map[int64]string{}
	porArte := map[int64]string{}
	err := c.baixarData(ctx, c.apiBase+"/cardinfo.php?language=pt", func(dec *json.Decoder) error {
		var j struct {
			ID     int64  `json:"id"`
			Nome   string `json:"name"`
			Imagem []struct {
				ID int64 `json:"id"`
			} `json:"card_images"`
		}
		if err := dec.Decode(&j); err != nil {
			return fmt.Errorf("cards: carta inválida: %w", err)
		}
		if j.Nome == "" {
			return nil
		}
		nomes[j.ID] = j.Nome
		for _, im := range j.Imagem {
			if _, existe := porArte[im.ID]; !existe && im.ID != 0 {
				porArte[im.ID] = j.Nome
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for id, nome := range porArte {
		if _, existe := nomes[id]; !existe {
			nomes[id] = nome
		}
	}
	return nomes, nil
}

// baixarData faz o GET de url e lê em fluxo o JSON {"data":[...]}, chamando
// item a cada elemento de data (item deve consumir um elemento de dec). Um erro
// de item interrompe a leitura e é devolvido.
func (c *Cliente) baixarData(ctx context.Context, url string, item func(dec *json.Decoder) error) error {
	// A base é grande (25 MB): o Timeout do cliente cobre a leitura do corpo e
	// abortaria o fluxo. Usa uma cópia sem Timeout (mesmo Transport) e limita
	// pelo contexto, com 5 minutos.
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	semTimeout := *c.http
	semTimeout.Timeout = 0
	resp, err := c.getCom(ctx, &semTimeout, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	dec := json.NewDecoder(resp.Body)
	if err := esperarDelim(dec, '{'); err != nil {
		return err
	}
	achou := false
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return fmt.Errorf("cards: base inválida: %w", err)
		}
		chave, _ := tok.(string)
		if chave != "data" {
			var descarte json.RawMessage
			if err := dec.Decode(&descarte); err != nil {
				return fmt.Errorf("cards: base inválida: %w", err)
			}
			continue
		}
		achou = true
		if err := esperarDelim(dec, '['); err != nil {
			return err
		}
		for dec.More() {
			if err := item(dec); err != nil {
				return err
			}
		}
		if err := esperarDelim(dec, ']'); err != nil {
			return err
		}
	}
	if err := esperarDelim(dec, '}'); err != nil {
		return err
	}
	if !achou {
		return errors.New("cards: base sem a chave data")
	}
	return nil
}

func esperarDelim(dec *json.Decoder, d json.Delim) error {
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("cards: base inválida: %w", err)
	}
	if got, ok := tok.(json.Delim); !ok || got != d {
		return fmt.Errorf("cards: base inválida: esperava %q, veio %v", d, tok)
	}
	return nil
}

// maxImagemBytes é o maior tamanho aceito para uma imagem de carta.
const maxImagemBytes = 5 << 20

// BaixarImagem grava a imagem de url em destino, de forma atômica. Se destino
// já existe, não faz nada.
func (c *Cliente) BaixarImagem(ctx context.Context, url, destino string) error {
	if _, err := os.Stat(destino); err == nil {
		return nil
	}
	resp, err := c.get(ctx, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "image/") {
		return fmt.Errorf("cards: %s devolveu %q, não é imagem", url, ct)
	}
	tmp, err := os.CreateTemp(filepath.Dir(destino), "*.tmp")
	if err != nil {
		return err
	}
	nome := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(nome)
		}
	}()
	n, err := io.Copy(tmp, io.LimitReader(resp.Body, maxImagemBytes+1))
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("cards: %s devolveu uma imagem vazia", url)
	}
	if n > maxImagemBytes {
		return fmt.Errorf("cards: %s devolveu uma imagem maior que %d bytes", url, maxImagemBytes)
	}
	// Sync antes do Rename: sem isso, uma queda de energia pode deixar um arquivo vazio no cache.
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(nome, destino); err != nil {
		if _, e := os.Stat(destino); e == nil {
			return nil // outra chamada gravou primeiro
		}
		return err
	}
	ok = true
	return nil
}
