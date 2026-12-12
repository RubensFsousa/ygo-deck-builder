// Comportamento da página inicial: adicionar carta (escolher, quantidade,
// adicionar), corrigir linha, apagar a lista, ler .txt e reconferir ao trocar o formato. Sem biblioteca; usa delegação porque a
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
  var botaoAdicionar = document.getElementById('adicionar');
  var botaoLimpar = document.getElementById('limpar');

  // Aviso embaixo da lista; com acao, ganha um botão (ex.: "Desfazer").
  function mostrarAviso(texto, acao) {
    aviso.textContent = texto || '';
    if (texto && acao) {
      var b = document.createElement('button');
      b.type = 'button';
      b.className = 'aviso-acao';
      b.textContent = acao.rotulo;
      b.addEventListener('click', function () {
        mostrarAviso('');
        acao.fazer();
      });
      aviso.appendChild(document.createTextNode(' '));
      aviso.appendChild(b);
    }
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

  // Passo 1: a carta escolhida vai para a caixa e o foco vai para a quantidade.
  function escolher(nome) {
    q.value = nome;
    limparSugestoes();
    mostrarAviso('');
    qtd.focus();
    qtd.select();
  }

  // Passo 2: a linha entra na lista e o foco volta para a busca.
  function adicionar() {
    var nome = q.value.trim();
    if (nome === '') {
      mostrarAviso('Digite o nome da carta.');
      q.focus();
      return;
    }
    var linha = quantidade() + 'x ' + nome;
    var v = lista.value;
    if (v !== '' && v.charAt(v.length - 1) !== '\n') v += '\n';
    lista.value = v + linha + '\n';
    lista.scrollTop = lista.scrollHeight;
    q.value = '';
    qtd.value = '1';
    limparSugestoes();
    mostrarAviso('');
    q.focus();
  }

  // Apaga a lista inteira, com "Desfazer" no aviso.
  function apagarLista() {
    var antes = lista.value;
    if (antes.trim() === '') {
      q.focus();
      return;
    }
    var tinhaConferencia = conferencia.children.length > 0;
    lista.value = '';
    conferencia.innerHTML = '';
    mostrarAviso('Lista apagada.', {
      rotulo: 'Desfazer',
      fazer: function () {
        lista.value = antes;
        if (tinhaConferencia) reconferir();
        lista.focus();
      }
    });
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
      escolher(alvo.getAttribute('data-nome'));
    } else {
      corrigir(alvo);
    }
  });

  botaoAdicionar.addEventListener('click', adicionar);
  botaoLimpar.addEventListener('click', apagarLista);

  // Enter na quantidade põe a carta na lista. Enter em qualquer outro campo
  // do formulário não envia "Gerar deck".
  form.addEventListener('keydown', function (e) {
    if (e.key !== 'Enter' || e.target === q) return;
    if (e.target === qtd) {
      e.preventDefault();
      adicionar();
      return;
    }
    var tag = e.target && e.target.tagName;
    if (tag === 'INPUT') e.preventDefault();
  });

  // Esc na quantidade volta para a busca.
  qtd.addEventListener('keydown', function (e) {
    if (e.key === 'Escape') {
      e.preventDefault();
      q.focus();
    }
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
      // Com sugestões, escolhe a destacada (ou a primeira); sem, segue com o
      // que foi digitado. Nos dois casos o próximo passo é a quantidade.
      e.preventDefault();
      if (todos.length > 0) {
        var j = indiceAtivo();
        escolher(todos[j >= 0 ? j : 0].getAttribute('data-nome'));
      } else if (q.value.trim() !== '') {
        qtd.focus();
        qtd.select();
      }
    } else if (e.key === 'Escape') {
      limparSugestoes();
    }
  });

  // Sugestões que chegam depois de a carta ser escolhida (o foco já saiu da
  // busca) não reabrem a lista.
  document.body.addEventListener('htmx:beforeSwap', function (e) {
    if (e.detail.target === sugestoes && document.activeElement !== q) {
      e.detail.shouldSwap = false;
    }
  });

  // Sugestões chegaram: avisa leitores de tela se há opções.
  document.body.addEventListener('htmx:afterSwap', function (e) {
    if (e.target === sugestoes) {
      q.setAttribute('aria-expanded', itens().length > 0 ? 'true' : 'false');
    }
  });

  // "Meus decks": logo depois que a lista muda, um deck sobe para o lugar do
  // apagado; o resto de um clique duplo não pode apagar esse também.
  var ultimaTroca = 0;
  function marcarTroca(e) {
    if (e.detail && e.detail.target && e.detail.target.id === 'meus-decks') ultimaTroca = Date.now();
  }
  document.body.addEventListener('htmx:afterSwap', marcarTroca);
  document.body.addEventListener('htmx:oobAfterSwap', marcarTroca);
  document.addEventListener('submit', function (e) {
    var f = e.target;
    if (f && f.classList && f.classList.contains('apagar') && Date.now() - ultimaTroca < 700) {
      e.preventDefault();
      e.stopPropagation();
    }
  }, true);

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
