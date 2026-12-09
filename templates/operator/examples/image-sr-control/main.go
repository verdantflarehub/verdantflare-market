package main

import (
	"log"
	"net/http"
	"os"

	"github.com/verdantflarehub/verdantflare-operator-template/pkg/operatorapp"
)

// Copyable example scaffold for a lightweight CPU-only Operator App control plane.
func main() {
	appID := os.Getenv("VF_APP_ID")
	if appID == "" {
		appID = "image-sr"
	}
	runtimeURL := os.Getenv("STATION_RUNTIME_URL")
	tokenPath := os.Getenv("OPERATOR_ENGINE_TOKEN_PATH")
	if tokenPath == "" {
		tokenPath = "/var/run/secrets/verdantflare/operator-engine/token"
	}

	srv := operatorapp.NewServer(operatorapp.Config{
		AppID: appID,
		Store: &operatorapp.MemoryTaskStore{},
		Runtime: &operatorapp.HTTPRuntimeProxy{
			BaseURL: runtimeURL,
			AppID:   appID,
			TokenReader: func() (string, error) {
				b, err := os.ReadFile(tokenPath)
				return string(b), err
			},
		},
	})

	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("operator control plane %s listening on %s", appID, addr)
	if err := http.ListenAndServe(addr, srv); err != nil {
		log.Fatal(err)
	}
}
