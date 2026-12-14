package gui

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// TestInterfazSinRecursosExternos comprueba que la interfaz no carga nada de internet
// (sin CDN ni fuentes externas), para que la demo funcione aunque no haya red.
func TestInterfazSinRecursosExternos(t *testing.T) {
	externo := regexp.MustCompile(`(?i)(src|href)\s*=\s*["']\s*(https?:)?//|url\(\s*["']?\s*(https?:)?//|@import`)
	err := fs.WalkDir(archivosWeb, "web", func(ruta string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		datos, err := archivosWeb.ReadFile(ruta)
		if err != nil {
			return err
		}
		if externo.Match(datos) {
			t.Errorf("%s carga un recurso externo", ruta)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestInterfazAccesible revisa las marcas de accesibilidad que usan los lectores de pantalla.
func TestInterfazAccesible(t *testing.T) {
	datos, err := archivosWeb.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(datos)
	for _, debe := range []string{`lang="es"`, `role="log"`, `role="status"`, `role="alert"`, `class="saltar"`, `<label for="enviar-contenido"`, `aria-label="Enviar mensaje"`} {
		if !strings.Contains(html, debe) {
			t.Errorf("index.html no contiene %s", debe)
		}
	}
}
