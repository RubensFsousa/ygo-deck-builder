package auth

import (
	"sync"
	"time"
)

const (
	janelaLogin   = 15 * time.Minute
	bloqueioLogin = 15 * time.Minute
	maxFalhas     = 5
)

type estadoIP struct {
	falhas       []time.Time
	bloqueadoAte time.Time
}

// LimitadorLogin bloqueia um IP por 15 min depois de 5 falhas em 15 min.
// É seguro para uso concorrente.
type LimitadorLogin struct {
	mu    sync.Mutex
	agora func() time.Time
	ips   map[string]*estadoIP
	// ultimaVarredura é o instante da última poda geral do mapa.
	ultimaVarredura time.Time
}

// NovoLimitadorLogin cria o limitador; agora é injetado para os testes.
func NovoLimitadorLogin(agora func() time.Time) *LimitadorLogin {
	if agora == nil {
		agora = time.Now
	}
	return &LimitadorLogin{agora: agora, ips: map[string]*estadoIP{}}
}

// podar remove falhas antigas e descarta a entrada se nada mais vale. Chamar com o mutex preso.
func (l *LimitadorLogin) podar(ip string, agora time.Time) *estadoIP {
	e := l.ips[ip]
	if e == nil {
		return nil
	}
	corte := agora.Add(-janelaLogin)
	n := 0
	for _, t := range e.falhas {
		if !t.Before(corte) {
			e.falhas[n] = t
			n++
		}
	}
	e.falhas = e.falhas[:n]
	if len(e.falhas) == 0 && !agora.Before(e.bloqueadoAte) {
		delete(l.ips, ip)
		return nil
	}
	return e
}

// varrer poda todas as entradas, no máximo uma vez por minuto. Chamar com o mutex preso.
func (l *LimitadorLogin) varrer(agora time.Time) {
	if agora.Sub(l.ultimaVarredura) < time.Minute {
		return
	}
	l.ultimaVarredura = agora
	for ip := range l.ips {
		l.podar(ip, agora)
	}
}

// Bloqueado diz se o IP está bloqueado agora.
func (l *LimitadorLogin) Bloqueado(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	agora := l.agora()
	l.varrer(agora)
	e := l.podar(ip, agora)
	return e != nil && agora.Before(e.bloqueadoAte)
}

// RegistrarFalha anota uma falha de login; na 5ª dentro da janela, bloqueia o IP.
func (l *LimitadorLogin) RegistrarFalha(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	agora := l.agora()
	l.varrer(agora)
	e := l.podar(ip, agora)
	if e != nil && agora.Before(e.bloqueadoAte) {
		return // já bloqueado: não estende o bloqueio
	}
	if e == nil {
		e = &estadoIP{}
		l.ips[ip] = e
	}
	e.falhas = append(e.falhas, agora)
	if len(e.falhas) >= maxFalhas {
		e.bloqueadoAte = agora.Add(bloqueioLogin)
		e.falhas = nil
	}
}

// Limpar zera o histórico do IP (após um login bem-sucedido).
func (l *LimitadorLogin) Limpar(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.ips, ip)
}
