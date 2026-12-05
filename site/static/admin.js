// Botão "Copiar": copia o texto do atributo data-copiar para a área de transferência.
document.addEventListener("click", function (e) {
  var b = e.target.closest("[data-copiar]");
  if (!b || !navigator.clipboard) return;
  navigator.clipboard.writeText(b.getAttribute("data-copiar")).then(function () {
    b.textContent = "Copiado";
  });
});
