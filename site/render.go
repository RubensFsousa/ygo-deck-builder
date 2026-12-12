package site

import (
	"bytes"
	"embed"
	"html/template"
	"net/http"
	"path"
	"strings"

	"ygo-deck-maker/store"
)

//go:embed templates/*.html
var arquivosTemplates embed.FS

// Base são os dados que o layout (base.html) lê. Todo dado de página EMBUTE Base,
// para o layout achar .Titulo e .Usuario no mesmo "ponto" que a página usa:
//
//	type dadosMinhaPagina struct {
//	    Base
//	    Itens []string
//	}
//
// e s.render(w, 200, "minha", dadosMinhaPagina{Base: s.base(r, "Título"), ...}).
type Base struct {
	Titulo  string
	Usuario *store.Usuario // nil quando ninguém está logado
}

// base monta o Base da requisição (título e usuário logado).
func (s *servidor) base(r *http.Request, titulo string) Base {
	b := Base{Titulo: titulo}
	if u, ok := s.usuario(r); ok {
		b.Usuario = &u
	}
	return b
}

type dadosMensagem struct {
	Base
	Texto string
}

// paginas guarda os templates. Cada arquivo templates/<nome>.html (menos base.html)
// é uma página: define o bloco "conteudo" e é lido junto com base.html, num conjunto
// próprio. Os demais blocos nomeados da página (ex.: "linha-deck") são fragmentos,
// usados por fragmento() sem o layout.
type paginas struct {
	paginas    map[string]*template.Template
	fragmentos map[string]*template.Template
}

func carregarPaginas() *paginas {
	arquivos, err := arquivosTemplates.ReadDir("templates")
	if err != nil {
		panic(err)
	}
	p := &paginas{paginas: map[string]*template.Template{}, fragmentos: map[string]*template.Template{}}
	for _, e := range arquivos {
		if e.Name() == "base.html" {
			continue
		}
		t := template.Must(template.ParseFS(arquivosTemplates, "templates/base.html", path.Join("templates", e.Name())))
		if t.Lookup("conteudo") == nil {
			panic("templates/" + e.Name() + ": falta o bloco \"conteudo\"")
		}
		p.paginas[strings.TrimSuffix(e.Name(), ".html")] = t
		for _, f := range t.Templates() {
			switch f.Name() {
			case "base.html", "conteudo", e.Name():
			default:
				if _, dup := p.fragmentos[f.Name()]; dup {
					panic("fragmento repetido em templates: " + f.Name())
				}
				p.fragmentos[f.Name()] = t
			}
		}
	}
	return p
}

func (s *servidor) executar(w http.ResponseWriter, status int, t *template.Template, nome string, dados any) {
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, nome, dados); err != nil {
		s.log.Error("renderizar", "template", nome, "erro", err)
		http.Error(w, "Erro interno.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}

// render executa a página dentro do layout base.html.
func (s *servidor) render(w http.ResponseWriter, status int, pagina string, dados any) {
	t, ok := s.paginas.paginas[pagina]
	if !ok {
		s.log.Error("página desconhecida", "pagina", pagina)
		http.Error(w, "Erro interno.", http.StatusInternalServerError)
		return
	}
	s.executar(w, status, t, "base.html", dados)
}

// fragmento executa um bloco nomeado, sem o layout (para respostas do htmx).
func (s *servidor) fragmento(w http.ResponseWriter, status int, nome string, dados any) {
	s.fragmentos(w, status, parte{nome, dados})
}

// parte é um fragmento e seus dados, para fragmentos().
type parte struct {
	nome  string
	dados any
}

// fragmentos executa vários blocos, um depois do outro, na mesma resposta
// (ex.: o alvo do htmx e uma cópia com hx-swap-oob).
func (s *servidor) fragmentos(w http.ResponseWriter, status int, partes ...parte) {
	var buf bytes.Buffer
	for _, p := range partes {
		t, ok := s.paginas.fragmentos[p.nome]
		if !ok {
			s.log.Error("fragmento desconhecido", "nome", p.nome)
			http.Error(w, "Erro interno.", http.StatusInternalServerError)
			return
		}
		if err := t.ExecuteTemplate(&buf, p.nome, p.dados); err != nil {
			s.log.Error("renderizar", "template", p.nome, "erro", err)
			http.Error(w, "Erro interno.", http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}
