package probe

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/tls"
	"fmt"
	"time"
)

// TLSInfo is what one HTTPS connection negotiated and what the server's certificate says. The session keys
// themselves are never visible: they are secret and thrown away with the connection.
type TLSInfo struct {
	Version     string    `json:"version"`
	Cipher      string    `json:"cipher"`
	KeyExchange string    `json:"key_exchange,omitempty"` // X25519, X25519MLKEM768, P-256…
	ALPN        string    `json:"alpn,omitempty"`         // h2, http/1.1
	ServerName  string    `json:"server_name,omitempty"`  // SNI
	Resumed     bool      `json:"resumed"`
	Subject     string    `json:"subject,omitempty"`
	Issuer      string    `json:"issuer,omitempty"`
	NotBefore   time.Time `json:"not_before"`
	NotAfter    time.Time `json:"not_after"`
	DNSNames    []string  `json:"dns_names,omitempty"`
	PublicKey   string    `json:"public_key,omitempty"` // RSA 2048 bits, ECDSA P-256, Ed25519
	Signature   string    `json:"signature,omitempty"`  // how the issuer signed the certificate
	Chain       int       `json:"chain"`                // certificates the server sent
}

// TLSOf describes a TLS connection state (nil for plain HTTP).
func TLSOf(st *tls.ConnectionState) *TLSInfo {
	if st == nil {
		return nil
	}
	in := &TLSInfo{Version: tls.VersionName(st.Version), Cipher: tls.CipherSuiteName(st.CipherSuite),
		ALPN: st.NegotiatedProtocol, ServerName: st.ServerName, Resumed: st.DidResume, Chain: len(st.PeerCertificates)}
	if st.CurveID != 0 {
		in.KeyExchange = st.CurveID.String()
	}
	if len(st.PeerCertificates) > 0 {
		c := st.PeerCertificates[0]
		in.Subject, in.Issuer = c.Subject.CommonName, c.Issuer.CommonName
		if in.Subject == "" {
			in.Subject = c.Subject.String()
		}
		if in.Issuer == "" {
			in.Issuer = c.Issuer.String()
		}
		in.NotBefore, in.NotAfter, in.DNSNames, in.Signature = c.NotBefore, c.NotAfter, c.DNSNames, c.SignatureAlgorithm.String()
		switch k := c.PublicKey.(type) {
		case *rsa.PublicKey:
			in.PublicKey = fmt.Sprintf("RSA %d bits", k.N.BitLen())
		case *ecdsa.PublicKey:
			in.PublicKey = "ECDSA " + k.Curve.Params().Name
		case ed25519.PublicKey:
			in.PublicKey = "Ed25519"
		default:
			in.PublicKey = c.PublicKeyAlgorithm.String()
		}
	}
	return in
}
