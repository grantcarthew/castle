package philips

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

const (
	secret     = "JiangPan"
	keyChars   = 8
	digestSize = 2 * sha256.Size
)

// clientKey is the counter that each encrypted payload has its own value of.
type clientKey uint32

func (k clientKey) String() string { return fmt.Sprintf("%08X", uint32(k)) }

func parseKey(text []byte) (clientKey, error) {
	if len(text) != keyChars {
		return 0, fmt.Errorf("%w: a key of %d characters, not %d", ErrUnreadable, len(text), keyChars)
	}
	n, err := strconv.ParseUint(string(text), 16, 32)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	return clientKey(n), nil
}

// encrypt returns the payload for plaintext under key: the key, the ciphertext
// and their digest, in upper-case hex.
func encrypt(key clientKey, plaintext []byte) ([]byte, error) {
	block, iv, err := newCipher(key.String())
	if err != nil {
		return nil, err
	}
	pad := aes.BlockSize - len(plaintext)%aes.BlockSize
	data := append(bytes.Clone(plaintext), bytes.Repeat([]byte{byte(pad)}, pad)...)
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(data, data)
	body := key.String() + upperHex(data)
	return []byte(body + digest(body)), nil
}

// decrypt reverses encrypt. The key is in the payload.
func decrypt(payload []byte) ([]byte, error) {
	if len(payload) < keyChars+digestSize {
		return nil, fmt.Errorf("%w: only %d bytes", ErrUnreadable, len(payload))
	}
	split := len(payload) - digestSize
	body, sum := string(payload[:split]), payload[split:]
	if subtle.ConstantTimeCompare([]byte(digest(body)), sum) != 1 {
		return nil, fmt.Errorf("%w: wrong digest", ErrUnreadable)
	}
	data, err := hex.DecodeString(body[keyChars:])
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	if len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("%w: %d bytes of ciphertext", ErrUnreadable, len(data))
	}
	block, iv, err := newCipher(body[:keyChars])
	if err != nil {
		return nil, err
	}
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(data, data)
	return unpad(data)
}

func unpad(data []byte) ([]byte, error) {
	pad := int(data[len(data)-1])
	if pad == 0 || pad > aes.BlockSize {
		return nil, fmt.Errorf("%w: wrong padding", ErrUnreadable)
	}
	text, tail := data[:len(data)-pad], data[len(data)-pad:]
	if !bytes.Equal(tail, bytes.Repeat([]byte{byte(pad)}, pad)) {
		return nil, fmt.Errorf("%w: wrong padding", ErrUnreadable)
	}
	return text, nil
}

// newCipher derives the AES key and IV, which are the two halves of an MD5 sum
// as hex text, not as bytes.
func newCipher(key string) (cipher.Block, []byte, error) {
	sum := md5.Sum([]byte(secret + key))
	text := []byte(upperHex(sum[:]))
	block, err := aes.NewCipher(text[:aes.BlockSize])
	if err != nil {
		return nil, nil, fmt.Errorf("making the cipher: %w", err)
	}
	return block, text[aes.BlockSize:], nil
}

func digest(body string) string {
	sum := sha256.Sum256([]byte(body))
	return upperHex(sum[:])
}

func upperHex(b []byte) string { return strings.ToUpper(hex.EncodeToString(b)) }
