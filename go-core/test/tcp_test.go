package test

import (
	"encoding/json"
	"net"
	"testing"

	"github.com/bimal009/distributed-file-system/cmd/coordinator"
)

func TestTCP(t *testing.T) {
	conn, err := net.Dial("tcp", "localhost:9091")
	if err != nil {
		t.Fatalf("failed to connect: %v", err)
	}
	defer conn.Close()

	t.Log("Connected to server")

	msg := "HEALTH\n"

	_, err = conn.Write([]byte(msg))
	if err != nil {
		t.Fatalf("failed to write: %v", err)
	}

	t.Logf("Sent: %s", msg)

	buffer := make([]byte, 4096)

	n, err := conn.Read(buffer)
	if err != nil {
		t.Fatalf("failed to read response: %v", err)
	}

	response := buffer[:n]
	t.Logf("Received: %s", response)

	var stats []coordinator.HealthStats
	if err := json.Unmarshal(response, &stats); err != nil {
		t.Fatalf("expected a JSON health stats array, got %q: %v", response, err)
	}
}
