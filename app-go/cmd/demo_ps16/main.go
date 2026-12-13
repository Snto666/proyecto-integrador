// demo_ps16 demuestra la prueba PS-16 (cifrado AES-256-GCM de mensajes en reposo) sin
// necesitar todavía el servidor completo. Guarda mensajes cifrados en un archivo de texto
// (una línea por mensaje, en hexadecimal) y comprueba los tres resultados esperados.
//
//	go run ./cmd/demo_ps16
package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Snto666/proyecto-integrador/app-go/internal/almacen"
)

func main() {
	clave := make([]byte, 32) // clave aleatoria solo para esta demostración
	if _, err := rand.Read(clave); err != nil {
		fmt.Println("ERROR:", err)
		os.Exit(1)
	}
	c, err := almacen.NuevoCifrador(clave)
	if err != nil {
		fmt.Println("ERROR:", err)
		os.Exit(1)
	}
	textos := []string{"Reunión a las 10 en la sala 3", "El informe de ventas ya está listo"}
	ruta := filepath.Join(os.TempDir(), "mensajes_demo_ps16.txt")
	var lineas []string
	for i, t := range textos {
		b, err := c.Cifrar(t, 1, int64(i+2))
		if err != nil {
			fmt.Println("ERROR:", err)
			os.Exit(1)
		}
		lineas = append(lineas, hex.EncodeToString(b))
	}
	if err := os.WriteFile(ruta, []byte(strings.Join(lineas, "\n")+"\n"), 0o600); err != nil {
		fmt.Println("ERROR:", err)
		os.Exit(1)
	}

	fmt.Println("== Contenido del archivo de mensajes guardados (lo que vería quien robe la copia) ==")
	crudo, _ := os.ReadFile(ruta)
	fmt.Print(string(crudo))
	legible := false
	for _, t := range textos {
		if strings.Contains(string(crudo), t) {
			legible = true
		}
	}
	fmt.Printf("\n1. Contenido guardado ilegible ................ %s\n", paso(!legible))

	hex0 := strings.Split(strings.TrimSpace(string(crudo)), "\n")[0]
	b0, _ := hex.DecodeString(hex0)
	txt, err := c.Descifrar(b0, 1, 2)
	fmt.Printf("2. Usuario autorizado ve el texto correcto .... %s (%q)\n", paso(err == nil && txt == textos[0]), txt)

	b0[len(b0)-1] ^= 0x01 // alterar un solo byte
	_, err = c.Descifrar(b0, 1, 2)
	fmt.Printf("3. Un byte alterado se detecta (error) ........ %s (%v)\n", paso(errors.Is(err, almacen.ErrMensajeAlterado)), err)
	_ = os.Remove(ruta)
}

func paso(ok bool) string {
	if ok {
		return "PASA"
	}
	return "FALLA"
}
