// Command vapid prints a new VAPID key pair for Web Push, as .env lines.
//
//	go run ./cmd/vapid >> .env
package main

import (
	"fmt"
	"os"

	"github.com/MRashedHossain/pocket/internal/notify"
)

func main() {
	pub, priv, err := notify.GenerateVAPIDKeys()
	if err != nil {
		fmt.Fprintln(os.Stderr, "vapid:", err)
		os.Exit(1)
	}
	fmt.Printf("VAPID_PUBLIC_KEY=%s\nVAPID_PRIVATE_KEY=%s\n", pub, priv)
}
