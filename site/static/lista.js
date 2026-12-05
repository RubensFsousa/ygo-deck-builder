// Comportamento da página inicial: adicionar carta, corrigir linha, ler .txt
// e reconferir ao trocar o formato. Sem biblioteca; usa delegação porque a
// conferência e as sugestões entram na página pelo htmx.
(function () {
  'use strict';

  var MAX_ARQUIVO = 64 * 1024;

  var form = document.getElementById('form-deck');
  if (!form) return;
  var lista = document.getElementById('lista');
  var q = document.getElementById('q');
  var qtd = document.getElementById('qtd');
  var sugestoes = document.getElementById('sugestoes');
  var aviso = document.getElementById('aviso-lista');
  var conferencia = document.getElementById('conferencia');
  var botaoConferir = document.getElementById('conferir');
  var arquivo = document.getElementById('arquivo');

  function mostrarAviso(texto) {
    aviso.textContent = texto || '';
  }

  function reconferir() {
    if (window.htmx) window.htmx.trigger(botaoConferir, 'click');
  }

  function itens() {
    return Array.prototype.slice.call(sugestoes.querySelectorAll('.sugestao'));
  }

  function limparSugestoes() {
    sugestoes.innerHTML = '';
    q.setAttribute('aria-expanded', 'false');
  }

  function quantidade() {
    var n = parseInt(qtd.value, 10);
    if (isNaN(n) || n < 1) n = 1;
    if (n > 99) n = 99;
    return n;
  }

  function adicionar(nome) {
    var linha = quantidade() + 'x ' + nome;
    var v = lista.value;
    if (v !== '' && v.charAt(v.length - 1) !== '\n') v += '\n';
    lista.value = v + linha + '\n';
    q.value = '';
    limparSugestoes();
    mostrarAviso('');
    q.focus();
  }

  function destacar(indice) {
    var todos = itens();
    todos.forEach(function (el, i) {
      var ativo = i === indice;
      el.classList.toggle('ativa', ativo);
      el.setAttribute('aria-selected', ativo ? 'true' : 'false');
    });
  }

  function indiceAtivo() {
    var todos = itens();
    for (var i = 0; i < todos.length; i++) {
      if (todos[i].classList.contains('ativa')) return i;
    }
    return -1;
  }

  function corrigir(botao) {
    var n = parseInt(botao.getAttribute('data-linha'), 10);
    var original = botao.getAttribute('data-original');
    var nome = botao.getAttribute('data-nome');
    var novo = botao.getAttribute('data-qtd') + 'x ' + nome;
    var linhas = lista.value.split('\n');
    var atual = n >= 1 && n <= linhas.length ? linhas[n - 1].replace(/\r$/, '') : null;
    if (n === 1 && atual !== null) atual = atual.replace(/^\ufeff/, '');
    if (atual !== null && atual.trim() === original) {
      linhas[n - 1] = novo;
      lista.value = linhas.join('\n');
      mostrarAviso('');
    } else {
      mostrarAviso('A lista mudou; conferi de novo.');
    }
    reconferir();
  }

  // Cliques: sugestão e "corrigir".
  form.addEventListener('click', function (e) {
    var alvo = e.target.closest ? e.target.closest('.sugestao, .corrigir') : null;
    if (!alvo || !form.contains(alvo)) return;
    e.preventDefault();
    if (alvo.classList.contains('sugestao')) {
      adicionar(alvo.getAttribute('data-nome'));
    } else {
      corrigir(alvo);
    }
  });

  // Enter em qualquer outro campo do formulário não envia "Gerar deck".
  form.addEventListener('keydown', function (e) {
    if (e.key !== 'Enter' || e.target === q) return;
    var tag = e.target && e.target.tagName;
    if (tag === 'INPUT') e.preventDefault();
  });

  // Teclado na caixa "Adicionar carta".
  q.addEventListener('keydown', function (e) {
    var todos = itens();
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      if (todos.length === 0) return;
      e.preventDefault();
      var i = indiceAtivo();
      if (e.key === 'ArrowDown') i = i + 1 >= todos.length ? 0 : i + 1;
      else i = i <= 0 ? todos.length - 1 : i - 1;
      destacar(i);
    } else if (e.key === 'Enter') {
      e.preventDefault();
      if (todos.length === 0) return;
      var j = indiceAtivo();
      adicionar(todos[j >= 0 ? j : 0].getAttribute('data-nome'));
    } else if (e.key === 'Escape') {
      limparSugestoes();
    }
  });

  // Sugestões chegaram: avisa leitores de tela se há opções.
  document.body.addEventListener('htmx:afterSwap', function (e) {
    if (e.target === sugestoes) {
      q.setAttribute('aria-expanded', itens().length > 0 ? 'true' : 'false');
    }
  });

  // Arquivo .txt: só preenche a caixa da lista.
  arquivo.addEventListener('change', function () {
    var f = arquivo.files && arquivo.files[0];
    if (!f) return;
    if (f.size > MAX_ARQUIVO) {
      mostrarAviso('Arquivo maior que 64 KB.');
      arquivo.value = '';
      return;
    }
    var leitor = new FileReader();
    leitor.onload = function () {
      lista.value = String(leitor.result);
      mostrarAviso('');
      arquivo.value = '';
    };
    leitor.onerror = function () {
      mostrarAviso('Não consegui ler o arquivo.');
    };
    leitor.readAsText(f);
  });

  // Troca de formato com conferência na tela: confere de novo.
  form.addEventListener('change', function (e) {
    if (e.target && e.target.name === 'formato') {
      limparSugestoes();
      if (conferencia.children.length > 0) reconferir();
    }
  });
})();
