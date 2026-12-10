package app

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestLitterboxOneHourUpload(t *testing.T) {
	for _, link := range []string{"https://litter.catbox.moe/abc123.png", "https://evil.example/abc.png", "https://litter.catbox.moe/abc.mov", "https://litter.catbox.moe/abc.png?token=x"} {
		client := &http.Client{Transport: uguuTestTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != "https://litterbox.catbox.moe/resources/internals/api.php" || r.Method != "POST" || r.Header.Get("Authorization") != "" {
				t.Fatal("invalid upload route or headers")
			}
			if err := r.ParseMultipartForm(4096); err != nil {
				t.Fatal(err)
			}
			if r.FormValue("reqtype") != "fileupload" || r.FormValue("time") != "1h" {
				t.Fatal("missing one-hour contract")
			}
			f, h, err := r.FormFile("fileToUpload")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			b, _ := io.ReadAll(f)
			if string(b) != "sample" || h.Filename != "reference.png" {
				t.Fatal("incorrect file")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(link + "\n"))}, nil
		})}
		got, err := uploadRelay(context.Background(), client, []byte("sample"), "image/png", true)
		if strings.HasSuffix(link, "abc123.png") {
			if got != link || err != nil {
				t.Fatal(got, err)
			}
		} else if err == nil {
			t.Fatal("unexpected link accepted")
		}
	}
}
