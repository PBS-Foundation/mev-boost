package cli

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/flashbots/mev-boost/server/types/gloas"
	keystorev4 "github.com/wealdtech/go-eth2-wallet-encryptor-keystorev4"
)

var (
	errDelegateConfig = errors.New("delegate_key requires a 0x-prefixed 48-byte pubkey, keystore path and password file path")
	errKeystore       = errors.New("invalid EIP-2335 delegate keystore")
	errDecrypt        = errors.New("cannot decrypt delegate keystore")
	errKeyMismatch    = errors.New("delegate public key does not match keystore or configured pubkey")
	errPasswordFile   = errors.New("cannot read delegate_key password file")
)

type DelegateKeyYAML struct {
	Pubkey   string `yaml:"pubkey"`
	Keystore string `yaml:"keystore"`
	Password string `yaml:"password"`
}

func (cfg *DelegateKeyYAML) load() (*gloas.DelegateKey, error) {
	pin, err := hex.DecodeString(strings.TrimPrefix(cfg.Pubkey, "0x"))
	if err != nil || len(pin) != 48 || !strings.HasPrefix(cfg.Pubkey, "0x") || cfg.Keystore == "" || cfg.Password == "" {
		return nil, errDelegateConfig
	}
	data, err := os.ReadFile(cfg.Keystore)
	if err != nil {
		return nil, err
	}
	var store struct {
		Version int            `json:"version"`
		Pubkey  string         `json:"pubkey"`
		Crypto  map[string]any `json:"crypto"`
	}
	if json.Unmarshal(data, &store) != nil || store.Version != 4 || !validCrypto(store.Crypto) {
		return nil, errKeystore
	}
	if !strings.EqualFold(store.Pubkey, cfg.Pubkey[2:]) {
		return nil, errKeyMismatch
	}
	password, err := os.ReadFile(cfg.Password)
	if err != nil {
		// the path is left out, an operator may have put the password itself there.
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			return nil, fmt.Errorf("%w: %w", errPasswordFile, pathErr.Err)
		}
		return nil, errPasswordFile
	}
	defer clear(password)
	raw, err := keystorev4.New().Decrypt(store.Crypto, strings.TrimRight(string(password), "\r\n"))
	if err != nil {
		return nil, errDecrypt
	}
	defer clear(raw)
	key, err := gloas.NewDelegateKey(raw)
	if err != nil {
		return nil, errKeystore
	}
	if key.PublicKey() != [48]byte(pin) {
		return nil, errKeyMismatch
	}
	return key, nil
}

// keystorev4 v1.4.1 accepts a missing KDF, dereferences missing parameters and
// passes the IV straight to cipher.NewCTR. Guard against panics and unbounded
// KDF work during reload. Leave decryption and checksum verification to the library.
func validCrypto(crypto map[string]any) bool {
	cipher, _ := crypto["cipher"].(map[string]any)
	params, _ := cipher["params"].(map[string]any)
	iv, _ := params["iv"].(string)
	checksum, _ := crypto["checksum"].(map[string]any)
	kdf, _ := crypto["kdf"].(map[string]any)
	p, _ := kdf["params"].(map[string]any)
	if len(iv) != 32 || checksum["function"] != "sha256" || p["dklen"] != float64(32) {
		return false
	}
	switch kdf["function"] {
	case "pbkdf2":
		c, _ := p["c"].(float64)
		return c > 0 && c <= 1<<24
	case "scrypt":
		n, _ := p["n"].(float64)
		r, _ := p["r"].(float64)
		parallel, _ := p["p"].(float64)
		// scrypt allocates 128*n*r and 128*r*p bytes
		return n >= 2 && r >= 1 && parallel >= 1 && n*r <= 1<<22 && r*parallel <= 1<<16 && n*r*parallel <= 1<<25
	default:
		return false
	}
}
