package main

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

type config struct {
	Porta, DirDados, BaseURL, TrustedProxy string
}

// carregarConfig lê as variáveis de ambiente PORT, DATA_DIR, BASE_URL e TRUSTED_PROXY.
func carregarConfig(getenv func(string) string) (config, error) {
	c := config{
		Porta:        getenv("PORT"),
		DirDados:     getenv("DATA_DIR"),
		BaseURL:      strings.TrimRight(strings.TrimSpace(getenv("BASE_URL")), "/"),
		TrustedProxy: getenv("TRUSTED_PROXY"),
	}
	if c.Porta == "" {
		c.Porta = "8080"
	}
	if c.DirDados == "" {
		c.DirDados = "/data"
	}
	if c.BaseURL == "" {
		return config{}, errors.New("BASE_URL é obrigatória (ex.: https://ygo.exemplo.com)")
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || strings.Contains(c.BaseURL, "?") || strings.Contains(c.BaseURL, "#") {
		return config{}, fmt.Errorf("BASE_URL inválida: %q (use só http(s)://host[:porta], sem caminho, consulta ou usuário)", c.BaseURL)
	}
	c.BaseURL = strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
	switch c.TrustedProxy {
	case "", "cloudflare", "traefik":
	default:
		return config{}, fmt.Errorf("TRUSTED_PROXY inválido: %q (use cloudflare, traefik ou deixe vazio)", c.TrustedProxy)
	}
	return c, nil
}
