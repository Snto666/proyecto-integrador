package vivo

import "sync"

// HubConexiones guarda los canales en vivo abiertos de cada usuario. Un usuario puede
// tener varios (por ejemplo, la GUI y otra ventana) y el mensaje llega a todos.
type HubConexiones struct {
	mu         sync.Mutex
	conexiones map[int64]map[*Conexion]struct{}
}

// NuevoHubConexiones crea un hub vacío.
func NuevoHubConexiones() *HubConexiones {
	return &HubConexiones{conexiones: make(map[int64]map[*Conexion]struct{})}
}

// Registrar asocia una conexión al usuario.
func (h *HubConexiones) Registrar(usuarioID int64, c *Conexion) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conexiones[usuarioID] == nil {
		h.conexiones[usuarioID] = make(map[*Conexion]struct{})
	}
	h.conexiones[usuarioID][c] = struct{}{}
}

// Quitar elimina la conexión del usuario.
func (h *HubConexiones) Quitar(usuarioID int64, c *Conexion) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.conexiones[usuarioID], c)
	if len(h.conexiones[usuarioID]) == 0 {
		delete(h.conexiones, usuarioID)
	}
}

// Difundir envía datos a todas las conexiones del usuario y devuelve a cuántas llegó.
// Una conexión que falla se cierra y se quita.
func (h *HubConexiones) Difundir(usuarioID int64, datos []byte) int {
	h.mu.Lock()
	destinos := make([]*Conexion, 0, len(h.conexiones[usuarioID]))
	for c := range h.conexiones[usuarioID] {
		destinos = append(destinos, c)
	}
	h.mu.Unlock()

	entregados := 0
	for _, c := range destinos {
		if err := c.EnviarTexto(datos); err != nil {
			_ = c.Cerrar()
			h.Quitar(usuarioID, c)
			continue
		}
		entregados++
	}
	return entregados
}

// CerrarUsuario cierra todos los canales del usuario (al cerrar su sesión).
func (h *HubConexiones) CerrarUsuario(usuarioID int64) {
	h.mu.Lock()
	destinos := h.conexiones[usuarioID]
	delete(h.conexiones, usuarioID)
	h.mu.Unlock()
	for c := range destinos {
		_ = c.Cerrar()
	}
}

// Conectados indica cuántos canales tiene abiertos el usuario.
func (h *HubConexiones) Conectados(usuarioID int64) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.conexiones[usuarioID])
}
