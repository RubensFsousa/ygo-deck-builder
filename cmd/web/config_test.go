package main

import "testing"

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestCarregarConfig(t *testing.T) {
	if _, err := carregarConfig(env(nil)); err == nil {
		t.Error("sem BASE_URL deveria dar erro")
	}
	if _, err := carregarConfig(env(map[string]string{"BASE_URL": "https://x.com", "TRUSTED_PROXY": "outro"})); err == nil {
		t.Error("TRUSTED_PROXY inválido deveria dar erro")
	}
	for _, ruim := range []string{"ygo.com", "ftp://x.com", "/relativo", "https://", "https://x.com/app", "https://x.com?a=1", "https://x.com/#f", "https://u:p@x.com"} {
		if _, err := carregarConfig(env(map[string]string{"BASE_URL": ruim})); err == nil {
			t.Errorf("BASE_URL %q deveria dar erro", ruim)
		}
	}
	c, err := carregarConfig(env(map[string]string{"BASE_URL": "https://ygo.exemplo.com/"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Porta != "8080" || c.DirDados != "/data" || c.BaseURL != "https://ygo.exemplo.com" || c.TrustedProxy != "" {
		t.Errorf("padrões: %+v", c)
	}
	c, err = carregarConfig(env(map[string]string{"BASE_URL": "HTTPS://Ygo.Exemplo.com/"}))
	if err != nil || c.BaseURL != "https://ygo.exemplo.com" {
		t.Errorf("normalização: %+v %v", c, err)
	}
	c, err = carregarConfig(env(map[string]string{"BASE_URL": "http://localhost:8080", "PORT": "9000", "DATA_DIR": "/x", "TRUSTED_PROXY": "cloudflare"}))
	if err != nil || c.Porta != "9000" || c.DirDados != "/x" || c.TrustedProxy != "cloudflare" {
		t.Errorf("valores: %+v %v", c, err)
	}
}
