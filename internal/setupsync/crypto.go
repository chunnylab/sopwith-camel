package setupsync

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
)

const (
	envelopeVersion = 1
	maxKDFIter      = 5_000_000
	envelopeAAD     = "sopwith-camel-setup-sync-v1"
)

// kdfIterations is a variable so tests can lower the cost.
var kdfIterations = 600_000

// Envelope is the only thing that ever leaves the machine: ciphertext plus
// the public parameters needed to decrypt it with the user's passphrase.
type Envelope struct {
	Version int    `json:"v"`
	KDF     string `json:"kdf"`
	Iter    int    `json:"iter"`
	Salt    string `json:"salt"`
	Nonce   string `json:"nonce"`
	Cipher  string `json:"ct"`
}

var ErrBadPassphrase = errors.New("wrong passphrase or corrupted snapshot")

func Encrypt(plain []byte, passphrase string) (Envelope, error) {
	if passphrase == "" {
		return Envelope{}, errors.New("passphrase must not be empty")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return Envelope{}, err
	}
	gcm, err := newGCM(passphrase, salt, kdfIterations)
	if err != nil {
		return Envelope{}, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return Envelope{}, err
	}
	ct := gcm.Seal(nil, nonce, plain, []byte(envelopeAAD))
	return Envelope{
		Version: envelopeVersion,
		KDF:     "pbkdf2-sha256",
		Iter:    kdfIterations,
		Salt:    base64.StdEncoding.EncodeToString(salt),
		Nonce:   base64.StdEncoding.EncodeToString(nonce),
		Cipher:  base64.StdEncoding.EncodeToString(ct),
	}, nil
}

func Decrypt(env Envelope, passphrase string) ([]byte, error) {
	if env.Version != envelopeVersion || env.KDF != "pbkdf2-sha256" {
		return nil, fmt.Errorf("unsupported snapshot format (v%d, %s)", env.Version, env.KDF)
	}
	if env.Iter < 1 || env.Iter > maxKDFIter {
		return nil, fmt.Errorf("invalid kdf iteration count %d", env.Iter)
	}
	salt, err1 := base64.StdEncoding.DecodeString(env.Salt)
	nonce, err2 := base64.StdEncoding.DecodeString(env.Nonce)
	ct, err3 := base64.StdEncoding.DecodeString(env.Cipher)
	if err := errors.Join(err1, err2, err3); err != nil {
		return nil, fmt.Errorf("decode snapshot: %w", err)
	}
	gcm, err := newGCM(passphrase, salt, env.Iter)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, errors.New("invalid nonce length")
	}
	plain, err := gcm.Open(nil, nonce, ct, []byte(envelopeAAD))
	if err != nil {
		return nil, ErrBadPassphrase
	}
	return plain, nil
}

func EncryptJSON(v any, passphrase string) (Envelope, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return Envelope{}, err
	}
	return Encrypt(b, passphrase)
}

func newGCM(passphrase string, salt []byte, iter int) (cipher.AEAD, error) {
	key := pbkdf2SHA256([]byte(passphrase), salt, iter, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// pbkdf2SHA256 implements RFC 8018 PBKDF2 with HMAC-SHA256 so the project
// keeps zero third-party dependencies and builds on Go 1.22.
func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	prf := hmac.New(sha256.New, password)
	hashLen := prf.Size()
	blocks := (keyLen + hashLen - 1) / hashLen
	dk := make([]byte, 0, blocks*hashLen)
	u := make([]byte, hashLen)
	var idx [4]byte
	for block := 1; block <= blocks; block++ {
		prf.Reset()
		prf.Write(salt)
		binary.BigEndian.PutUint32(idx[:], uint32(block))
		prf.Write(idx[:])
		dk = prf.Sum(dk)
		t := dk[len(dk)-hashLen:]
		copy(u, t)
		for n := 2; n <= iter; n++ {
			prf.Reset()
			prf.Write(u)
			u = prf.Sum(u[:0])
			for x := range u {
				t[x] ^= u[x]
			}
		}
	}
	return dk[:keyLen]
}
