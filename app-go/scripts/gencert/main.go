// Genera un certificado autofirmado para HTTPS en pruebas (servidor Go y FastAPI).
// Uso: go run ./scripts/gencert -ips 127.0.0.1,192.168.1.10 -out certs
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"flag"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	ips := flag.String("ips", "127.0.0.1", "direcciones IP del equipo, separadas por coma")
	nombres := flag.String("dns", "localhost", "nombres DNS, separados por coma")
	salida := flag.String("out", "certs", "carpeta de salida")
	flag.Parse()

	clave, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}
	plantilla := x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{CommonName: "Correo interno (prueba)", Organization: []string{"Proyecto Integrador"}},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(0, 6, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	for _, ip := range strings.Split(*ips, ",") {
		if p := net.ParseIP(strings.TrimSpace(ip)); p != nil {
			plantilla.IPAddresses = append(plantilla.IPAddresses, p)
		}
	}
	for _, n := range strings.Split(*nombres, ",") {
		if n = strings.TrimSpace(n); n != "" {
			plantilla.DNSNames = append(plantilla.DNSNames, n)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, &plantilla, &plantilla, &clave.PublicKey, clave)
	if err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}
	claveDER, _ := x509.MarshalECPrivateKey(clave)
	_ = os.MkdirAll(*salida, 0o755)
	_ = os.WriteFile(filepath.Join(*salida, "cert.pem"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
	_ = os.WriteFile(filepath.Join(*salida, "key.pem"), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: claveDER}), 0o600)
	fmt.Println("Listo: se crearon", filepath.Join(*salida, "cert.pem"), "y", filepath.Join(*salida, "key.pem"))
	fmt.Println("La llave key.pem es privada: no se sube al repositorio.")
}
