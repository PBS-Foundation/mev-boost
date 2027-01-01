package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDelegateConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	const (
		store    = "../testdata/delegated_auth/keystore.json"
		password = "../testdata/delegated_auth/password.txt"
		pub      = "8b5602ce59fb113eec6a6d917909b45e10560e69a4caa384d9006ab4fa1616c4883f89b4c731fcc932fac1b3b8bf82d6"
	)
	write := func(file, content string) {
		t.Helper()
		require.NoError(t, os.WriteFile(file, []byte(content), 0o600))
	}
	write(path, "{}")
	cfg, err := LoadConfigFile(path)
	require.NoError(t, err)
	require.Nil(t, cfg.DelegateKey)

	yaml := fmt.Sprintf("delegate_key:\n  pubkey: '0x%s'\n  keystore: %s\n  password: %s\n", pub, store, password)
	write(path, yaml)
	cfg, err = LoadConfigFile(path)
	require.NoError(t, err)
	require.Equal(t, "0x"+pub, cfg.DelegateKey.PublicKey().String())

	wrong := filepath.Join(dir, "wrong.txt")
	write(wrong, "wrong")
	write(path, strings.ReplaceAll(yaml, password, wrong))
	_, err = LoadConfigFile(path)
	require.ErrorIs(t, err, errDecrypt)

	other := strings.Repeat("00", 48)
	badPin := strings.ReplaceAll(yaml, pub, other)
	write(path, badPin)
	_, err = LoadConfigFile(path)
	require.ErrorIs(t, err, errKeyMismatch)

	data, err := os.ReadFile(store)
	require.NoError(t, err)
	modified := filepath.Join(dir, "keystore.json")
	write(path, strings.ReplaceAll(badPin, store, modified))
	write(modified, strings.ReplaceAll(string(data), pub, other))
	_, err = LoadConfigFile(path)
	require.ErrorIs(t, err, errKeyMismatch)

	write(path, strings.ReplaceAll(yaml, store, modified))
	for _, field := range []string{"iv", "kdf", "params"} {
		write(modified, strings.ReplaceAll(string(data), `"`+field+`"`, `"missing"`))
		_, err = LoadConfigFile(path)
		require.ErrorIs(t, err, errKeystore, field)
	}

	// a password written inline, where the file path belongs, stays out of the error
	write(path, strings.ReplaceAll(yaml, password, "hunter2-inline-secret"))
	_, err = LoadConfigFile(path)
	require.ErrorIs(t, err, errPasswordFile)
	require.NotContains(t, err.Error(), "hunter2-inline-secret")
	require.Contains(t, err.Error(), "no such file")

	write(path, "delegate_key: {}")
	_, err = LoadConfigFile(path)
	require.ErrorIs(t, err, errDelegateConfig)
}

func TestValidCryptoBoundsScrypt(t *testing.T) {
	crypto := func(n, r, p float64) map[string]any {
		return map[string]any{
			"cipher":   map[string]any{"params": map[string]any{"iv": strings.Repeat("0", 32)}},
			"checksum": map[string]any{"function": "sha256"},
			"kdf":      map[string]any{"function": "scrypt", "params": map[string]any{"dklen": float64(32), "n": n, "r": r, "p": p}},
		}
	}
	require.True(t, validCrypto(crypto(262144, 8, 1)), "the EIP-2335 default")
	require.False(t, validCrypto(crypto(2, 1<<21, 8)), "128*r*p bytes would be 2 GiB")
	require.False(t, validCrypto(crypto(2, 1, 1<<24)))
	require.False(t, validCrypto(crypto(1<<23, 1, 1)), "128*n*r bytes would be 1 GiB")
}
