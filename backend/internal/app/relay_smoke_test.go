package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"testing"
	"time"
)

// Opt-in production-path test; never use project media or submit a generation.
func TestUguuRelayLiveSmoke(t *testing.T) {
	if os.Getenv("CANVAS_RUN_UGUU_SMOKE") != "1" {
		t.Skip("live upload disabled")
	}
	if os.Getenv("CANVAS_UGUU_PROXY_SOCKET") == "" {
		t.Fatal("missing relay socket")
	}
	data, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jh1sAAAAASUVORK5CYII=")
	if err != nil {
		t.Fatal(err)
	}
	link, err := uploadUguu(context.Background(), uguuUploadClient(), data, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	client := http.Client{Timeout: 25 * time.Second, Transport: &http.Transport{}, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(link)
	if err != nil {
		t.Fatal("direct download failed")
	}
	defer res.Body.Close()
	got, err := io.ReadAll(io.LimitReader(res.Body, int64(len(data)+1)))
	if err != nil || res.StatusCode != 200 || !bytes.Equal(data, got) {
		t.Fatalf("download verification failed: HTTP %d", res.StatusCode)
	}
}
