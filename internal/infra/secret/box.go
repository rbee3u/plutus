// Package secret encrypts connection credentials and standalone secrets with AES-256-GCM.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	keySize            = 32
	nonceSize          = 12
	credentialsVersion = 1
	tokenVersion       = 1
	currentKeyVersion  = 1
)

var (
	// ErrInvalidKey is returned when the master key is not 32 bytes.
	ErrInvalidKey = errors.New("master key is invalid")
	// ErrInvalidCredentials is returned when required credential fields are empty.
	ErrInvalidCredentials = errors.New("connection credentials are invalid")
	// ErrOpenFailed is returned when ciphertext cannot be authenticated.
	ErrOpenFailed = errors.New("secret ciphertext could not be opened")
	// ErrInvalidSecret is returned when a standalone secret is empty.
	ErrInvalidSecret = errors.New("secret is empty")
)

// Credentials is the write-only secret document.
type Credentials struct {
	APIKey           string
	APISecret        string
	Passphrase       string
	FuturesAPIKey    string
	FuturesAPISecret string
}

type document struct {
	V                int    `json:"v"`
	APIKey           string `json:"apiKey"`
	APISecret        string `json:"apiSecret"`
	Passphrase       string `json:"passphrase,omitempty"`
	FuturesAPIKey    string `json:"futuresApiKey,omitempty"`
	FuturesAPISecret string `json:"futuresApiSecret,omitempty"`
}

// Box seals and opens connection credentials.
type Box struct {
	aead cipher.AEAD
}

// NewBox constructs an AES-256-GCM box from a 32-byte master key.
func NewBox(key []byte) (*Box, error) {
	if len(key) != keySize {
		return nil, ErrInvalidKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if aead.NonceSize() != nonceSize {
		return nil, fmt.Errorf("unexpected GCM nonce size %d", aead.NonceSize())
	}
	return &Box{aead: aead}, nil
}

// CurrentKeyVersion is the key version written for new ciphertext.
func CurrentKeyVersion() uint16 {
	return currentKeyVersion
}

// Seal encrypts credentials. AAD binds connection ID, portfolio ID, document version, and key version.
func (b *Box) Seal(connectionID, portfolioID [16]byte, keyVersion uint16, cred Credentials) (ciphertext, nonce []byte, err error) {
	if b == nil {
		return nil, nil, ErrInvalidKey
	}
	apiKey := strings.TrimSpace(cred.APIKey)
	apiSecret := strings.TrimSpace(cred.APISecret)
	futuresKey, futuresSecret := strings.TrimSpace(cred.FuturesAPIKey), strings.TrimSpace(cred.FuturesAPISecret)
	if !validPairs(apiKey, apiSecret, futuresKey, futuresSecret) {
		return nil, nil, ErrInvalidCredentials
	}
	doc := document{
		V:             credentialsVersion,
		APIKey:        apiKey,
		APISecret:     apiSecret,
		Passphrase:    strings.TrimSpace(cred.Passphrase),
		FuturesAPIKey: futuresKey, FuturesAPISecret: futuresSecret,
	}
	plain, err := json.Marshal(doc)
	if err != nil {
		return nil, nil, err
	}
	nonce = make([]byte, nonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, err
	}
	ciphertext = b.aead.Seal(nil, nonce, plain, additionalData(connectionID, portfolioID, credentialsVersion, keyVersion))
	return ciphertext, nonce, nil
}

// Open decrypts credentials and authenticates the bound identifiers.
func (b *Box) Open(connectionID, portfolioID [16]byte, keyVersion uint16, ciphertext, nonce []byte) (Credentials, error) {
	if b == nil {
		return Credentials{}, ErrInvalidKey
	}
	if len(nonce) != nonceSize || len(ciphertext) == 0 {
		return Credentials{}, ErrOpenFailed
	}
	plain, err := b.aead.Open(nil, nonce, ciphertext, additionalData(connectionID, portfolioID, credentialsVersion, keyVersion))
	if err != nil {
		return Credentials{}, ErrOpenFailed
	}
	var doc document
	if err := json.Unmarshal(plain, &doc); err != nil || doc.V != credentialsVersion || !validPairs(doc.APIKey, doc.APISecret, doc.FuturesAPIKey, doc.FuturesAPISecret) {
		return Credentials{}, ErrOpenFailed
	}
	return Credentials{APIKey: doc.APIKey, APISecret: doc.APISecret, Passphrase: doc.Passphrase, FuturesAPIKey: doc.FuturesAPIKey, FuturesAPISecret: doc.FuturesAPISecret}, nil
}

// SealToken seals one write-only secret bound to its owner and purpose. Only
// the returned ciphertext reaches SQL, so the plaintext never enters SQL logs.
func (b *Box) SealToken(owner [16]byte, purpose string, keyVersion uint16, value string) (ciphertext, nonce []byte, err error) {
	if b == nil {
		return nil, nil, ErrInvalidKey
	}
	plain := strings.TrimSpace(value)
	if plain == "" {
		return nil, nil, ErrInvalidSecret
	}
	nonce = make([]byte, nonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, err
	}
	return b.aead.Seal(nil, nonce, []byte(plain), boundData(owner, tokenVersion, keyVersion, purpose)), nonce, nil
}

// OpenToken decrypts a standalone secret and authenticates its owner and purpose.
func (b *Box) OpenToken(owner [16]byte, purpose string, keyVersion uint16, ciphertext, nonce []byte) (string, error) {
	if b == nil {
		return "", ErrInvalidKey
	}
	if len(nonce) != nonceSize || len(ciphertext) == 0 {
		return "", ErrOpenFailed
	}
	plain, err := b.aead.Open(nil, nonce, ciphertext, boundData(owner, tokenVersion, keyVersion, purpose))
	if err != nil || len(plain) == 0 {
		return "", ErrOpenFailed
	}
	return string(plain), nil
}

// boundData binds a standalone secret to its owner, purpose, and key version.
func boundData(owner [16]byte, schemaVersion uint32, keyVersion uint16, purpose string) []byte {
	out := make([]byte, 16+4+2, 16+4+2+len(purpose))
	copy(out[0:16], owner[:])
	binary.BigEndian.PutUint32(out[16:20], schemaVersion)
	binary.BigEndian.PutUint16(out[20:22], keyVersion)
	return append(out, purpose...)
}

func additionalData(connectionID, portfolioID [16]byte, schemaVersion uint32, keyVersion uint16) []byte {
	out := make([]byte, 16+16+4+2)
	copy(out[0:16], connectionID[:])
	copy(out[16:32], portfolioID[:])
	binary.BigEndian.PutUint32(out[32:36], schemaVersion)
	binary.BigEndian.PutUint16(out[36:38], keyVersion)
	return out
}

func validPairs(key, secret, futuresKey, futuresSecret string) bool {
	return (key != "" || futuresKey != "") && (key == "") == (secret == "") && (futuresKey == "") == (futuresSecret == "")
}
