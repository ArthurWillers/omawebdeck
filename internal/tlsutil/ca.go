package tlsutil

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Bundle holds the paths and loaded TLS certificate for OmaWebDeck.
type Bundle struct {
	Dir           string
	CACertPath    string
	CAKeyPath     string
	CertPath      string
	KeyPath       string
	TLSCert       tls.Certificate
	LocalIPs      []string
	CAFingerprint string
	CANotAfter    time.Time
}

// Ensure generates a persistent local Root CA (if missing) and a server certificate
// signed by that CA covering all current local IPv4/IPv6 addresses + localhost + hostname.
// Safari iOS trusts this certificate once the user installs /ca.crt.
func Ensure(dir string) (*Bundle, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create tls dir: %w", err)
	}

	b := &Bundle{
		Dir:        dir,
		CACertPath: filepath.Join(dir, "ca.crt"),
		CAKeyPath:  filepath.Join(dir, "ca.key"),
		CertPath:   filepath.Join(dir, "server.crt"),
		KeyPath:    filepath.Join(dir, "server.key"),
	}

	caCert, caKey, err := loadOrCreateCA(b.CACertPath, b.CAKeyPath)
	if err != nil {
		return nil, err
	}
	b.CAFingerprint = certFingerprint(caCert.Raw)
	b.CANotAfter = caCert.NotAfter

	ips, ipStrs := DiscoverLocalIPs()
	b.LocalIPs = ipStrs

	hostname, _ := os.Hostname()
	dnsNames := []string{"localhost"}
	if hostname != "" {
		dnsNames = append(dnsNames, hostname, hostname+".local")
	}

	if needsServerCertRegen(b.CertPath, b.KeyPath, ips, dnsNames) {
		if err := createServerCert(b.CertPath, b.KeyPath, caCert, caKey, ips, dnsNames); err != nil {
			return nil, err
		}
	}

	tlsCert, err := tls.LoadX509KeyPair(b.CertPath, b.KeyPath)
	if err != nil {
		return nil, fmt.Errorf("load server keypair: %w", err)
	}
	b.TLSCert = tlsCert
	return b, nil
}

// DiscoverLocalIPs returns all usable non-link-local IP addresses (LAN + Tailscale + loopback).
func DiscoverLocalIPs() ([]net.IP, []string) {
	ips := []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}
	var nonLoopback []string

	ifaces, err := net.Interfaces()
	if err != nil {
		return ips, nonLoopback
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
				continue
			}
			if v4 := ip.To4(); v4 != nil {
				ips = append(ips, v4)
				nonLoopback = append(nonLoopback, v4.String())
			}
		}
	}
	sort.Slice(nonLoopback, func(i, j int) bool {
		// Prefer private LAN (192.168 / 10. / 172.) before CGNAT/Tailscale (100.)
		pi := ipPriority(nonLoopback[i])
		pj := ipPriority(nonLoopback[j])
		if pi != pj {
			return pi < pj
		}
		return nonLoopback[i] < nonLoopback[j]
	})
	return ips, nonLoopback
}

func ipPriority(ipStr string) int {
	ip := net.ParseIP(ipStr).To4()
	if ip == nil {
		return 3
	}
	if ip[0] == 192 && ip[1] == 168 {
		return 0
	}
	if ip[0] == 10 {
		return 1
	}
	if ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31 {
		return 1
	}
	return 2
}

func loadOrCreateCA(certPath, keyPath string) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	certPEM, errC := os.ReadFile(certPath)
	keyPEM, errK := os.ReadFile(keyPath)
	if errC == nil && errK == nil {
		cb, _ := pem.Decode(certPEM)
		kb, _ := pem.Decode(keyPEM)
		if cb != nil && kb != nil {
			cert, err1 := x509.ParseCertificate(cb.Bytes)
			key, err2 := x509.ParseECPrivateKey(kb.Bytes)
			if err1 == nil && err2 == nil && time.Now().Before(cert.NotAfter.Add(-30*24*time.Hour)) {
				return cert, key, nil
			}
		}
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate CA key: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return nil, nil, err
	}

	hostname, _ := os.Hostname()
	cn := "OmaWebDeck Local Root CA"
	if hostname != "" {
		cn = fmt.Sprintf("OmaWebDeck Local CA (%s)", hostname)
	}

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   cn,
			Organization: []string{"OmaWebDeck"},
		},
		NotBefore:             time.Now().Add(-1 * time.Hour),
		NotAfter:              time.Now().Add(3 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLenZero:        true,
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, fmt.Errorf("create CA cert: %w", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, err
	}

	if err := writePEM(certPath, "CERTIFICATE", der, 0o644); err != nil {
		return nil, nil, err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	if err := writePEM(keyPath, "EC PRIVATE KEY", keyDER, 0o600); err != nil {
		return nil, nil, err
	}
	return cert, key, nil
}

func needsServerCertRegen(certPath, keyPath string, ips []net.IP, dnsNames []string) bool {
	if _, err := os.Stat(keyPath); err != nil {
		return true
	}
	raw, err := os.ReadFile(certPath)
	if err != nil {
		return true
	}
	blk, _ := pem.Decode(raw)
	if blk == nil {
		return true
	}
	cert, err := x509.ParseCertificate(blk.Bytes)
	if err != nil {
		return true
	}
	// Regenerate if expiring within 15 days
	if time.Now().After(cert.NotAfter.Add(-15 * 24 * time.Hour)) {
		return true
	}
	haveIP := make(map[string]bool, len(cert.IPAddresses))
	for _, ip := range cert.IPAddresses {
		haveIP[ip.String()] = true
	}
	for _, want := range ips {
		if !haveIP[want.String()] {
			return true
		}
	}
	haveDNS := make(map[string]bool, len(cert.DNSNames))
	for _, d := range cert.DNSNames {
		haveDNS[d] = true
	}
	for _, want := range dnsNames {
		if !haveDNS[want] {
			return true
		}
	}
	return false
}

func createServerCert(certPath, keyPath string, caCert *x509.Certificate, caKey *ecdsa.PrivateKey, ips []net.IP, dnsNames []string) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("generate server key: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return err
	}

	// Apple iOS requires leaf certs to have validity <= 825 days (398 days is safest).
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "omawebdeck.local",
			Organization: []string{"OmaWebDeck"},
		},
		NotBefore:   time.Now().Add(-1 * time.Hour),
		NotAfter:    time.Now().Add(390 * 24 * time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses: ips,
		DNSNames:    dnsNames,
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, caCert, &key.PublicKey, caKey)
	if err != nil {
		return fmt.Errorf("create server cert: %w", err)
	}
	if err := writePEM(certPath, "CERTIFICATE", der, 0o644); err != nil {
		return err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	return writePEM(keyPath, "EC PRIVATE KEY", keyDER, 0o600)
}

func randomSerial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	return rand.Int(rand.Reader, limit)
}

func writePEM(path, pemType string, der []byte, mode os.FileMode) error {
	data := pem.EncodeToMemory(&pem.Block{Type: pemType, Bytes: der})
	return os.WriteFile(path, data, mode)
}

func certFingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":")
}

// RotateCA backs up the existing CA & server certs with 0600 permissions,
// generates a fresh CA and server certificate, and returns the new Bundle and backup dir.
func RotateCA(dir string) (*Bundle, string, error) {
	backupDir := filepath.Join(dir, "backup-"+time.Now().Format("20060102-150405"))
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return nil, "", fmt.Errorf("create CA backup dir: %w", err)
	}
	for _, name := range []string{"ca.crt", "ca.key", "server.crt", "server.key"} {
		src := filepath.Join(dir, name)
		data, err := os.ReadFile(src)
		if err != nil {
			continue
		}
		if err := os.WriteFile(filepath.Join(backupDir, name), data, 0o600); err != nil {
			return nil, "", fmt.Errorf("backup %s: %w", name, err)
		}
		_ = os.Remove(src)
	}
	b, err := Ensure(dir)
	if err != nil {
		return nil, backupDir, err
	}
	return b, backupDir, nil
}
