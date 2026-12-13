package almacen

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
)

func nuevoRepoPrueba(t *testing.T) *RepositorioSQLite {
	t.Helper()
	cif, err := NuevoCifrador([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	repo, err := NuevoRepositorioSQLite(filepath.Join(t.TempDir(), "m.db"), cif)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Cerrar() })
	return repo
}

// CP-13: con 60 mensajes en la conversación se devuelven solo los últimos 50, en orden.
func TestHistorialDevuelveUltimos50EnOrden(t *testing.T) {
	repo := nuevoRepoPrueba(t)
	ctx := context.Background()
	for i := 1; i <= 60; i++ {
		rem, dest := int64(2), int64(3)
		if i%2 == 0 {
			rem, dest = 3, 2
		}
		if _, _, err := repo.GuardarMensaje(ctx, rem, dest, fmt.Sprintf("mensaje %02d", i)); err != nil {
			t.Fatal(err)
		}
	}
	// Un mensaje de otra conversación no debe aparecer.
	if _, _, err := repo.GuardarMensaje(ctx, 2, 9, "otra conversación"); err != nil {
		t.Fatal(err)
	}
	h, err := repo.ObtenerHistorial(ctx, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != MaxHistorial {
		t.Fatalf("se esperaban %d mensajes, llegaron %d", MaxHistorial, len(h))
	}
	if h[0].Contenido != "mensaje 11" || h[49].Contenido != "mensaje 60" {
		t.Fatalf("orden inesperado: primero %q, último %q", h[0].Contenido, h[49].Contenido)
	}
	for i := 1; i < len(h); i++ {
		if h[i].ID <= h[i-1].ID {
			t.Fatal("el historial no está en orden cronológico")
		}
	}
}

// CP-32: escrituras simultáneas no deben fallar con SQLITE_BUSY.
func TestEscriturasSimultaneasSinErrores(t *testing.T) {
	repo := nuevoRepoPrueba(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	errores := make(chan error, 400)
	for c := 0; c < 20; c++ {
		wg.Add(1)
		go func(c int) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				if _, _, err := repo.GuardarMensaje(ctx, int64(c+10), 1, "carga"); err != nil {
					errores <- err
				}
			}
		}(c)
	}
	wg.Wait()
	close(errores)
	for err := range errores {
		t.Fatalf("escritura con error: %v", err)
	}
	var n int
	if err := repo.db.QueryRow(`SELECT COUNT(*) FROM mensajes`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 400 {
		t.Fatalf("se esperaban 400 filas, hay %d", n)
	}
}

// CP-12: los mensajes recibidos sin conexión se entregan una sola vez y en orden.
func TestPendientesSeEntreganUnaVez(t *testing.T) {
	repo := nuevoRepoPrueba(t)
	ctx := context.Background()
	for i := 1; i <= 3; i++ {
		if _, _, err := repo.GuardarMensajeDe(ctx, 2, "ana", 3, fmt.Sprintf("pendiente %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	idVivo, _, err := repo.GuardarMensajeDe(ctx, 2, "ana", 3, "entregado en vivo")
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.MarcarEntregado(ctx, idVivo); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.GuardarMensajeDe(ctx, 3, "beto", 2, "para ana"); err != nil {
		t.Fatal(err)
	}

	p, err := repo.TomarPendientes(ctx, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(p) != 3 {
		t.Fatalf("esperaba 3 pendientes para beto, obtuvo %d", len(p))
	}
	for i, m := range p {
		if m.Contenido != fmt.Sprintf("pendiente %d", i+1) || m.Remitente != "ana" {
			t.Fatalf("pendiente %d inesperado: %+v", i, m)
		}
	}
	p, err = repo.TomarPendientes(ctx, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(p) != 0 {
		t.Fatalf("la segunda consulta no debe repetir mensajes, obtuvo %d", len(p))
	}
}
