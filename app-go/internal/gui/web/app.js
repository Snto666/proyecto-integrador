"use strict";

const PATRON_USUARIO = /^[a-z0-9._-]{3,32}$/;
const MAX_MENSAJE = 1000;

const estado = { usuario: null, eventos: null };

const $ = (id) => document.getElementById(id);

function mostrarAlerta(tipo, texto) {
  const alerta = $("alerta");
  alerta.className = "alerta " + tipo;
  const prefijo = tipo === "error" ? "Error: " : tipo === "exito" ? "Listo: " : "Aviso: ";
  $("alerta-texto").textContent = prefijo + texto;
  alerta.hidden = false;
}

function ocultarAlerta() {
  $("alerta").hidden = true;
}

function marcarInvalido(campo, invalido) {
  if (invalido) {
    campo.setAttribute("aria-invalid", "true");
    campo.focus();
  } else {
    campo.removeAttribute("aria-invalid");
  }
}

function mostrarPantalla(nombre) {
  document.querySelectorAll(".pantalla").forEach((s) => { s.hidden = s.id !== "pantalla-" + nombre; });
  document.querySelectorAll(".boton-menu").forEach((b) => {
    if (b.dataset.pantalla === nombre) b.setAttribute("aria-current", "page");
    else b.removeAttribute("aria-current");
  });
  const titulo = document.querySelector("#pantalla-" + nombre + " h2");
  if (titulo) titulo.focus();
}

// Llama a la aplicación local. Nunca lanza excepciones: devuelve {ok, cuerpo}.
async function llamar(metodo, ruta, cuerpo) {
  const opciones = { method: metodo, headers: {}, credentials: "same-origin" };
  if (cuerpo !== undefined) {
    opciones.headers["Content-Type"] = "application/json";
    opciones.body = JSON.stringify(cuerpo);
  }
  let respuesta;
  try {
    respuesta = await fetch(ruta, opciones);
  } catch (e) {
    return { ok: false, cuerpo: { tipo: "servidor_caido", mensaje: "La aplicación local no responde. Revise que el programa de la interfaz siga abierto." } };
  }
  let datos = {};
  try {
    datos = await respuesta.json();
  } catch (e) {
    datos = { tipo: "interno", mensaje: "Respuesta inesperada de la aplicación." };
  }
  return { ok: respuesta.ok, cuerpo: datos };
}

// Muestra el error y, si la sesión venció, vuelve a la pantalla de inicio de sesión.
function manejarError(cuerpo) {
  mostrarAlerta("error", cuerpo.mensaje || "Ocurrió un error.");
  if (cuerpo.tipo === "sesion_vencida") {
    salirDeLaSesion();
  }
}

// Mientras espera, deshabilita el botón y, si tarda más de un segundo, avisa que sigue conectando.
async function conBotonOcupado(boton, accion) {
  boton.disabled = true;
  const aviso = setTimeout(() => mostrarAlerta("info", "Conectando con el servidor, espere un momento."), 1000);
  try {
    await accion();
  } finally {
    clearTimeout(aviso);
    boton.disabled = false;
  }
}

function entrarALaSesion(usuario) {
  estado.usuario = usuario;
  $("texto-usuario").textContent = usuario.nombreUsuario + " (" + usuario.rol + ")";
  $("datos-usuario").hidden = false;
  $("menu").hidden = false;
  $("item-menu-sesiones").hidden = !usuario.esAdmin;
  abrirEventos();
  mostrarPantalla("enviar");
}

function salirDeLaSesion() {
  estado.usuario = null;
  cerrarEventos();
  $("datos-usuario").hidden = true;
  $("menu").hidden = true;
  $("form-login").reset();
  $("lista-historial").replaceChildren();
  $("lista-vivo").replaceChildren();
  $("tabla-sesiones").replaceChildren();
  mostrarPantalla("login");
}

function elementoMensaje(m) {
  const li = document.createElement("li");
  const meta = document.createElement("span");
  meta.className = "meta";
  meta.textContent = "De " + m.de + " para " + m.para + " · " + m.hora;
  const texto = document.createElement("p");
  texto.textContent = m.texto;
  if (m.alterado) texto.className = "alterado";
  li.append(meta, texto);
  return li;
}

function abrirEventos() {
  cerrarEventos();
  const fuente = new EventSource("/gui/eventos");
  estado.eventos = fuente;
  fuente.addEventListener("conectado", () => {
    $("estado-canal").textContent = "conectado";
  });
  fuente.addEventListener("mensaje", (ev) => {
    const m = JSON.parse(ev.data);
    $("lista-vivo").append(elementoMensaje(m));
    mostrarAlerta("info", "Nuevo mensaje de " + m.de + ". Está en Mensajes en vivo.");
  });
  fuente.addEventListener("aviso", (ev) => {
    const a = JSON.parse(ev.data);
    $("estado-canal").textContent = "desconectado";
    manejarError(a);
  });
  fuente.onerror = () => {
    $("estado-canal").textContent = "desconectado";
  };
}

function cerrarEventos() {
  if (estado.eventos) {
    estado.eventos.close();
    estado.eventos = null;
  }
  $("estado-canal").textContent = "desconectado";
}

$("form-login").addEventListener("submit", (ev) => {
  ev.preventDefault();
  const usuario = $("login-usuario");
  const clave = $("login-contrasena");
  usuario.value = usuario.value.trim();
  marcarInvalido(clave, false);
  if (!PATRON_USUARIO.test(usuario.value)) {
    mostrarAlerta("error", "Dato inválido: el usuario debe tener de 3 a 32 caracteres (minúsculas, números, punto, guion o guion bajo).");
    marcarInvalido(usuario, true);
    return;
  }
  marcarInvalido(usuario, false);
  if (clave.value === "") {
    mostrarAlerta("error", "Dato inválido: escriba la contraseña.");
    marcarInvalido(clave, true);
    return;
  }
  conBotonOcupado(ev.submitter || ev.target.querySelector("button"), async () => {
    const r = await llamar("POST", "/gui/login", { usuario: usuario.value, contrasena: clave.value });
    clave.value = "";
    if (!r.ok) {
      manejarError(r.cuerpo);
      clave.focus();
      return;
    }
    mostrarAlerta("exito", r.cuerpo.mensaje);
    entrarALaSesion(r.cuerpo.datos);
  });
});

$("enviar-contenido").addEventListener("input", (ev) => {
  $("enviar-contador").textContent = [...ev.target.value].length + " de " + MAX_MENSAJE + " caracteres";
});

$("form-enviar").addEventListener("submit", (ev) => {
  ev.preventDefault();
  const para = $("enviar-para");
  const contenido = $("enviar-contenido");
  para.value = para.value.trim();
  marcarInvalido(contenido, false);
  if (!PATRON_USUARIO.test(para.value)) {
    mostrarAlerta("error", "Dato inválido: escriba un nombre de usuario válido como destinatario.");
    marcarInvalido(para, true);
    return;
  }
  marcarInvalido(para, false);
  const largo = [...contenido.value].length;
  if (contenido.value.trim() === "" || largo > MAX_MENSAJE) {
    mostrarAlerta("error", "Dato inválido: el mensaje debe tener entre 1 y " + MAX_MENSAJE + " caracteres.");
    marcarInvalido(contenido, true);
    return;
  }
  conBotonOcupado(ev.submitter || ev.target.querySelector("button"), async () => {
    const r = await llamar("POST", "/gui/mensajes", { para: para.value, contenido: contenido.value });
    if (!r.ok) {
      manejarError(r.cuerpo);
      return;
    }
    mostrarAlerta("exito", r.cuerpo.mensaje);
    contenido.value = "";
    $("enviar-contador").textContent = "0 de " + MAX_MENSAJE + " caracteres";
    contenido.focus();
  });
});

$("form-historial").addEventListener("submit", (ev) => {
  ev.preventDefault();
  const con = $("historial-con");
  con.value = con.value.trim();
  if (!PATRON_USUARIO.test(con.value)) {
    mostrarAlerta("error", "Dato inválido: escriba un nombre de usuario válido.");
    marcarInvalido(con, true);
    return;
  }
  marcarInvalido(con, false);
  conBotonOcupado(ev.submitter || ev.target.querySelector("button"), async () => {
    const r = await llamar("GET", "/gui/historial?con=" + encodeURIComponent(con.value));
    if (!r.ok) {
      manejarError(r.cuerpo);
      return;
    }
    $("lista-historial").replaceChildren(...r.cuerpo.datos.map(elementoMensaje));
    mostrarAlerta("exito", r.cuerpo.mensaje);
  });
});

$("boton-pendientes").addEventListener("click", (ev) => {
  conBotonOcupado(ev.currentTarget, async () => {
    const r = await llamar("GET", "/gui/pendientes");
    if (!r.ok) {
      manejarError(r.cuerpo);
      return;
    }
    r.cuerpo.datos.forEach((m) => $("lista-vivo").append(elementoMensaje(m)));
    mostrarAlerta("exito", r.cuerpo.mensaje);
  });
});

function celda(valor) {
  const td = document.createElement("td");
  td.textContent = valor === undefined || valor === null ? "-" : String(valor);
  return td;
}

async function cargarSesiones(boton) {
  await conBotonOcupado(boton, async () => {
    const r = await llamar("GET", "/gui/sesiones");
    if (!r.ok) {
      manejarError(r.cuerpo);
      return;
    }
    const filas = r.cuerpo.datos.map((s) => {
      const tr = document.createElement("tr");
      tr.append(celda(s.usuario), celda(s.inicio), celda(s.origen));
      return tr;
    });
    $("tabla-sesiones").replaceChildren(...filas);
    mostrarAlerta("exito", r.cuerpo.mensaje);
  });
}

$("boton-actualizar-sesiones").addEventListener("click", (ev) => cargarSesiones(ev.currentTarget));

$("form-cerrar-de").addEventListener("submit", (ev) => {
  ev.preventDefault();
  const campo = $("cerrar-de-usuario");
  campo.value = campo.value.trim();
  if (!PATRON_USUARIO.test(campo.value)) {
    mostrarAlerta("error", "Dato inválido: escriba un nombre de usuario válido.");
    marcarInvalido(campo, true);
    return;
  }
  marcarInvalido(campo, false);
  const boton = ev.submitter || ev.target.querySelector("button");
  conBotonOcupado(boton, async () => {
    const r = await llamar("DELETE", "/gui/sesiones/" + encodeURIComponent(campo.value));
    if (!r.ok) {
      manejarError(r.cuerpo);
      return;
    }
    mostrarAlerta("exito", r.cuerpo.mensaje);
    campo.value = "";
  });
});

document.querySelectorAll(".boton-menu").forEach((b) => {
  b.addEventListener("click", () => {
    ocultarAlerta();
    mostrarPantalla(b.dataset.pantalla);
    if (b.dataset.pantalla === "sesiones") cargarSesiones($("boton-actualizar-sesiones"));
  });
});

$("boton-cerrar-aviso").addEventListener("click", ocultarAlerta);

$("boton-cerrar-sesion").addEventListener("click", (ev) => {
  conBotonOcupado(ev.currentTarget, async () => {
    cerrarEventos();
    const r = await llamar("POST", "/gui/logout");
    salirDeLaSesion();
    if (r.ok) mostrarAlerta("exito", r.cuerpo.mensaje);
    else mostrarAlerta("info", "Sesión cerrada en este equipo.");
  });
});

document.addEventListener("keydown", (ev) => {
  if (ev.key === "Escape" && !$("alerta").hidden) ocultarAlerta();
});

(async () => {
  const r = await llamar("GET", "/gui/estado");
  if (r.ok) entrarALaSesion(r.cuerpo.datos);
  else mostrarPantalla("login");
})();
