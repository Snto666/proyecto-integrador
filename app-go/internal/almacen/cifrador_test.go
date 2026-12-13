package almacen

import (
	"bytes"
	"crypto/rand"
	"errors"
	"testing"
)

func cifradorDePrueba(t *testing.T) *Cifrador {
	t.Helper()
	clave := make([]byte, 32)
	if _, err := rand.Read(clave); err != nil {
		t.Fatal(err)
	}
	c, err := NuevoCifrador(clave)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// PS-16 (+): el usuario autorizado ve el texto correcto.
func TestPS16_DescifraTextoCorrecto(t *testing.T) {
	c := cifradorDePrueba(t)
	guardado, err := c.Cifrar("Reunión a las 10 en la sala 3", 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	texto, err := c.Descifrar(guardado, 1, 2)
	if err != nil || texto != "Reunión a las 10 en la sala 3" {
		t.Fatalf("esperado el texto original, se obtuvo %q (%v)", texto, err)
	}
}

// PS-16 (−): lo guardado es ilegible y dos mensajes iguales no se ven iguales.
func TestPS16_ContenidoGuardadoIlegible(t *testing.T) {
	c := cifradorDePrueba(t)
	a, _ := c.Cifrar("contraseña del wifi: hola", 1, 2)
	b, _ := c.Cifrar("contraseña del wifi: hola", 1, 2)
	if bytes.Contains(a, []byte("wifi")) {
		t.Fatal("el texto aparece legible en lo guardado")
	}
	if bytes.Equal(a, b) {
		t.Fatal("dos cifrados del mismo texto son iguales: el nonce no es único")
	}
}

// PS-16 (−): alterar un byte se detecta y produce un error controlado.
func TestPS16_ByteAlteradoSeDetecta(t *testing.T) {
	c := cifradorDePrueba(t)
	guardado, _ := c.Cifrar("hola", 1, 2)
	guardado[len(guardado)-1] ^= 0x01
	if _, err := c.Descifrar(guardado, 1, 2); !errors.Is(err, ErrMensajeAlterado) {
		t.Fatalf("se esperaba ErrMensajeAlterado, se obtuvo %v", err)
	}
}

// PS-16 (−): cambiar el destinatario en la base también se detecta.
func TestPS16_DestinatarioCambiadoSeDetecta(t *testing.T) {
	c := cifradorDePrueba(t)
	guardado, _ := c.Cifrar("hola", 1, 2)
	if _, err := c.Descifrar(guardado, 1, 3); !errors.Is(err, ErrMensajeAlterado) {
		t.Fatalf("se esperaba ErrMensajeAlterado, se obtuvo %v", err)
	}
}

func TestClaveDeLongitudIncorrecta(t *testing.T) {
	if _, err := NuevoCifrador(make([]byte, 16)); err == nil {
		t.Fatal("una clave de 16 bytes debió rechazarse")
	}
}
