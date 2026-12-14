"use strict";
// Chat Seguro · Grupo 11 — interfaz web local. Todo el texto que viene del servidor se
// muestra con textContent (nunca como HTML) y no se usa ningún recurso de internet.

const PATRON_USUARIO = /^[a-z0-9._-]{3,32}$/;
const MAX_MENSAJE = 1000;
const TITULO_BASE = "Chat Seguro · Grupo 11";
const TEXTO_CONECTANDO = "Conectando con el servidor, espere un momento.";
const ESPERAS_RECONEXION = [1500, 3000, 6000, 10000];
const PRECARGA_HISTORIALES = 6;

const estado = {
  usuario: null,
  eventos: null,
  reintentos: 0,
  temporizadorReconexion: null,
  conversaciones: new Map(), // nombre -> {nombre, mensajes, cargado, noLeidos, enviados}
  orden: [],                 // nombres, el más reciente primero
  activa: null,
  vista: "inicio",
  temporizadorAdmin: null,
  sonido: true,
  audio: null,
};

const $ = (id) => document.getElementById(id);

/* ======================= Utilidades ======================= */

function guardarPref(clave, valor) {
  try { localStorage.setItem("chatseguro." + clave, valor); } catch (e) { /* modo privado */ }
}
function leerPref(clave) {
  try { return localStorage.getItem("chatseguro." + clave); } catch (e) { return null; }
}

function icono(nombre) {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("aria-hidden", "true");
  const use = document.createElementNS("http://www.w3.org/2000/svg", "use");
  use.setAttribute("href", "#i-" + nombre);
  svg.append(use);
  return svg;
}

function el(etiqueta, clase, texto) {
  const e = document.createElement(etiqueta);
  if (clase) e.className = clase;
  if (texto !== undefined) e.textContent = texto;
  return e;
}

function iniciales(nombre) {
  const partes = String(nombre).split(/[._\-\s]+/).filter(Boolean);
  if (partes.length >= 2) return (partes[0][0] + partes[1][0]).toUpperCase();
  return String(nombre).slice(0, 1).toUpperCase();
}

function colorDe(nombre) {
  let h = 0;
  for (const c of String(nombre)) h = (h * 31 + c.codePointAt(0)) >>> 0;
  return String(h % 7);
}

function pintarAvatar(nodo, nombre) {
  nodo.textContent = iniciales(nombre);
  nodo.dataset.color = colorDe(nombre);
}

function avatar(nombre) {
  const a = el("span", "avatar");
  a.setAttribute("aria-hidden", "true");
  pintarAvatar(a, nombre);
  return a;
}

const dos = (n) => String(n).padStart(2, "0");
function fechaTexto(d) { return dos(d.getDate()) + "/" + dos(d.getMonth() + 1) + "/" + d.getFullYear(); }
function horaAhora() { const d = new Date(); return fechaTexto(d) + " " + dos(d.getHours()) + ":" + dos(d.getMinutes()); }

// El servidor envía la hora como "dd/mm/aaaa HH:MM".
function partirHora(hora) {
  const [fecha = "", hhmm = ""] = String(hora || "").split(" ");
  return { fecha, hhmm };
}

function etiquetaDia(fecha) {
  const hoy = new Date();
  if (fecha === fechaTexto(hoy)) return "Hoy";
  const ayer = new Date(hoy.getTime() - 86400000);
  if (fecha === fechaTexto(ayer)) return "Ayer";
  return fecha;
}

function haceCuanto(segundos) {
  const s = Math.max(0, Math.round(Date.now() / 1000 - segundos));
  if (s < 60) return "hace un momento";
  const m = Math.round(s / 60);
  if (m < 60) return "hace " + m + " min";
  const h = Math.floor(m / 60);
  return "hace " + h + " h " + (m % 60) + " min";
}

/* ======================= Preferencias: tema, presentación, sonido ======================= */

function aplicarTema(tema) {
  document.documentElement.dataset.tema = tema;
  const oscuro = tema === "oscuro";
  document.querySelectorAll('[data-accion="tema"]').forEach((b) => {
    b.querySelector("use").setAttribute("href", oscuro ? "#i-sol" : "#i-luna");
    const texto = oscuro ? "Tema claro" : "Tema oscuro";
    const span = b.querySelector("span");
    if (span) span.textContent = texto;
    else b.setAttribute("aria-label", "Cambiar a " + texto.toLowerCase());
  });
  guardarPref("tema", tema);
}

function aplicarPresentacion(activo) {
  document.documentElement.classList.toggle("presentacion", activo);
  document.querySelectorAll('[data-accion="presentacion"]').forEach((b) => b.setAttribute("aria-pressed", String(activo)));
  guardarPref("presentacion", activo ? "1" : "0");
}

function aplicarSonido(activo) {
  estado.sonido = activo;
  const b = $("boton-sonido");
  b.setAttribute("aria-pressed", String(activo));
  b.querySelector("use").setAttribute("href", activo ? "#i-campana" : "#i-campana-no");
  guardarPref("sonido", activo ? "1" : "0");
}

function prepararAudio() {
  if (estado.audio || !window.AudioContext) return;
  try { estado.audio = new AudioContext(); } catch (e) { estado.audio = null; }
}

// Dos tonos cortos generados en el navegador (no se descarga ningún archivo).
function sonar() {
  if (!estado.sonido || !estado.audio) return;
  const ctx = estado.audio;
  if (ctx.state === "suspended") ctx.resume();
  const t = ctx.currentTime;
  [[880, 0], [1320, 0.12]].forEach(([frecuencia, inicio]) => {
    const osc = ctx.createOscillator();
    const vol = ctx.createGain();
    osc.type = "sine";
    osc.frequency.value = frecuencia;
    vol.gain.setValueAtTime(0.0001, t + inicio);
    vol.gain.exponentialRampToValueAtTime(0.12, t + inicio + 0.02);
    vol.gain.exponentialRampToValueAtTime(0.0001, t + inicio + 0.16);
    osc.connect(vol).connect(ctx.destination);
    osc.start(t + inicio);
    osc.stop(t + inicio + 0.18);
  });
}

/* ======================= Avisos y errores ======================= */

function avisar(tipo, texto, opciones = {}) {
  const caja = el("div", "aviso " + tipo);
  if (opciones.de) caja.dataset.de = opciones.de;
  if (opciones.remitente) caja.append(avatar(opciones.remitente));
  else caja.append(icono(tipo === "exito" ? "check" : "info"));
  const cuerpo = el("div");
  cuerpo.style.flex = "1";
  const p = el("p", "", texto);
  cuerpo.append(p);
  if (opciones.accion) {
    const ver = el("button", "boton-ver", opciones.accion.texto);
    ver.type = "button";
    ver.addEventListener("click", () => { quitarAviso(caja); opciones.accion.hacer(); });
    cuerpo.append(ver);
  }
  const cerrar = el("button", "boton-icono");
  cerrar.type = "button";
  cerrar.setAttribute("aria-label", "Cerrar aviso");
  cerrar.append(icono("x"));
  cerrar.addEventListener("click", () => quitarAviso(caja));
  caja.append(cuerpo, cerrar);
  const zona = $("avisos");
  zona.append(caja);
  while (zona.children.length > 3) zona.firstElementChild.remove();
  if (opciones.duracion !== 0) setTimeout(() => quitarAviso(caja), opciones.duracion || 4500);
  return caja;
}

// Anuncio solo para lectores de pantalla (sin aviso visual).
function anunciar(texto) {
  const zona = $("anunciador");
  zona.textContent = "";
  setTimeout(() => { zona.textContent = texto; }, 60);
}

function quitarAviso(caja) {
  if (!caja || !caja.isConnected || caja.classList.contains("saliendo")) return;
  caja.classList.add("saliendo");
  setTimeout(() => caja.remove(), 220);
}

// Traduce el error de la aplicación a un título corto y un texto claro.
function describirError(cuerpo, codigo) {
  const texto = cuerpo.mensaje || "Ocurrió un error.";
  if (codigo === 429) {
    return { titulo: "Demasiadas solicitudes (429)", texto: "Se superó el límite de peticiones por minuto. Espere un minuto y vuelva a intentar.", clase: "bloqueo" };
  }
  switch (cuerpo.tipo) {
    case "credenciales":
      return { titulo: "Usuario o contraseña incorrectos", texto: "Revise los datos e intente de nuevo. Tras 5 intentos fallidos la cuenta se bloquea.", clase: "error" };
    case "cuenta_bloqueada":
      return { titulo: "Cuenta bloqueada (423)", texto: texto, clase: "bloqueo" };
    case "permiso":
      return { titulo: "Acceso denegado (403)", texto: texto, clase: "error" };
    case "fastapi_caido":
      return { titulo: "Autenticación no disponible (503)", texto: texto, clase: "error" };
    case "servidor_caido":
      return { titulo: "Sin conexión con el servidor", texto: texto, clase: "error" };
    case "sesion_vencida":
      return { titulo: "Tu sesión terminó", texto: texto, clase: "info" };
    case "dato_invalido":
      return { titulo: "Revise los datos", texto: texto, clase: "error" };
    default:
      return { titulo: "No se pudo completar", texto: texto, clase: "error" };
  }
}

function mostrarErrorLogin(info) {
  const caja = $("login-error");
  caja.className = "caja-error" + (info.clase === "error" ? "" : " " + info.clase);
  caja.querySelector("use").setAttribute("href", info.clase === "info" ? "#i-info" : info.clase === "bloqueo" ? "#i-candado" : "#i-alerta");
  $("login-error-titulo").textContent = info.titulo;
  $("login-error-texto").textContent = info.texto;
  caja.hidden = false;
  // Reinicia la animación para que se note un segundo intento fallido.
  caja.style.animation = "none";
  void caja.offsetWidth;
  caja.style.animation = "";
}

function mostrarAlerta(info) {
  const alerta = $("alerta");
  alerta.className = "alerta " + info.clase;
  alerta.querySelector(".alerta-icono use").setAttribute("href", info.clase === "bloqueo" ? "#i-candado" : info.clase === "info" ? "#i-info" : "#i-alerta");
  $("alerta-titulo").textContent = info.titulo;
  $("alerta-texto").textContent = info.texto;
  alerta.hidden = false;
}

function ocultarAlerta() { $("alerta").hidden = true; }

// Muestra el error donde corresponde y, si la sesión venció, vuelve al inicio de sesión.
function manejarError(cuerpo, codigo) {
  const info = describirError(cuerpo, codigo);
  if (cuerpo.tipo === "sesion_vencida") {
    salirDeLaSesion(info);
    return;
  }
  if (!estado.usuario) mostrarErrorLogin(info);
  else mostrarAlerta(info);
}

function marcarInvalido(campo, invalido) {
  if (invalido) {
    campo.setAttribute("aria-invalid", "true");
    campo.focus();
  } else {
    campo.removeAttribute("aria-invalid");
  }
}

/* ======================= Llamadas a la aplicación local ======================= */

// Nunca lanza excepciones: devuelve {ok, codigo, cuerpo}.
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
    return { ok: false, codigo: 0, cuerpo: { tipo: "servidor_caido", mensaje: "La aplicación local no responde. Revise que el programa de la interfaz siga abierto." } };
  }
  let datos = {};
  try {
    datos = await respuesta.json();
  } catch (e) {
    datos = { tipo: "interno", mensaje: "Respuesta inesperada de la aplicación." };
  }
  return { ok: respuesta.ok, codigo: respuesta.status, cuerpo: datos };
}

// Mientras espera, deshabilita el botón y, si tarda más de un segundo, avisa que sigue conectando.
async function conBotonOcupado(boton, accion) {
  boton.disabled = true;
  boton.classList.add("ocupado");
  boton.setAttribute("aria-busy", "true");
  let aviso = null;
  const temporizador = setTimeout(() => {
    $("barra-carga").hidden = false;
    aviso = avisar("info", TEXTO_CONECTANDO, { duracion: 0 });
  }, 1000);
  try {
    await accion();
  } finally {
    clearTimeout(temporizador);
    quitarAviso(aviso);
    $("barra-carga").hidden = true;
    boton.disabled = false;
    boton.classList.remove("ocupado");
    boton.removeAttribute("aria-busy");
  }
}

/* ======================= Sesión ======================= */

function entrarALaSesion(usuario) {
  estado.usuario = usuario;
  const nombre = usuario.nombreUsuario;
  $("texto-usuario").textContent = nombre;
  $("inicio-nombre").textContent = nombre;
  pintarAvatar($("yo-avatar"), nombre);
  const rol = $("yo-rol");
  rol.textContent = usuario.esAdmin ? "Administrador" : "Empleado";
  rol.classList.toggle("es-admin", !!usuario.esAdmin);
  $("candado-admin").toggleAttribute("hidden", !!usuario.esAdmin);
  $("login-error").hidden = true;

  cargarContactos();
  $("vista-login").hidden = true;
  $("vista-app").hidden = false;
  document.querySelector(".saltar").setAttribute("href", "#principal");
  pintarContactos();
  mostrarPantalla("inicio");
  abrirEventos();
  cargarPendientes(null);
  precargarHistoriales();
}

function salirDeLaSesion(info) {
  estado.usuario = null;
  cerrarEventos();
  detenerAutoAdmin();
  estado.conversaciones.clear();
  estado.orden = [];
  estado.activa = null;
  ocultarAlerta();
  $("form-login").reset();
  $("lista-historial").replaceChildren();
  $("tabla-sesiones").replaceChildren();
  $("vista-app").hidden = true;
  $("vista-app").classList.remove("con-chat");
  $("vista-login").hidden = false;
  document.querySelector(".saltar").setAttribute("href", "#principal-login");
  document.title = TITULO_BASE;
  if (info) mostrarErrorLogin(info);
  else $("login-error").hidden = true;
  $("login-usuario").focus();
}

/* ======================= Conversaciones ======================= */

function claveContactos() { return "contactos." + estado.usuario.nombreUsuario; }

// Solo se recuerdan los NOMBRES de los contactos en este equipo, nunca el texto de los mensajes.
function cargarContactos() {
  estado.conversaciones.clear();
  estado.orden = [];
  let nombres = [];
  try { nombres = JSON.parse(leerPref(claveContactos()) || "[]"); } catch (e) { nombres = []; }
  nombres.filter((n) => PATRON_USUARIO.test(n)).forEach((n) => conversacion(n));
}

function guardarContactos() {
  guardarPref(claveContactos(), JSON.stringify(estado.orden.slice(0, 30)));
}

function conversacion(nombre) {
  let c = estado.conversaciones.get(nombre);
  if (!c) {
    c = { nombre, mensajes: [], cargado: false, noLeidos: 0, enviados: [] };
    estado.conversaciones.set(nombre, c);
    estado.orden.push(nombre);
  }
  return c;
}

function subirAlInicio(nombre) {
  estado.orden = [nombre, ...estado.orden.filter((n) => n !== nombre)];
  guardarContactos();
}

function totalNoLeidos() {
  let t = 0;
  estado.conversaciones.forEach((c) => { t += c.noLeidos; });
  return t;
}

function actualizarTitulo() {
  const t = totalNoLeidos();
  document.title = t > 0 ? "(" + t + ") " + TITULO_BASE : TITULO_BASE;
}

function pintarContactos() {
  const lista = $("lista-contactos");
  const items = estado.orden.map((nombre) => {
    const c = estado.conversaciones.get(nombre);
    const li = el("li");
    const b = el("button", "contacto" + (c.noLeidos ? " tiene-nuevos" : ""));
    b.type = "button";
    b.dataset.nombre = nombre;
    if (estado.activa === nombre && estado.vista === "chat") b.setAttribute("aria-current", "true");
    const ultimo = c.mensajes[c.mensajes.length - 1];
    const textos = el("span", "contacto-textos");
    textos.append(el("span", "contacto-nombre", nombre));
    let vista = "Abrir conversación";
    if (ultimo) vista = (ultimo.de === estado.usuario.nombreUsuario ? "Tú: " : "") + (ultimo.alterado ? "Mensaje alterado" : ultimo.texto);
    textos.append(el("span", "contacto-vista", vista));
    const lado = el("span", "contacto-lado");
    lado.append(el("span", "contacto-hora", ultimo ? partirHora(ultimo.hora).hhmm : ""));
    if (c.noLeidos) {
      const n = el("span", "no-leidos", String(c.noLeidos));
      n.setAttribute("aria-hidden", "true");
      lado.append(n);
      b.append(el("span", "solo-lector", c.noLeidos === 1 ? ", 1 mensaje nuevo" : ", " + c.noLeidos + " mensajes nuevos"));
    }
    b.prepend(avatar(nombre), textos, lado);
    b.addEventListener("click", () => abrirConversacion(nombre));
    li.append(b);
    return li;
  });
  lista.replaceChildren(...items);
  $("contactos-vacio").hidden = items.length > 0;
  actualizarTitulo();
}

function abrirConversacion(nombre, opciones = {}) {
  const c = conversacion(nombre);
  estado.activa = nombre;
  c.noLeidos = 0;
  $("titulo-chat").textContent = nombre;
  $("redactor-para").textContent = nombre;
  $("enviar-para").value = nombre;
  pintarAvatar($("chat-avatar"), nombre);
  mostrarPantalla("chat", { sinFoco: true });
  pintarChat();
  pintarContactos();
  if (!opciones.sinFoco) $("enviar-contenido").focus();
  document.querySelectorAll("#avisos .aviso").forEach((a) => { if (a.dataset.de === nombre) quitarAviso(a); });
  if (!c.cargado) cargarHistorial(nombre, null);
}

// Crea el elemento de un mensaje. "mio" = lo envió el usuario de esta sesión.
function elementoMensaje(m) {
  const yo = estado.usuario ? estado.usuario.nombreUsuario : "";
  const mio = m.de === yo;
  const li = el("div", "burbuja " + (mio ? "mio" : "otro") + (m.alterado ? " alterado" : "") + (m.nuevo ? " nuevo" : ""));
  li.append(el("span", "solo-lector", (mio ? "Tú" : m.de) + " escribió:"));
  const texto = el("p", "texto");
  if (m.alterado) texto.append(icono("alerta"), document.createTextNode(" "));
  texto.append(document.createTextNode(m.texto));
  li.append(texto);
  const meta = el("span", "meta");
  meta.append(document.createTextNode(partirHora(m.hora).hhmm));
  if (mio && m.estado === "enviando") {
    meta.append(document.createTextNode(" · Enviando…"));
  } else if (mio && m.estado === "vivo") {
    meta.classList.add("en-vivo");
    meta.append(icono("check2"), document.createTextNode("Entregado en vivo"));
  } else if (mio && m.estado === "guardado") {
    meta.classList.add("guardado");
    meta.append(icono("reloj"), document.createTextNode("Guardado · lo verá al conectarse"));
  }
  if (m.nuevo && !mio) {
    const n = el("span", "etiqueta-nuevo", "Nuevo");
    meta.append(n);
  }
  li.append(meta);
  return li;
}

function agregarAlLog(lista, m) {
  const { fecha } = partirHora(m.hora);
  if (fecha && lista.dataset.ultimaFecha !== fecha) {
    const sep = el("div", "separador", etiquetaDia(fecha));
    lista.append(sep);
    lista.dataset.ultimaFecha = fecha;
  }
  const nodo = elementoMensaje(m);
  lista.append(nodo);
  return nodo;
}

function pintarChat() {
  const c = estado.conversaciones.get(estado.activa);
  const lista = $("lista-historial");
  lista.setAttribute("aria-live", "off"); // no releer toda la conversación al redibujar
  lista.replaceChildren();
  delete lista.dataset.ultimaFecha;
  if (c) c.mensajes.forEach((m) => agregarAlLog(lista, m));
  const vacio = !c || c.mensajes.length === 0;
  $("chat-vacio").hidden = !vacio || !c.cargado;
  lista.hidden = vacio && c && c.cargado;
  bajarAlFinal(false);
  setTimeout(() => lista.setAttribute("aria-live", "polite"), 50);
}

function bajarAlFinal(suave) {
  const lista = $("lista-historial");
  lista.style.scrollBehavior = suave ? "smooth" : "auto";
  lista.scrollTop = lista.scrollHeight;
}

// Agrega un mensaje recibido (en vivo o pendiente) a su conversación.
function recibirMensaje(m, origen) {
  const yo = estado.usuario.nombreUsuario;
  const otro = m.de === yo ? m.para : m.de;
  const c = conversacion(otro);
  if (m.id && c.mensajes.some((x) => x.id === m.id)) return;
  const abierta = estado.vista === "chat" && estado.activa === otro;
  const msg = Object.assign({}, m, { nuevo: true });
  c.mensajes.push(msg);
  setTimeout(() => { msg.nuevo = false; c.mensajes.forEach((x) => { if (x.id && x.id === msg.id) x.nuevo = false; }); }, 4000);
  subirAlInicio(otro);
  if (abierta) {
    $("chat-vacio").hidden = true;
    $("lista-historial").hidden = false;
    agregarAlLog($("lista-historial"), msg);
    bajarAlFinal(true);
    if (document.hidden) c.noLeidos++;
  } else {
    c.noLeidos++;
  }
  pintarContactos();
  if (origen === "vivo" && m.de !== yo) {
    sonar();
    if (!abierta) {
      avisar("mensaje", m.de + ": " + (m.alterado ? "mensaje alterado" : m.texto.slice(0, 90)), {
        remitente: m.de,
        de: otro,
        accion: { texto: "Ver conversación", hacer: () => abrirConversacion(otro) },
        duracion: 7000,
      });
    }
  }
}

// Trae el historial del servidor y conserva los datos que solo conoce esta pantalla.
async function cargarHistorial(nombre, boton) {
  const c = conversacion(nombre);
  const hacer = async () => {
    const r = await llamar("GET", "/gui/historial?con=" + encodeURIComponent(nombre));
    if (!r.ok) {
      if (boton || estado.activa === nombre) manejarError(r.cuerpo, r.codigo);
      return;
    }
    const recientes = new Set(c.mensajes.filter((m) => m.nuevo && m.id).map((m) => m.id));
    const delServidor = (r.cuerpo.datos || []).map((m) => Object.assign({}, m, recientes.has(m.id) ? { nuevo: true } : {}));
    const ids = new Set(delServidor.map((m) => m.id));
    const extra = c.mensajes.filter((m) => m.id && !ids.has(m.id));
    // Recupera el estado de entrega de lo que se envió en esta sesión.
    const yo = estado.usuario ? estado.usuario.nombreUsuario : "";
    const pendientesDeEstado = c.enviados.slice();
    for (let i = delServidor.length - 1; i >= 0 && pendientesDeEstado.length; i--) {
      const m = delServidor[i];
      if (m.de !== yo) continue;
      const j = pendientesDeEstado.map((e) => e.texto).lastIndexOf(m.texto);
      if (j >= 0) { m.estado = pendientesDeEstado[j].estado; pendientesDeEstado.splice(j, 1); }
    }
    c.mensajes = delServidor.concat(extra);
    c.cargado = true;
    if (estado.activa === nombre && estado.vista === "chat") pintarChat();
    pintarContactos();
    if (boton) avisar("exito", r.cuerpo.mensaje, { duracion: 3000 });
  };
  if (boton) await conBotonOcupado(boton, hacer);
  else await hacer();
}

async function precargarHistoriales() {
  for (const nombre of estado.orden.slice(0, PRECARGA_HISTORIALES)) {
    if (!estado.usuario) return;
    const c = estado.conversaciones.get(nombre);
    if (c && !c.cargado) await cargarHistorial(nombre, null);
  }
}

// Pendientes: lo que llegó mientras el usuario no tenía el canal en vivo abierto.
async function cargarPendientes(boton) {
  const hacer = async () => {
    const r = await llamar("GET", "/gui/pendientes");
    if (!r.ok) {
      if (boton) manejarError(r.cuerpo, r.codigo);
      else if (r.cuerpo.tipo === "sesion_vencida") manejarError(r.cuerpo, r.codigo);
      return;
    }
    const lista = r.cuerpo.datos || [];
    lista.forEach((m) => recibirMensaje(m, "pendiente"));
    if (lista.length > 0) {
      sonar();
      const de = [...new Set(lista.map((m) => m.de))].join(", ");
      const texto = (lista.length === 1 ? "Tienes 1 mensaje pendiente que llegó" : "Tienes " + lista.length + " mensajes pendientes que llegaron") +
        " mientras no estabas (de " + de + ").";
      avisar("exito", texto, {
        de: lista[0].de === estado.usuario.nombreUsuario ? lista[0].para : lista[0].de,
        duracion: 9000,
        accion: lista.length ? { texto: "Abrir", hacer: () => abrirConversacion(lista[0].de === estado.usuario.nombreUsuario ? lista[0].para : lista[0].de) } : null,
      });
    } else if (boton) {
      avisar("exito", r.cuerpo.mensaje, { duracion: 3500 });
    }
  };
  if (boton) await conBotonOcupado(boton, hacer);
  else await hacer();
}

/* ======================= Pantallas ======================= */

function mostrarPantalla(nombre, opciones = {}) {
  estado.vista = nombre;
  document.querySelectorAll(".pantalla").forEach((s) => { s.hidden = s.id !== "pantalla-" + nombre; });
  $("vista-app").classList.toggle("con-chat", nombre !== "inicio");
  const admin = $("boton-admin");
  if (nombre === "sesiones" || nombre === "denegado") admin.setAttribute("aria-current", "page");
  else admin.removeAttribute("aria-current");
  if (nombre !== "sesiones") detenerAutoAdmin();
  if (nombre !== "chat") estado.activa = nombre === "inicio" ? null : estado.activa;
  if (estado.usuario) pintarContactos();
  if (!opciones.sinFoco) {
    const titulo = document.querySelector("#pantalla-" + nombre + " h2");
    if (titulo) titulo.focus();
  }
}

/* ======================= Canal en vivo ======================= */

function ponerEstadoCanal(valor) {
  const textos = { conectado: "En vivo", conectando: "Conectando…", desconectado: "Sin canal en vivo" };
  $("estado-vivo").dataset.estado = valor;
  $("estado-canal").textContent = textos[valor];
  $("estado-vivo").title = valor === "conectado" ? "Canal en vivo conectado: los mensajes llegan al instante" : textos[valor];
}

function abrirEventos() {
  cerrarEventos();
  ponerEstadoCanal("conectando");
  const fuente = new EventSource("/gui/eventos");
  estado.eventos = fuente;
  fuente.addEventListener("conectado", () => {
    if (estado.reintentos > 0) {
      avisar("exito", "Canal en vivo reconectado.", { duracion: 3000 });
      ocultarAlerta();
    }
    estado.reintentos = 0;
    ponerEstadoCanal("conectado");
  });
  fuente.addEventListener("mensaje", (ev) => {
    let m;
    try { m = JSON.parse(ev.data); } catch (e) { return; }
    recibirMensaje(m, "vivo");
  });
  fuente.addEventListener("aviso", (ev) => {
    let a = {};
    try { a = JSON.parse(ev.data); } catch (e) { a = { tipo: "interno", mensaje: "Aviso del canal en vivo." }; }
    cerrarEventos();
    if (a.tipo === "sesion_vencida") {
      salirDeLaSesion({ titulo: "Tu sesión fue cerrada", texto: "Un administrador cerró tu sesión o venció por inactividad. Inicia sesión de nuevo.", clase: "bloqueo" });
      return;
    }
    ponerEstadoCanal("desconectado");
    // Se reintenta enseguida: si un administrador cerró la sesión, el reintento lo detecta en un segundo.
    if (estado.reintentos >= 2) manejarError(a, 0);
    programarReconexion();
  });
  fuente.onerror = () => {
    if (!estado.usuario || estado.eventos !== fuente) return;
    ponerEstadoCanal(fuente.readyState === EventSource.CLOSED ? "desconectado" : "conectando");
    if (fuente.readyState === EventSource.CLOSED) {
      cerrarEventos();
      comprobarSesionLocal();
    }
  };
}

function programarReconexion() {
  clearTimeout(estado.temporizadorReconexion);
  const espera = ESPERAS_RECONEXION[Math.min(estado.reintentos, ESPERAS_RECONEXION.length - 1)];
  estado.reintentos++;
  estado.temporizadorReconexion = setTimeout(() => { if (estado.usuario) abrirEventos(); }, espera);
}

async function comprobarSesionLocal() {
  const r = await llamar("GET", "/gui/estado");
  if (!estado.usuario) return;
  if (!r.ok && r.cuerpo.tipo === "sesion_vencida") manejarError({ tipo: "sesion_vencida", mensaje: "Su sesión venció o fue cerrada. Inicie sesión de nuevo." }, 401);
  else programarReconexion();
}

function cerrarEventos() {
  clearTimeout(estado.temporizadorReconexion);
  if (estado.eventos) {
    estado.eventos.close();
    estado.eventos = null;
  }
  ponerEstadoCanal("desconectado");
}

/* ======================= Administración ======================= */

async function irAAdministracion() {
  ocultarAlerta();
  if (!estado.usuario.esAdmin) {
    // Se pide igual: la respuesta 403 es la que decide, no la pantalla.
    const boton = $("boton-admin");
    await conBotonOcupado(boton, async () => {
      const r = await llamar("GET", "/gui/sesiones");
      if (r.ok) { mostrarPantalla("sesiones"); pintarSesiones(r.cuerpo.datos); return; }
      if (r.cuerpo.tipo === "permiso" || r.codigo === 403) {
        $("denegado-texto").textContent = r.cuerpo.mensaje || "Esta operación es solo para administradores.";
        $("denegado-rol").textContent = "empleado";
        mostrarPantalla("denegado");
        return;
      }
      manejarError(r.cuerpo, r.codigo);
    });
    return;
  }
  mostrarPantalla("sesiones");
  await cargarSesiones($("boton-actualizar-sesiones"), false);
  iniciarAutoAdmin();
}

function iniciarAutoAdmin() {
  detenerAutoAdmin();
  estado.temporizadorAdmin = setInterval(() => {
    if (estado.vista === "sesiones" && !document.hidden) cargarSesiones(null, false);
  }, 15000);
}
function detenerAutoAdmin() {
  clearInterval(estado.temporizadorAdmin);
  estado.temporizadorAdmin = null;
}

function pintarSesiones(lista) {
  const yo = estado.usuario.nombreUsuario;
  const filas = (lista || []).slice().sort((a, b) => (b.inicio || 0) - (a.inicio || 0)).map((s) => {
    const tr = el("tr");
    const tdU = el("td");
    const cu = el("div", "celda-usuario");
    cu.append(avatar(s.usuario || "?"), el("span", "", s.usuario || "-"));
    if (s.usuario === yo) cu.append(el("span", "tu", "tú"));
    tdU.append(cu);
    const tdI = el("td");
    if (typeof s.inicio === "number") {
      const d = new Date(s.inicio * 1000);
      tdI.append(el("span", "", dos(d.getHours()) + ":" + dos(d.getMinutes())), el("span", "hace", haceCuanto(s.inicio)));
    } else {
      tdI.textContent = s.inicio === undefined || s.inicio === null ? "-" : String(s.inicio);
    }
    const tdO = el("td", "", s.origen === undefined || s.origen === null ? "-" : String(s.origen));
    const tdA = el("td");
    if (s.usuario && s.usuario !== yo) {
      const b = el("button", "boton peligro");
      b.type = "button";
      b.append(el("span", "giro"), el("span", "", "Cerrar sesión"));
      b.querySelector(".giro").setAttribute("aria-hidden", "true");
      b.setAttribute("aria-label", "Cerrar las sesiones de " + s.usuario);
      b.addEventListener("click", () => confirmarCierre(s.usuario, b, tr));
      tdA.append(b);
    }
    tr.append(tdU, tdI, tdO, tdA);
    return tr;
  });
  if (filas.length === 0) {
    const tr = el("tr", "vacia");
    const td = el("td", "", "No hay sesiones activas.");
    td.colSpan = 4;
    tr.append(td);
    filas.push(tr);
  }
  $("tabla-sesiones").replaceChildren(...filas);
  const usuarios = new Set((lista || []).map((s) => s.usuario));
  $("est-sesiones").textContent = String((lista || []).length);
  $("est-usuarios").textContent = String(usuarios.size);
  const d = new Date();
  $("est-hora").textContent = dos(d.getHours()) + ":" + dos(d.getMinutes()) + ":" + dos(d.getSeconds());
}

async function cargarSesiones(boton, conAviso) {
  const hacer = async () => {
    const r = await llamar("GET", "/gui/sesiones");
    if (!r.ok) {
      if (boton) manejarError(r.cuerpo, r.codigo);
      else if (r.cuerpo.tipo === "sesion_vencida") manejarError(r.cuerpo, r.codigo);
      return;
    }
    pintarSesiones(r.cuerpo.datos);
    if (conAviso) avisar("exito", r.cuerpo.mensaje, { duracion: 3000 });
  };
  if (boton) await conBotonOcupado(boton, hacer);
  else await hacer();
}

function confirmarCierre(usuario, boton, fila) {
  const d = $("dialogo-confirmar");
  $("confirmar-titulo").textContent = "¿Cerrar las sesiones de " + usuario + "?";
  $("confirmar-texto").textContent = usuario + " saldrá de inmediato en todos sus equipos y tendrá que volver a iniciar sesión.";
  d.returnValue = "";
  d.onclose = () => {
    if (d.returnValue === "si") cerrarSesionesDe(usuario, boton, fila);
    else if (boton) boton.focus();
  };
  d.showModal();
  $("confirmar-si").focus();
}

async function cerrarSesionesDe(usuario, boton, fila) {
  await conBotonOcupado(boton, async () => {
    const r = await llamar("DELETE", "/gui/sesiones/" + encodeURIComponent(usuario));
    if (!r.ok) {
      manejarError(r.cuerpo, r.codigo);
      return;
    }
    avisar("exito", r.cuerpo.mensaje, { duracion: 5000 });
    if (fila) fila.classList.add("saliendo");
    $("cerrar-de-usuario").value = "";
    setTimeout(() => cargarSesiones(null, false), 350);
  });
}

/* ======================= Eventos de la interfaz ======================= */

$("form-login").addEventListener("submit", (ev) => {
  ev.preventDefault();
  prepararAudio();
  const usuario = $("login-usuario");
  const clave = $("login-contrasena");
  usuario.value = usuario.value.trim();
  marcarInvalido(clave, false);
  if (!PATRON_USUARIO.test(usuario.value)) {
    mostrarErrorLogin({ titulo: "Dato inválido", texto: "El usuario debe tener de 3 a 32 caracteres (minúsculas, números, punto, guion o guion bajo).", clase: "error" });
    marcarInvalido(usuario, true);
    return;
  }
  marcarInvalido(usuario, false);
  if (clave.value === "") {
    mostrarErrorLogin({ titulo: "Dato inválido", texto: "Escriba la contraseña.", clase: "error" });
    marcarInvalido(clave, true);
    return;
  }
  $("login-error").hidden = true;
  conBotonOcupado($("boton-entrar"), async () => {
    const r = await llamar("POST", "/gui/login", { usuario: usuario.value, contrasena: clave.value });
    clave.value = "";
    if (!r.ok) {
      manejarError(r.cuerpo, r.codigo);
      clave.focus();
      return;
    }
    entrarALaSesion(r.cuerpo.datos);
    avisar("exito", r.cuerpo.mensaje, { duracion: 3500 });
  });
});

$("boton-ver-clave").addEventListener("click", (ev) => {
  const b = ev.currentTarget;
  const campo = $("login-contrasena");
  const ver = campo.type === "password";
  campo.type = ver ? "text" : "password";
  b.setAttribute("aria-pressed", String(ver));
  b.setAttribute("aria-label", ver ? "Ocultar contraseña" : "Mostrar contraseña");
  b.querySelector("use").setAttribute("href", ver ? "#i-ojo-no" : "#i-ojo");
  campo.focus();
});

["keydown", "keyup"].forEach((tipo) => $("login-contrasena").addEventListener(tipo, (ev) => {
  if (ev.getModifierState) $("aviso-mayus").hidden = !ev.getModifierState("CapsLock");
}));

const redactor = $("enviar-contenido");

function actualizarContador() {
  const largo = [...redactor.value].length;
  const cont = $("enviar-contador");
  cont.textContent = largo + " de " + MAX_MENSAJE + " caracteres";
  cont.classList.toggle("cerca", largo > MAX_MENSAJE * 0.9 && largo <= MAX_MENSAJE);
  cont.classList.toggle("excedido", largo > MAX_MENSAJE);
  redactor.style.height = "auto";
  redactor.style.height = Math.min(redactor.scrollHeight + 4, 240) + "px";
}

redactor.addEventListener("input", actualizarContador);
redactor.addEventListener("keydown", (ev) => {
  if (ev.key === "Enter" && !ev.shiftKey && !ev.isComposing) {
    ev.preventDefault();
    $("form-enviar").requestSubmit();
  }
});

$("form-enviar").addEventListener("submit", (ev) => {
  ev.preventDefault();
  const para = $("enviar-para").value.trim();
  marcarInvalido(redactor, false);
  if (!PATRON_USUARIO.test(para)) {
    mostrarAlerta({ titulo: "Dato inválido", texto: "Escriba un nombre de usuario válido como destinatario.", clase: "error" });
    return;
  }
  const texto = redactor.value;
  const largo = [...texto].length;
  if (texto.trim() === "" || largo > MAX_MENSAJE) {
    mostrarAlerta({ titulo: "Dato inválido", texto: "El mensaje debe tener entre 1 y " + MAX_MENSAJE + " caracteres.", clase: "error" });
    marcarInvalido(redactor, true);
    return;
  }
  const boton = $("boton-enviar");
  if (boton.disabled) return;
  const c = conversacion(para);
  const msg = { id: null, de: estado.usuario.nombreUsuario, para, texto, hora: horaAhora(), alterado: false, estado: "enviando" };
  c.mensajes.push(msg);
  $("chat-vacio").hidden = true;
  $("lista-historial").hidden = false;
  let nodo = agregarAlLog($("lista-historial"), msg);
  bajarAlFinal(true);
  conBotonOcupado(boton, async () => {
    const r = await llamar("POST", "/gui/mensajes", { para, contenido: texto });
    if (!r.ok) {
      c.mensajes = c.mensajes.filter((m) => m !== msg);
      nodo.remove();
      if (c.mensajes.length === 0 && c.cargado) pintarChat();
      manejarError(r.cuerpo, r.codigo);
      return;
    }
    msg.estado = r.cuerpo.datos && r.cuerpo.datos.entregadoEnVivo ? "vivo" : "guardado";
    c.enviados.push({ texto, estado: msg.estado });
    const nuevoNodo = elementoMensaje(msg);
    nodo.replaceWith(nuevoNodo);
    nodo = nuevoNodo;
    anunciar(r.cuerpo.mensaje);
    if (redactor.value === texto) {
      redactor.value = "";
      actualizarContador();
    }
    subirAlInicio(para);
    pintarContactos();
    redactor.focus();
  });
});

function abrirFormNueva() {
  if (estado.vista !== "inicio" && window.matchMedia("(max-width: 900px)").matches) mostrarPantalla("inicio");
  $("form-nueva").hidden = false;
  $("nueva-usuario").focus();
}

$("boton-nueva").addEventListener("click", abrirFormNueva);
$("boton-nueva-2").addEventListener("click", abrirFormNueva);

$("form-nueva").addEventListener("submit", (ev) => {
  ev.preventDefault();
  const campo = $("nueva-usuario");
  const nombre = campo.value.trim().toLowerCase();
  if (!PATRON_USUARIO.test(nombre)) {
    mostrarAlerta({ titulo: "Dato inválido", texto: "Escriba un nombre de usuario válido (3 a 32 caracteres: minúsculas, números, punto, guion o guion bajo).", clase: "error" });
    marcarInvalido(campo, true);
    return;
  }
  if (nombre === estado.usuario.nombreUsuario) {
    mostrarAlerta({ titulo: "Elija a otra persona", texto: "No puede abrir una conversación consigo mismo.", clase: "error" });
    marcarInvalido(campo, true);
    return;
  }
  marcarInvalido(campo, false);
  ocultarAlerta();
  campo.value = "";
  $("form-nueva").hidden = true;
  conversacion(nombre);
  subirAlInicio(nombre);
  abrirConversacion(nombre);
});

$("boton-recargar").addEventListener("click", (ev) => {
  if (estado.activa) cargarHistorial(estado.activa, ev.currentTarget);
});

$("boton-pendientes").addEventListener("click", (ev) => cargarPendientes(ev.currentTarget));
$("boton-admin").addEventListener("click", irAAdministracion);
$("boton-actualizar-sesiones").addEventListener("click", (ev) => cargarSesiones(ev.currentTarget, true));
$("boton-denegado-volver").addEventListener("click", () => mostrarPantalla("inicio"));
$("boton-volver").addEventListener("click", () => mostrarPantalla("inicio"));

$("form-cerrar-de").addEventListener("submit", (ev) => {
  ev.preventDefault();
  const campo = $("cerrar-de-usuario");
  campo.value = campo.value.trim();
  if (!PATRON_USUARIO.test(campo.value)) {
    mostrarAlerta({ titulo: "Dato inválido", texto: "Escriba un nombre de usuario válido.", clase: "error" });
    marcarInvalido(campo, true);
    return;
  }
  marcarInvalido(campo, false);
  confirmarCierre(campo.value, ev.submitter || ev.target.querySelector("button"), null);
});

$("boton-cerrar-aviso").addEventListener("click", ocultarAlerta);

$("boton-cerrar-sesion").addEventListener("click", (ev) => {
  conBotonOcupado(ev.currentTarget, async () => {
    cerrarEventos();
    const r = await llamar("POST", "/gui/logout");
    salirDeLaSesion({ titulo: "Sesión cerrada", texto: r.ok ? r.cuerpo.mensaje : "Sesión cerrada en este equipo.", clase: "info" });
  });
});

document.querySelectorAll('[data-accion="tema"]').forEach((b) => b.addEventListener("click", () => {
  aplicarTema(document.documentElement.dataset.tema === "oscuro" ? "claro" : "oscuro");
}));
document.querySelectorAll('[data-accion="presentacion"]').forEach((b) => b.addEventListener("click", () => {
  aplicarPresentacion(!document.documentElement.classList.contains("presentacion"));
}));
$("boton-sonido").addEventListener("click", () => {
  prepararAudio();
  aplicarSonido(!estado.sonido);
  if (estado.sonido) sonar();
});
$("boton-atajos").addEventListener("click", () => $("dialogo-atajos").showModal());

// Atajos de teclado (todos con Ctrl o Alt, para no chocar con la escritura).
document.addEventListener("keydown", (ev) => {
  const ctrl = ev.ctrlKey || ev.metaKey;
  if (ev.key === "Escape") {
    if (!$("alerta").hidden) ocultarAlerta();
    if (!$("form-nueva").hidden && $("form-nueva").contains(document.activeElement)) {
      $("form-nueva").hidden = true;
      $("boton-nueva").focus();
    }
    return;
  }
  if (!estado.usuario) return;
  if (ctrl && !ev.altKey && (ev.key === "k" || ev.key === "K")) {
    ev.preventDefault();
    abrirFormNueva();
  } else if (ctrl && ev.key === "/") {
    ev.preventDefault();
    if (!$("dialogo-atajos").open) $("dialogo-atajos").showModal();
  } else if (ev.altKey && !ctrl && (ev.key === "ArrowUp" || ev.key === "ArrowDown")) {
    if (estado.orden.length === 0) return;
    ev.preventDefault();
    const i = estado.orden.indexOf(estado.activa);
    let j = ev.key === "ArrowDown" ? i + 1 : i - 1;
    if (i < 0) j = 0;
    j = Math.max(0, Math.min(estado.orden.length - 1, j));
    abrirConversacion(estado.orden[j]);
  }
});

// Al volver a la pestaña, se dan por leídos los mensajes de la conversación abierta.
document.addEventListener("visibilitychange", () => {
  if (!document.hidden && estado.usuario && estado.vista === "chat" && estado.activa) {
    const c = estado.conversaciones.get(estado.activa);
    if (c && c.noLeidos) { c.noLeidos = 0; pintarContactos(); }
  }
});

/* ======================= Arranque ======================= */

aplicarTema(leerPref("tema") === "oscuro" ? "oscuro" : "claro");
aplicarPresentacion(leerPref("presentacion") === "1");
aplicarSonido(leerPref("sonido") !== "0");

(async () => {
  const r = await llamar("GET", "/gui/estado");
  if (r.ok) entrarALaSesion(r.cuerpo.datos);
  else $("login-usuario").focus();
})();
