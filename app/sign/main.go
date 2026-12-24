// Makes the key that releases are signed with, and signs them. The key's file must never be in the repository.
//
//	go run ./app/sign new <key file>                                  makes a key and prints its public half
//	go run ./app/sign public <key file>                               prints the public half again
//	go run ./app/sign release <key file> <version> <folder> <mac zip> <windows exe>   writes <folder>/update.signed
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func main() {
	if len(os.Args) < 3 {
		must(fmt.Errorf("say new, public or release, and the key's file"))
	}
	what, file := os.Args[1], os.Args[2]
	if what == "new" {
		_, private, err := ed25519.GenerateKey(nil)
		must(err)
		out, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // never over an old key
		must(err)
		_, err = out.WriteString(base64.StdEncoding.EncodeToString(private.Seed()))
		must(err)
		must(out.Close())
	}
	text, err := os.ReadFile(file)
	must(err)
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(text)))
	must(err)
	if len(seed) != ed25519.SeedSize {
		must(fmt.Errorf("%s is not a key", file))
	}
	private := ed25519.NewKeyFromSeed(seed)
	if what != "release" {
		fmt.Println(base64.StdEncoding.EncodeToString(private.Public().(ed25519.PublicKey)))
		return
	}
	if len(os.Args) != 7 {
		must(fmt.Errorf("a release needs the key, version, folder, Mac zip and Windows program"))
	}
	folder, files, sums := os.Args[4], map[string]string{"darwin": os.Args[5], "windows": os.Args[6]}, map[string]string{}
	for system, name := range files {
		data, err := os.ReadFile(filepath.Join(folder, name))
		must(err)
		sum := sha256.Sum256(data)
		sums[system] = hex.EncodeToString(sum[:])
	}
	body, err := json.Marshal(map[string]any{"version": os.Args[3], "files": files, "sums": sums})
	must(err)
	signature := base64.StdEncoding.EncodeToString(ed25519.Sign(private, body))
	must(os.WriteFile(filepath.Join(folder, "update.signed"), append([]byte(signature+"\n"), body...), 0o644))
}
