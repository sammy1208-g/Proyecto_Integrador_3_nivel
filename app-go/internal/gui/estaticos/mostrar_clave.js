// Muestra u oculta lo que se escribe en el campo de contraseña.
// Sin este archivo la contraseña sigue oculta; la casilla solo ayuda a revisar lo escrito.
(function () {
  var casilla = document.getElementById("ver-clave");
  var campo = document.getElementById("clave");
  if (!casilla || !campo) {
    return;
  }
  casilla.addEventListener("change", function () {
    campo.type = casilla.checked ? "text" : "password";
  });
})();
