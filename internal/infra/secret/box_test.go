package secret

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestSealOpenRoundTrip(t *testing.T) {
	t.Parallel()
	box := testBox(t)
	conn := uuid.Must(uuid.NewV7())
	port := uuid.Must(uuid.NewV7())
	cred := Credentials{APIKey: "key", APISecret: "secret", Passphrase: "phrase"}
	ct, nonce, err := box.Seal(conn, port, CurrentKeyVersion(), cred)
	if err != nil {
		t.Fatal(err)
	}
	got, err := box.Open(conn, port, CurrentKeyVersion(), ct, nonce)
	if err != nil {
		t.Fatal(err)
	}
	if got != cred {
		t.Fatalf("got %+v want %+v", got, cred)
	}
}

func TestSealOpenEd25519PEM(t *testing.T) {
	box := testBox(t)
	id := uuid.Must(uuid.NewV7())
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	creds := Credentials{APIKey: "binance-key", APISecret: strings.TrimSpace(string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded})))}
	ciphertext, nonce, err := box.Seal(id, id, CurrentKeyVersion(), creds)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := box.Open(id, id, CurrentKeyVersion(), ciphertext, nonce)
	if err != nil || opened != creds {
		t.Fatal("Ed25519 PEM did not round-trip")
	}
}

func TestOpenRejectsWrongAAD(t *testing.T) {
	t.Parallel()
	box := testBox(t)
	conn := uuid.Must(uuid.NewV7())
	port := uuid.Must(uuid.NewV7())
	other := uuid.Must(uuid.NewV7())
	ct, nonce, err := box.Seal(conn, port, CurrentKeyVersion(), Credentials{APIKey: "key", APISecret: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := box.Open(other, port, CurrentKeyVersion(), ct, nonce); !errors.Is(err, ErrOpenFailed) {
		t.Fatalf("connection AAD: %v", err)
	}
	if _, err := box.Open(conn, other, CurrentKeyVersion(), ct, nonce); !errors.Is(err, ErrOpenFailed) {
		t.Fatalf("portfolio AAD: %v", err)
	}
	if _, err := box.Open(conn, port, CurrentKeyVersion()+1, ct, nonce); !errors.Is(err, ErrOpenFailed) {
		t.Fatalf("key version AAD: %v", err)
	}
}

func TestSealRejectsEmptyFields(t *testing.T) {
	t.Parallel()
	box := testBox(t)
	id := uuid.Must(uuid.NewV7())
	if _, _, err := box.Seal(id, id, CurrentKeyVersion(), Credentials{APIKey: " ", APISecret: "secret"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("empty API key: %v", err)
	}
	if _, _, err := box.Seal(id, id, CurrentKeyVersion(), Credentials{APIKey: "key", APISecret: ""}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("empty API secret: %v", err)
	}
}

func TestNewBoxRejectsWrongKeySize(t *testing.T) {
	t.Parallel()
	if _, err := NewBox([]byte("short")); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("short key: %v", err)
	}
}

func TestSealUsesUniqueNonces(t *testing.T) {
	t.Parallel()
	box := testBox(t)
	id := uuid.Must(uuid.NewV7())
	cred := Credentials{APIKey: "key", APISecret: "secret"}
	_, n1, err := box.Seal(id, id, CurrentKeyVersion(), cred)
	if err != nil {
		t.Fatal(err)
	}
	_, n2, err := box.Seal(id, id, CurrentKeyVersion(), cred)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(n1, n2) {
		t.Fatal("nonces were reused")
	}
}

func testBox(t *testing.T) *Box {
	t.Helper()
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		t.Fatal(err)
	}
	box, err := NewBox(key)
	if err != nil {
		t.Fatal(err)
	}
	return box
}

func TestCredentialGroupsAndOldDocumentCompatibility(t *testing.T) {
	box := testBox(t)
	id := uuid.Must(uuid.NewV7())
	for _, creds := range []Credentials{
		{APIKey: "spot", APISecret: "secret", FuturesAPIKey: "futures", FuturesAPISecret: "other"},
		{FuturesAPIKey: "futures", FuturesAPISecret: "other"},
	} {
		ciphertext, nonce, err := box.Seal(id, id, CurrentKeyVersion(), creds)
		if err != nil {
			t.Fatal(err)
		}
		opened, err := box.Open(id, id, CurrentKeyVersion(), ciphertext, nonce)
		if err != nil || opened != creds {
			t.Fatal("credential groups did not round-trip")
		}
	}
	nonce := make([]byte, nonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		t.Fatal(err)
	}
	old := []byte(`{"v":1,"apiKey":"old-key","apiSecret":"old-secret","passphrase":"old-phrase"}`)
	ciphertext := box.aead.Seal(nil, nonce, old, additionalData(id, id, 1, CurrentKeyVersion()))
	opened, err := box.Open(id, id, CurrentKeyVersion(), ciphertext, nonce)
	if err != nil || opened.APIKey != "old-key" || opened.FuturesAPIKey != "" {
		t.Fatal("existing credential document no longer decrypts")
	}
	for _, creds := range []Credentials{{FuturesAPIKey: "half"}, {APIKey: "spot", APISecret: "secret", FuturesAPISecret: "half"}} {
		if _, _, err := box.Seal(id, id, CurrentKeyVersion(), creds); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatal("accepted an incomplete key pair")
		}
	}
}

func TestSealOpenStandaloneSecret(t *testing.T) {
	t.Parallel()
	box := testBox(t)
	owner := uuid.Must(uuid.NewV7())
	const purpose = "risk.telegram.token"
	ciphertext, nonce, err := box.SealToken(owner, purpose, CurrentKeyVersion(), "  123:secret  ")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ciphertext, []byte("123:secret")) {
		t.Fatal("ciphertext contains the plaintext")
	}
	opened, err := box.OpenToken(owner, purpose, CurrentKeyVersion(), ciphertext, nonce)
	if err != nil || opened != "123:secret" {
		t.Fatalf("round trip: %q, %v", opened, err)
	}
	if _, err := box.OpenToken(uuid.Must(uuid.NewV7()), purpose, CurrentKeyVersion(), ciphertext, nonce); !errors.Is(err, ErrOpenFailed) {
		t.Fatalf("owner AAD: %v", err)
	}
	if _, err := box.OpenToken(owner, "other.purpose", CurrentKeyVersion(), ciphertext, nonce); !errors.Is(err, ErrOpenFailed) {
		t.Fatalf("purpose AAD: %v", err)
	}
	if _, err := box.OpenToken(owner, purpose, CurrentKeyVersion()+1, ciphertext, nonce); !errors.Is(err, ErrOpenFailed) {
		t.Fatalf("key version AAD: %v", err)
	}
	if _, err := box.OpenToken(owner, purpose, CurrentKeyVersion(), ciphertext, nil); !errors.Is(err, ErrOpenFailed) {
		t.Fatalf("missing nonce: %v", err)
	}
	if _, _, err := box.SealToken(owner, purpose, CurrentKeyVersion(), "  "); !errors.Is(err, ErrInvalidSecret) {
		t.Fatalf("empty secret: %v", err)
	}
}

func TestStandaloneSecretRejectsMissingBox(t *testing.T) {
	t.Parallel()
	var box *Box
	if _, _, err := box.SealToken(uuid.Must(uuid.NewV7()), "purpose", CurrentKeyVersion(), "secret"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("seal without box: %v", err)
	}
	if _, err := box.OpenToken(uuid.Must(uuid.NewV7()), "purpose", CurrentKeyVersion(), []byte("ciphertext"), make([]byte, nonceSize)); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("open without box: %v", err)
	}
}
