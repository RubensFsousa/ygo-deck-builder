package cards

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func novaFonteTeste(t *testing.T, cfg *configFalsa, dir string) (*Fonte, *configFalsa) {
	t.Helper()
	srv := servidorFalso(t, cfg)
	f, err := NovaFonte(Opcoes{
		Cliente:     clienteDe(srv),
		Arquivo:     filepath.Join(dir, "catalogo.json"),
		DirImagens:  filepath.Join(dir, "cards"),
		Renovacao:   time.Hour,
		SemCatalogo: 20 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	return f, cfg
}

func TestRenovarPrimeiraVez(t *testing.T) {
	dir := t.TempDir()
	f, _ := novaFonteTeste(t, &configFalsa{}, dir)
	if f.Catalogo() != nil {
		t.Fatal("esperava catálogo nil")
	}
	if err := f.Renovar(context.Background()); err != nil {
		t.Fatal(err)
	}
	c := f.Catalogo()
	if c == nil || c.Versao() != "148.13" || c.Len() == 0 {
		t.Fatalf("catálogo = %+v", c)
	}
	if _, err := os.Stat(filepath.Join(dir, "catalogo.json")); err != nil {
		t.Fatal(err)
	}
}

func TestRenovarMesmaVersaoNaoBaixa(t *testing.T) {
	f, cfg := novaFonteTeste(t, &configFalsa{}, t.TempDir())
	ctx := context.Background()
	if err := f.Renovar(ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.Renovar(ctx); err != nil {
		t.Fatal(err)
	}
	if n := cfg.HitsBase.Load(); n != 1 {
		t.Fatalf("hits base = %d, esperava 1", n)
	}
	cfg.SetVersao("148.14")
	if err := f.Renovar(ctx); err != nil {
		t.Fatal(err)
	}
	if n := cfg.HitsBase.Load(); n != 2 {
		t.Fatalf("hits base = %d, esperava 2", n)
	}
	if f.Catalogo().Versao() != "148.14" {
		t.Fatalf("versão = %s", f.Catalogo().Versao())
	}
}

func TestCarregarDoArquivo(t *testing.T) {
	dir := t.TempDir()
	f1, _ := novaFonteTeste(t, &configFalsa{}, dir)
	if err := f1.Renovar(context.Background()); err != nil {
		t.Fatal(err)
	}
	f2, cfg2 := novaFonteTeste(t, &configFalsa{}, dir)
	c := f2.Catalogo()
	if c == nil || c.Len() != f1.Catalogo().Len() || c.Versao() != "148.13" {
		t.Fatalf("catálogo = %+v", c)
	}
	if _, ok := c.PorNome("Dark Magician"); !ok {
		t.Error("NomeNorm não foi recalculado")
	}
	if cfg2.HitsVer.Load()+cfg2.HitsBase.Load() != 0 {
		t.Error("não devia usar a rede")
	}
}

func TestCarregarArquivoCorrompido(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "catalogo.json"), []byte(`{"versao":"1","cart`), 0o644)
	f, _ := novaFonteTeste(t, &configFalsa{}, dir)
	if f.Catalogo() != nil {
		t.Fatal("esperava nil")
	}
	if err := f.Renovar(context.Background()); err != nil || f.Catalogo() == nil {
		t.Fatalf("err=%v", err)
	}
}

func TestNovaFonteOpcoesInvalidas(t *testing.T) {
	if _, err := NovaFonte(Opcoes{}); err == nil {
		t.Fatal("esperava erro")
	}
}

func TestRenovarFalhaNoMeioMantemAtual(t *testing.T) {
	dir := t.TempDir()
	f, cfg := novaFonteTeste(t, &configFalsa{}, dir)
	ctx := context.Background()
	if err := f.Renovar(ctx); err != nil {
		t.Fatal(err)
	}
	cfg.SetVersao("148.14")
	cfg.Cortar.Store(true)
	if err := f.Renovar(ctx); err == nil {
		t.Fatal("esperava erro")
	}
	if v := f.Catalogo().Versao(); v != "148.13" {
		t.Fatalf("versão = %s", v)
	}
	f2, _ := novaFonteTeste(t, &configFalsa{}, dir)
	if c := f2.Catalogo(); c == nil || c.Versao() != "148.13" {
		t.Fatalf("arquivo inválido: %+v", c)
	}
	if sobras, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(sobras) != 0 {
		t.Fatalf("sobrou %v", sobras)
	}
}

func TestManterTentaDeNovoSemCatalogo(t *testing.T) {
	cfg := &configFalsa{}
	cfg.FalharProximas("ver", 2)
	f, _ := novaFonteTeste(t, cfg, t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go f.Manter(ctx)
	limite := time.Now().Add(time.Second)
	for f.Catalogo() == nil {
		if time.Now().After(limite) {
			t.Fatal("catálogo não carregou em 1 s")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func cartaDaAmostra(t *testing.T, f *Fonte, nome string) Carta {
	t.Helper()
	c, ok := f.Catalogo().PorNome(nome)
	if !ok {
		t.Fatalf("%s não está no catálogo", nome)
	}
	return c
}

func TestImagem(t *testing.T) {
	dir := t.TempDir()
	f, cfg := novaFonteTeste(t, &configFalsa{}, dir)
	ctx := context.Background()
	if err := f.Renovar(ctx); err != nil {
		t.Fatal(err)
	}
	dm := cartaDaAmostra(t, f, "Dark Magician")
	p, err := f.Imagem(ctx, dm)
	if err != nil {
		t.Fatal(err)
	}
	if p != filepath.Join(dir, "cards", "46986420.jpg") {
		t.Fatalf("caminho = %s", p)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Imagem(ctx, dm); err != nil {
		t.Fatal(err)
	}
	if n := cfg.HitsImg.Load(); n != 1 {
		t.Fatalf("hits img = %d, esperava 1", n)
	}
}

func TestImagemErro(t *testing.T) {
	f, cfg := novaFonteTeste(t, &configFalsa{}, t.TempDir())
	ctx := context.Background()
	if err := f.Renovar(ctx); err != nil {
		t.Fatal(err)
	}
	cfg.SetStatusImg(404)
	if _, err := f.Imagem(ctx, cartaDaAmostra(t, f, "Dark Magician")); err == nil {
		t.Fatal("esperava erro")
	}
}

func TestRenovarJuntaNomesPT(t *testing.T) {
	dir := t.TempDir()
	f, cfg := novaFonteTeste(t, &configFalsa{}, dir)
	if err := f.Renovar(context.Background()); err != nil {
		t.Fatal(err)
	}
	c := f.Catalogo()
	if !c.TemPT() {
		t.Fatal("esperava TemPT")
	}
	carta, ok := c.PorNome("Pote da Ganância")
	if !ok || carta.Nome != "Pot of Greed" {
		t.Fatalf("PorNome = %+v, %v", carta, ok)
	}
	if b, p := cfg.HitsBase.Load(), cfg.HitsPT.Load(); b != 1 || p != 1 {
		t.Fatalf("HitsBase=%d HitsPT=%d, esperava 1 e 1", b, p)
	}
	f2, _ := novaFonteTeste(t, &configFalsa{}, dir)
	if c2 := f2.Catalogo(); c2 == nil || !c2.TemPT() {
		t.Fatal("o arquivo gravado devia carregar com TemPT")
	}
}

func TestRenovarSemPortuguesNaoFalha(t *testing.T) {
	f, _ := novaFonteTeste(t, &configFalsa{StatusPT: 500}, t.TempDir())
	if err := f.Renovar(context.Background()); err != nil {
		t.Fatal(err)
	}
	c := f.Catalogo()
	if c == nil || c.TemPT() {
		t.Fatalf("catálogo = %+v", c)
	}
	if _, ok := c.PorNome("Pot of Greed"); !ok {
		t.Error("Pot of Greed devia estar no catálogo")
	}
}

func TestRenovarBuscaSoPortuguesQuandoFalta(t *testing.T) {
	cfg := &configFalsa{}
	cfg.FalharProximas("pt", 1)
	f, _ := novaFonteTeste(t, cfg, t.TempDir())
	ctx := context.Background()
	if err := f.Renovar(ctx); err != nil {
		t.Fatal(err)
	}
	if f.Catalogo().TemPT() {
		t.Fatal("a primeira renovação devia ficar sem português")
	}
	if err := f.Renovar(ctx); err != nil {
		t.Fatal(err)
	}
	if !f.Catalogo().TemPT() {
		t.Fatal("esperava TemPT")
	}
	if b, p := cfg.HitsBase.Load(), cfg.HitsPT.Load(); b != 1 || p != 2 {
		t.Fatalf("HitsBase=%d HitsPT=%d, esperava 1 e 2", b, p)
	}
}

func TestRenovarSoPortuguesFalhaMantemAtual(t *testing.T) {
	cfg := &configFalsa{}
	cfg.FalharProximas("pt", 2)
	f, _ := novaFonteTeste(t, cfg, t.TempDir())
	ctx := context.Background()
	if err := f.Renovar(ctx); err != nil {
		t.Fatal(err)
	}
	antes := f.Catalogo()
	if err := f.Renovar(ctx); err == nil {
		t.Fatal("esperava erro")
	}
	if f.Catalogo() != antes {
		t.Error("o catálogo devia continuar o mesmo")
	}
	if n := cfg.HitsBase.Load(); n != 1 {
		t.Fatalf("HitsBase = %d, esperava 1", n)
	}
}

func TestArquivoAntigoSemPortuguesRenova(t *testing.T) {
	dir := t.TempDir()
	f1, _ := novaFonteTeste(t, &configFalsa{StatusPT: 500}, t.TempDir())
	if err := f1.Renovar(context.Background()); err != nil {
		t.Fatal(err)
	}
	antigo, _ := NovoCatalogo("148.13", f1.Catalogo().Cartas())
	if err := gravar(filepath.Join(dir, "catalogo.json"), antigo); err != nil {
		t.Fatal(err)
	}
	f, cfg := novaFonteTeste(t, &configFalsa{}, dir)
	if f.Catalogo() == nil || f.Catalogo().TemPT() {
		t.Fatal("o arquivo antigo devia carregar sem português")
	}
	if err := f.Renovar(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b, p := cfg.HitsBase.Load(), cfg.HitsPT.Load(); b != 0 || p != 1 {
		t.Fatalf("HitsBase=%d HitsPT=%d, esperava 0 e 1", b, p)
	}
	if !f.Catalogo().TemPT() {
		t.Fatal("esperava TemPT")
	}
}

func TestManterTentaDeNovoSemPortugues(t *testing.T) {
	cfg := &configFalsa{}
	cfg.FalharProximas("pt", 1)
	f, _ := novaFonteTeste(t, cfg, t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go f.Manter(ctx)
	limite := time.Now().Add(2 * time.Second)
	for {
		if c := f.Catalogo(); c != nil && c.TemPT() {
			return
		}
		if time.Now().After(limite) {
			t.Fatal("o português não chegou em 2 s")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestRenovarVersaoNovaSemPortuguesMantemNomes(t *testing.T) {
	cfg := &configFalsa{}
	f, _ := novaFonteTeste(t, cfg, t.TempDir())
	ctx := context.Background()
	if err := f.Renovar(ctx); err != nil {
		t.Fatal(err)
	}
	cfg.SetVersao("148.14")
	cfg.FalharProximas("pt", 1)
	if err := f.Renovar(ctx); err != nil {
		t.Fatal(err)
	}
	c := f.Catalogo()
	if c.Versao() != "148.14" || !c.TemPT() {
		t.Fatalf("versão=%s TemPT=%v", c.Versao(), c.TemPT())
	}
	carta, ok := c.PorNome("Pote da Ganância")
	if !ok || carta.Nome != "Pot of Greed" {
		t.Fatalf("PorNome = %+v, %v", carta, ok)
	}
	base, pt := cfg.HitsBase.Load(), cfg.HitsPT.Load()
	if err := f.Renovar(ctx); err != nil {
		t.Fatal(err)
	}
	if b, p := cfg.HitsBase.Load(), cfg.HitsPT.Load(); b != base || p != pt+1 {
		t.Fatalf("HitsBase=%d (era %d) HitsPT=%d (era %d)", b, base, p, pt)
	}
}

func TestRenovarPortuguesVazioContaComoFalha(t *testing.T) {
	cfg := &configFalsa{BasePT: []byte(`{"data":[]}`)}
	f, _ := novaFonteTeste(t, cfg, t.TempDir())
	ctx := context.Background()
	if err := f.Renovar(ctx); err != nil {
		t.Fatal(err)
	}
	if f.Catalogo().TemPT() {
		t.Fatal("esperava catálogo sem português")
	}
	base, pt := cfg.HitsBase.Load(), cfg.HitsPT.Load()
	err := f.Renovar(ctx)
	if !errors.Is(err, errSoPT) {
		t.Fatalf("err = %v, esperava errSoPT", err)
	}
	if b, p := cfg.HitsBase.Load(), cfg.HitsPT.Load(); b != base || p != pt+1 {
		t.Fatalf("HitsBase=%d (era %d) HitsPT=%d (era %d)", b, base, p, pt)
	}
}

func TestRenovarSoPortuguesFalhaDevolveErrSoPT(t *testing.T) {
	cfg := &configFalsa{}
	cfg.FalharProximas("pt", 2)
	f, _ := novaFonteTeste(t, cfg, t.TempDir())
	ctx := context.Background()
	if err := f.Renovar(ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.Renovar(ctx); !errors.Is(err, errSoPT) {
		t.Fatalf("err = %v, esperava errSoPT", err)
	}
}
