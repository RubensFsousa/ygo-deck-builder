package cards

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const prefixoImagens = "https://images.ygoprodeck.com/images/cards/"

// configFalsa controla o servidor falso da API. Os campos zerados usam o
// padrão. Os valores iniciais vão no literal, antes de subir o servidor; depois
// disso, mude-os só pelos setters (seguros com o servidor rodando).
type configFalsa struct {
	Base       []byte        // corpo de cardinfo.php; padrão: testdata/amostra.json
	Versao     string        // database_version; padrão "148.13"
	StatusVer  int           // status de checkDBVer.php; padrão 200
	StatusBase int           // status de cardinfo.php; padrão 200
	StatusImg  int           // status de /img/ (só vale sem Imagem); padrão 200
	Atraso     time.Duration // espera antes de responder à API (versão e base)
	Lenta      time.Duration // se > 0, a base sai em 3 pedaços com esta pausa entre eles
	Imagem     http.HandlerFunc
	BasePT     []byte // corpo de cardinfo.php?language=pt; padrão: testdata/amostra-pt.json
	StatusPT   int    // status de cardinfo.php?language=pt; padrão 200

	mu     sync.Mutex
	falhas map[string]int // endpoint ("ver", "base", "img", "pt") -> quantas próximas chamadas dão 500

	HitsVer, HitsBase, HitsImg, HitsPT atomic.Int32
	Cortar                             atomic.Bool  // se true, cardinfo.php corta a conexão no meio do corpo
	Query                              atomic.Value // RawQuery da última chamada a cardinfo.php (string)
}

func (c *configFalsa) SetVersao(v string)        { c.mu.Lock(); c.Versao = v; c.mu.Unlock() }
func (c *configFalsa) SetBase(b []byte)          { c.mu.Lock(); c.Base = b; c.mu.Unlock() }
func (c *configFalsa) SetStatusVer(s int)        { c.mu.Lock(); c.StatusVer = s; c.mu.Unlock() }
func (c *configFalsa) SetStatusBase(s int)       { c.mu.Lock(); c.StatusBase = s; c.mu.Unlock() }
func (c *configFalsa) SetStatusImg(s int)        { c.mu.Lock(); c.StatusImg = s; c.mu.Unlock() }
func (c *configFalsa) SetStatusPT(s int)         { c.mu.Lock(); c.StatusPT = s; c.mu.Unlock() }
func (c *configFalsa) SetAtraso(d time.Duration) { c.mu.Lock(); c.Atraso = d; c.mu.Unlock() }
func (c *configFalsa) SetLenta(d time.Duration)  { c.mu.Lock(); c.Lenta = d; c.mu.Unlock() }

// FalharProximas faz as próximas n chamadas do endpoint ("ver", "base", "img" ou "pt") darem 500.
func (c *configFalsa) FalharProximas(endpoint string, n int) {
	c.mu.Lock()
	if c.falhas == nil {
		c.falhas = map[string]int{}
	}
	c.falhas[endpoint] = n
	c.mu.Unlock()
}

// instante copia os valores mutáveis e decide se esta chamada deve falhar.
type instFalso struct {
	Base, BasePT  []byte
	Versao        string
	Atraso, Lenta time.Duration
}

func (c *configFalsa) instante(endpoint string, status int) (cfg instFalso, st int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cfg = instFalso{Base: c.Base, BasePT: c.BasePT, Versao: c.Versao, Atraso: c.Atraso, Lenta: c.Lenta}
	if c.falhas[endpoint] > 0 {
		c.falhas[endpoint]--
		return cfg, 500
	}
	return cfg, status
}

// servidorFalso sobe a API simulada. Nas respostas da base, o prefixo das
// imagens reais é trocado por <srv.URL>/img/, para o teste nunca usar a rede.
func servidorFalso(t *testing.T, cfg *configFalsa) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	mux := http.NewServeMux()
	// preparar espera o atraso e devolve false se a chamada deve falhar.
	preparar := func(w http.ResponseWriter, ep string, statusCfg int) (instFalso, bool) {
		cfg.mu.Lock()
		st := statusCfg
		cfg.mu.Unlock()
		v, st := cfg.instante(ep, st)
		if v.Atraso > 0 {
			time.Sleep(v.Atraso)
		}
		if st != 0 && st != 200 {
			http.Error(w, "erro", st)
			return v, false
		}
		return v, true
	}
	mux.HandleFunc("/checkDBVer.php", func(w http.ResponseWriter, r *http.Request) {
		cfg.HitsVer.Add(1)
		cfg.mu.Lock()
		sv := cfg.StatusVer
		cfg.mu.Unlock()
		v, ok := preparar(w, "ver", sv)
		if !ok {
			return
		}
		ver := v.Versao
		if ver == "" {
			ver = "148.13"
		}
		json.NewEncoder(w).Encode([]map[string]string{{"database_version": ver, "last_update": "2026-12-03 00:00:31"}})
	})
	mux.HandleFunc("/cardinfo.php", func(w http.ResponseWriter, r *http.Request) {
		cfg.Query.Store(r.URL.RawQuery)
		if r.URL.Query().Get("language") == "pt" {
			cfg.HitsPT.Add(1)
			cfg.mu.Lock()
			sp := cfg.StatusPT
			cfg.mu.Unlock()
			v, ok := preparar(w, "pt", sp)
			if !ok {
				return
			}
			corpo := v.BasePT
			if corpo == nil {
				b, err := os.ReadFile("testdata/amostra-pt.json")
				if err != nil {
					t.Error(err)
				}
				corpo = b
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write(corpo)
			return
		}
		cfg.HitsBase.Add(1)
		cfg.mu.Lock()
		sb := cfg.StatusBase
		cfg.mu.Unlock()
		v, ok := preparar(w, "base", sb)
		if !ok {
			return
		}
		corpo := v.Base
		if corpo == nil {
			b, err := os.ReadFile("testdata/amostra.json")
			if err != nil {
				t.Error(err)
			}
			corpo = b
		}
		corpo = bytes.ReplaceAll(corpo, []byte(prefixoImagens), []byte(srv.URL+"/img/"))
		if cfg.Cortar.Load() {
			conn, buf, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			buf.WriteString("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: " + strconv.Itoa(len(corpo)) + "\r\n\r\n")
			buf.Write(corpo[:len(corpo)/2])
			buf.Flush()
			conn.Close()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if v.Lenta <= 0 {
			w.Write(corpo)
			return
		}
		terco := len(corpo) / 3
		for i, parte := range [][]byte{corpo[:terco], corpo[terco : 2*terco], corpo[2*terco:]} {
			if i > 0 {
				time.Sleep(v.Lenta)
			}
			w.Write(parte)
			w.(http.Flusher).Flush()
		}
	})
	mux.HandleFunc("/img/", func(w http.ResponseWriter, r *http.Request) {
		cfg.HitsImg.Add(1)
		if cfg.Imagem != nil {
			cfg.Imagem(w, r)
			return
		}
		cfg.mu.Lock()
		si := cfg.StatusImg
		cfg.mu.Unlock()
		if _, ok := preparar(w, "img", si); !ok {
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write([]byte("jpeg-falso"))
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func clienteDe(srv *httptest.Server) *Cliente {
	return NovoCliente(srv.URL, srv.Client(), time.Millisecond)
}

func baixarTudo(t *testing.T, c *Cliente) map[string]Carta {
	t.Helper()
	m := map[string]Carta{}
	err := c.BaixarBase(context.Background(), func(k Carta) error { m[k.Nome] = k; return nil })
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestVersao(t *testing.T) {
	srv := servidorFalso(t, &configFalsa{})
	v, err := clienteDe(srv).Versao(context.Background())
	if err != nil || v != "148.13" {
		t.Fatalf("got %q, %v", v, err)
	}
}

func TestVersaoStatus500(t *testing.T) {
	srv := servidorFalso(t, &configFalsa{StatusVer: 500})
	if _, err := clienteDe(srv).Versao(context.Background()); err == nil {
		t.Fatal("esperava erro")
	}
}

func TestBaixarBase(t *testing.T) {
	cfg := &configFalsa{}
	srv := servidorFalso(t, cfg)
	m := baixarTudo(t, clienteDe(srv))
	if q := cfg.Query.Load(); q != "misc=yes" {
		t.Errorf("RawQuery = %v", q)
	}
	if len(m) != 15 {
		t.Errorf("cartas = %d, esperava 15", len(m))
	}
	dm := m["Dark Magician"]
	if dm.LinhaTipo != "Normal Monster · Spellcaster · DARK · Nível 7 · 2500/2100" {
		t.Errorf("LinhaTipo = %q", dm.LinhaTipo)
	}
	if !dm.TCG || !dm.Speed || dm.Views != 4702312 || dm.ID != 46986420 {
		t.Errorf("dm = %+v", dm)
	}
	if dm.ImagemURL != srv.URL+"/img/46986420.jpg" {
		t.Errorf("ImagemURL = %q", dm.ImagemURL)
	}
	if got := m["Decode Talker"].LinhaTipo; got != "Link Monster · Cyberse · DARK · Link 3 · ATK 2300" {
		t.Errorf("Decode Talker = %q", got)
	}
	if got := m["Mystical Space Typhoon"].LinhaTipo; got != "Spell Card · Quick-Play" {
		t.Errorf("MST = %q", got)
	}
	if s := m["Carta Sem Misc"]; s.TCG || s.Speed {
		t.Errorf("sem misc = %+v", s)
	}
	if !m["Speed Repetido"].Speed {
		t.Error("Speed repetido deveria ser Speed")
	}
	if o := m["Carta Somente OCG"]; o.TCG || o.Speed {
		t.Errorf("ocg = %+v", o)
	}
	if dmg := m["Dark Magician Girl"]; dmg.Views >= dm.Views {
		t.Errorf("views da DMG = %d", dmg.Views)
	}
}

func TestBaixarBaseStatus500(t *testing.T) {
	srv := servidorFalso(t, &configFalsa{StatusBase: 500})
	chamou := false
	err := clienteDe(srv).BaixarBase(context.Background(), func(Carta) error { chamou = true; return nil })
	if err == nil || chamou {
		t.Fatalf("err=%v chamou=%v", err, chamou)
	}
}

func TestBaixarBaseFnErro(t *testing.T) {
	srv := servidorFalso(t, &configFalsa{})
	boom := errors.New("boom")
	n := 0
	err := clienteDe(srv).BaixarBase(context.Background(), func(Carta) error { n++; return boom })
	if !errors.Is(err, boom) || n != 1 {
		t.Fatalf("err=%v n=%d", err, n)
	}
}

func TestBaixarBaseOutrasChaves(t *testing.T) {
	corpo := `{"meta":{"x":1},"data":[{"id":1,"name":"A","type":"Spell Card","race":"Normal"}],"fim":[1,2]}`
	srv := servidorFalso(t, &configFalsa{Base: []byte(corpo)})
	m := baixarTudo(t, clienteDe(srv))
	if len(m) != 1 || m["A"].LinhaTipo != "Spell Card · Normal" {
		t.Fatalf("m = %+v", m)
	}
}

func TestBaixarNomesPT(t *testing.T) {
	cfg := &configFalsa{}
	srv := servidorFalso(t, cfg)
	m, err := clienteDe(srv).BaixarNomesPT(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if q, _ := cfg.Query.Load().(string); !strings.Contains(q, "language=pt") {
		t.Errorf("RawQuery = %q", q)
	}
	if len(m) != 9 {
		t.Errorf("nomes = %d, esperava 9", len(m))
	}
	if m[55144522] != "Pote da Ganância" || m[26202165] != "Sangan" {
		t.Errorf("m = %v", m)
	}
	if cfg.HitsPT.Load() != 1 || cfg.HitsBase.Load() != 0 {
		t.Errorf("HitsPT=%d HitsBase=%d", cfg.HitsPT.Load(), cfg.HitsBase.Load())
	}
}

func TestBaixarNomesPTStatus500(t *testing.T) {
	srv := servidorFalso(t, &configFalsa{StatusPT: 500})
	if _, err := clienteDe(srv).BaixarNomesPT(context.Background()); err == nil {
		t.Fatal("esperava erro")
	}
}

func TestBaixarNomesPTCorpoInvalido(t *testing.T) {
	srv := servidorFalso(t, &configFalsa{BasePT: []byte(`{"data":[{"id":`)})
	if _, err := clienteDe(srv).BaixarNomesPT(context.Background()); err == nil {
		t.Fatal("esperava erro")
	}
}

func TestBaixarNomesPTIgnoraNomeVazio(t *testing.T) {
	srv := servidorFalso(t, &configFalsa{BasePT: []byte(`{"data":[{"id":1,"name":""},{"id":2,"name":"X"}]}`)})
	m, err := clienteDe(srv).BaixarNomesPT(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(m) != 1 || m[2] != "X" {
		t.Errorf("m = %v", m)
	}
}

// A base em português às vezes usa como id principal o de outra arte da carta
// (Dark Magician: 46986420 em inglês, 46986414 em português). Os ids das
// artes (card_images) também levam ao nome, mas o id principal de uma carta
// sempre ganha do id de arte de outra, em qualquer ordem.
func TestBaixarNomesPTIdsDasArtes(t *testing.T) {
	corpo := `{"data":[
		{"id":7,"name":"Arte Sete","card_images":[{"id":7},{"id":8}]},
		{"id":46986414,"name":"Mago Negro","card_images":[{"id":46986414},{"id":46986420},{"id":7}]},
		{"id":8,"name":"Oito","card_images":[{"id":8}]}
	]}`
	srv := servidorFalso(t, &configFalsa{BasePT: []byte(corpo)})
	m, err := clienteDe(srv).BaixarNomesPT(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	quer := map[int64]string{46986414: "Mago Negro", 46986420: "Mago Negro", 7: "Arte Sete", 8: "Oito"}
	if len(m) != len(quer) {
		t.Errorf("m = %v", m)
	}
	for id, nome := range quer {
		if m[id] != nome {
			t.Errorf("m[%d] = %q, esperava %q", id, m[id], nome)
		}
	}
}

func TestBaixarImagemOK(t *testing.T) {
	cfg := &configFalsa{}
	srv := servidorFalso(t, cfg)
	c := clienteDe(srv)
	dest := filepath.Join(t.TempDir(), "1.jpg")
	for i := 0; i < 2; i++ {
		if err := c.BaixarImagem(context.Background(), srv.URL+"/img/1.jpg", dest); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(dest)
	if err != nil || string(b) != "jpeg-falso" {
		t.Fatalf("arquivo: %q %v", b, err)
	}
	if n := cfg.HitsImg.Load(); n != 1 {
		t.Errorf("hits = %d, esperava 1", n)
	}
}

func TestBaixarImagemStatusNao200(t *testing.T) {
	srv := servidorFalso(t, &configFalsa{Imagem: func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}})
	dest := filepath.Join(t.TempDir(), "1.jpg")
	if err := clienteDe(srv).BaixarImagem(context.Background(), srv.URL+"/img/1.jpg", dest); err == nil {
		t.Fatal("esperava erro")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Errorf("destino existe: %v", err)
	}
}

func TestBaixarImagemNaoImagem(t *testing.T) {
	srv := servidorFalso(t, &configFalsa{Imagem: func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<html></html>"))
	}})
	dest := filepath.Join(t.TempDir(), "1.jpg")
	if err := clienteDe(srv).BaixarImagem(context.Background(), srv.URL+"/img/1.jpg", dest); err == nil {
		t.Fatal("esperava erro")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Errorf("destino existe: %v", err)
	}
}

func TestBaixarImagemFalhaNaoDeixaArquivo(t *testing.T) {
	srv := servidorFalso(t, &configFalsa{Imagem: func(w http.ResponseWriter, r *http.Request) {
		conn, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		buf.WriteString("HTTP/1.1 200 OK\r\nContent-Type: image/jpeg\r\nContent-Length: 1000\r\n\r\n0123456789")
		buf.Flush()
		conn.Close()
	}})
	dir := t.TempDir()
	dest := filepath.Join(dir, "1.jpg")
	if err := clienteDe(srv).BaixarImagem(context.Background(), srv.URL+"/img/1.jpg", dest); err == nil {
		t.Fatal("esperava erro")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Errorf("destino existe: %v", err)
	}
	sobras, _ := filepath.Glob(filepath.Join(dir, "*.tmp"))
	if len(sobras) != 0 {
		t.Errorf("sobrou %v", sobras)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 0 {
		t.Errorf("diretório não está vazio: %v", ents)
	}
}

func TestTimeout(t *testing.T) {
	srv := servidorFalso(t, &configFalsa{Atraso: 300 * time.Millisecond})
	c := NovoCliente(srv.URL, &http.Client{Timeout: 50 * time.Millisecond}, time.Millisecond)
	if _, err := c.Versao(context.Background()); err == nil {
		t.Fatal("esperava erro de timeout")
	}
}

func TestLimitador(t *testing.T) {
	l := &limitador{intervalo: 20 * time.Millisecond}
	ini := time.Now()
	for i := 0; i < 5; i++ {
		if err := l.esperar(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(ini); d < 80*time.Millisecond {
		t.Errorf("5 esperas levaram %v, esperava >= 80ms", d)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := l.esperar(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}

func TestFormato(t *testing.T) {
	if f, ok := FormatoDe("tcg"); !ok || f != TCG || f.Nome() != "TCG" {
		t.Error("tcg")
	}
	if f, ok := FormatoDe("speed"); !ok || f != SpeedDuel || f.Nome() != "Speed Duel" {
		t.Error("speed")
	}
	if _, ok := FormatoDe("ocg"); ok {
		t.Error("ocg não é formato")
	}
	c := Carta{TCG: true}
	if !c.NoFormato(TCG) || c.NoFormato(SpeedDuel) || strings.Contains(c.Nome, "x") {
		t.Error("NoFormato")
	}
}

func TestBaixarBaseNaoSofreTimeoutDoCliente(t *testing.T) {
	// base lenta: 3 pedaços com 100 ms entre eles (>= 200 ms no total), cliente com timeout de 50 ms
	srv := servidorFalso(t, &configFalsa{Lenta: 100 * time.Millisecond})
	c := NovoCliente(srv.URL, &http.Client{Timeout: 50 * time.Millisecond}, time.Millisecond)
	n := 0
	if err := c.BaixarBase(context.Background(), func(Carta) error { n++; return nil }); err != nil {
		t.Fatal(err)
	}
	if n != 15 {
		t.Errorf("cartas = %d, esperava 15", n)
	}
}

func TestVersaoMantemTimeoutDoCliente(t *testing.T) {
	srv := servidorFalso(t, &configFalsa{Atraso: 200 * time.Millisecond})
	c := NovoCliente(srv.URL, &http.Client{Timeout: 50 * time.Millisecond}, time.Millisecond)
	if _, err := c.Versao(context.Background()); err == nil {
		t.Fatal("esperava erro de timeout")
	}
}

func TestClienteUsaLimitador(t *testing.T) {
	srv := servidorFalso(t, &configFalsa{})
	c := NovoCliente(srv.URL, srv.Client(), 30*time.Millisecond)
	ini := time.Now()
	for i := 0; i < 4; i++ {
		if _, err := c.Versao(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(ini); d < 90*time.Millisecond {
		t.Errorf("4 Versao levaram %v, esperava >= 90ms", d)
	}

	c = NovoCliente(srv.URL, srv.Client(), 30*time.Millisecond)
	dir := t.TempDir()
	ini = time.Now()
	for i := 0; i < 2; i++ {
		if _, err := c.Versao(context.Background()); err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(dir, string(rune('a'+i))+".jpg")
		if err := c.BaixarImagem(context.Background(), srv.URL+"/img/x.jpg", dest); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(ini); d < 90*time.Millisecond {
		t.Errorf("2 Versao + 2 imagens levaram %v, esperava >= 90ms", d)
	}
}

func TestServidorFalsoMutavel(t *testing.T) {
	cfg := &configFalsa{}
	srv := servidorFalso(t, cfg)
	c := clienteDe(srv)
	cfg.FalharProximas("ver", 2)
	for i := 0; i < 2; i++ {
		if _, err := c.Versao(context.Background()); err == nil {
			t.Fatal("esperava erro")
		}
	}
	cfg.SetVersao("149.0")
	if v, err := c.Versao(context.Background()); err != nil || v != "149.0" {
		t.Fatalf("v=%q err=%v", v, err)
	}
}
