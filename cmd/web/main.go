// Comando web sobe o site privado do gerador de PDF de cartas.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"ygo-deck-maker/cards"
	"ygo-deck-maker/site"
	"ygo-deck-maker/store"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := executar(log); err != nil {
		log.Error("erro fatal", "erro", err)
		os.Exit(1)
	}
}

func executar(log *slog.Logger) error {
	cfg, err := carregarConfig(os.Getenv)
	if err != nil {
		return err
	}
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer parar()

	if err := os.MkdirAll(filepath.Join(cfg.DirDados, "cards"), 0o755); err != nil {
		return err
	}
	db, err := store.Abrir(filepath.Join(cfg.DirDados, "app.db"))
	if err != nil {
		return err
	}
	defer db.Fechar()

	fonte, err := cards.NovaFonte(cards.Opcoes{
		Cliente:    cards.NovoCliente("", nil, 0),
		Arquivo:    filepath.Join(cfg.DirDados, "catalogo.json"),
		DirImagens: filepath.Join(cfg.DirDados, "cards"),
		Log:        log,
	})
	if err != nil {
		return err
	}
	go fonte.Manter(ctx)

	// Este é o único lugar em que um token pode aparecer no log.
	link, criado, err := site.GarantirPrimeiroAdmin(ctx, db, cfg.BaseURL, time.Now())
	if err != nil {
		return err
	}
	if criado {
		log.Info("nenhum usuário ainda: abra este link (vale 24 h) para criar o primeiro admin", "link", link)
	}

	srv := &http.Server{
		Addr:              net.JoinHostPort("", cfg.Porta),
		Handler:           site.Novo(site.Config{BaseURL: cfg.BaseURL, TrustedProxy: cfg.TrustedProxy}, db, fonte, log),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second, // dá para um PDF de 300 cartas
		IdleTimeout:       120 * time.Second,
	}
	erro := make(chan error, 1)
	go func() { erro <- srv.ListenAndServe() }()
	log.Info("site no ar", "porta", cfg.Porta, "base_url", cfg.BaseURL)

	select {
	case err := <-erro:
		return err
	case <-ctx.Done():
	}
	log.Info("encerrando")
	fim, cancelar := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelar()
	if err := srv.Shutdown(fim); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
