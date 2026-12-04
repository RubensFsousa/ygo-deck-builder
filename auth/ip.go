package auth

import (
	"net"
	"net/http"
	"strings"
)

// IPDoVisitante devolve o IP do visitante. Os cabeçalhos só são lidos conforme o modo
// ("cloudflare" ou "traefik"); com modo vazio, vale só o RemoteAddr. Um valor de
// cabeçalho que não seja um IP válido é ignorado.
func IPDoVisitante(r *http.Request, modo string) string {
	remoto := r.RemoteAddr
	if host, _, err := net.SplitHostPort(remoto); err == nil {
		remoto = host
	}
	var valor string
	switch modo {
	case "cloudflare":
		valor = strings.TrimSpace(r.Header.Get("CF-Connecting-IP"))
	case "traefik":
		// O último item é o que o proxy confiável acrescentou.
		// Se houver várias linhas do cabeçalho, vale a última (a do proxy).
		if linhas := r.Header.Values("X-Forwarded-For"); len(linhas) > 0 {
			partes := strings.Split(linhas[len(linhas)-1], ",")
			valor = strings.TrimSpace(partes[len(partes)-1])
		}
	default:
		return remoto
	}
	if ip := net.ParseIP(valor); ip != nil {
		return ip.String()
	}
	return remoto
}
