package validacion

import "testing"

func TestNombreUsuario(t *testing.T) {
	validos := []string{"ana", "admin_prueba", "carlos.m", " beto ", "cliente-01"}
	for _, n := range validos {
		if _, err := NombreUsuario(n); err != nil {
			t.Errorf("%q debería ser válido: %v", n, err)
		}
	}
	invalidos := []string{"", "ab", "emp<script>", "Ana", "ana lopez", "usuario;drop", "a@b.com",
		"abcdefghijklmnopqrstuvwxyz0123456"}
	for _, n := range invalidos {
		if _, err := NombreUsuario(n); err == nil {
			t.Errorf("%q debería ser inválido", n)
		}
	}
	if limpio, _ := NombreUsuario("  ana  "); limpio != "ana" {
		t.Errorf("se esperaba ana, se obtuvo %q", limpio)
	}
}
