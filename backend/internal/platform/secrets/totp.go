package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
)

func LoadTOTP() (cipher.AEAD, error) {
	return load("homelabs-totp")
}

func LoadNext() (cipher.AEAD, error) {
	return load("homelabs-totp-next")
}

func load(name string) (cipher.AEAD, error) {
	key, err := ReadCredential(name, 32)
	defer clear(key)
	if err != nil || len(key) != 32 {
		return nil, errors.New("invalid TOTP credential")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
