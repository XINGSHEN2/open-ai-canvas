package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"yingce/backend/internal/protocol"
)

// Exercises the normal provider HTTP encoder, async task loop and result downloader.
// Both the provider and its separate asset origin are local fixtures, never Gitee.
func TestGiteeH3ImageHostRoundTrip(t *testing.T) {
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "127.0.0.1")
	source, err := os.ReadFile("../../../deploy/gitee-h3-image/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	adapters, err := protocol.LoadInstalledProviders(source, nil)
	if err != nil || len(adapters) != 1 {
		t.Fatalf("load: %v", err)
	}
	modelJSON, err := os.ReadFile("../../../deploy/gitee-h3-image/model.json")
	if err != nil {
		t.Fatal(err)
	}
	var m ChannelModelRequest
	if err = json.Unmarshal(modelJSON, &m); err != nil {
		t.Fatal(err)
	}
	reg, err := protocol.NewRegistry(adapters...)
	if err != nil {
		t.Fatal(err)
	}
	capability, err := NormalizeModelCapabilityConfigForModel(m.Capability, m.Protocol, m.ProviderModelKey, m.CapabilityConfig, reg)
	if err != nil || len(capability.Image.Size.Presets) != 2 || capability.Image.References.MaxImages != 2 {
		t.Fatalf("invalid model capability: %v", err)
	}
	spec, err := CapabilitySpecFromModelCapabilityConfig(capability, "image")
	if err != nil {
		t.Fatal(err)
	}
	if rejected := MatchCapability(spec, ModelRequestIntent{Capability: "image", Inputs: map[string]int{"image": 3}}); rejected.Matched {
		t.Fatal("catalog admits three references")
	}
	png, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jY9sAAAAASUVORK5CYII=")
	if err != nil {
		t.Fatal(err)
	}
	fixtureData := dataURL("image/png", png)
	for _, size := range []string{"1024x1024", "2048x2048"} {
		for _, edit := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/edit=%v", size, edit), func(t *testing.T) {
				var submissions, polls, downloads atomic.Int32
				assets := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					downloads.Add(1)
					if r.Method != "GET" || r.URL.Path != "/out.png" || r.Header.Get("Authorization") != "" {
						t.Error("unexpected download path, method, or credentials")
					}
					w.Header().Set("Content-Type", "image/png")
					w.Write(png)
				}))
				defer assets.Close()
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					if r.Header.Get("Authorization") != "Bearer fixture-key" {
						t.Error("missing channel auth")
					}
					switch {
					case r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/v1/async/images/"):
						submissions.Add(1)
						if edit {
							if r.URL.Path != "/v1/async/images/edits" || !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data; boundary=") {
								t.Error("invalid edit path or boundary")
							}
							f, h, e := r.FormFile("image")
							if e != nil {
								t.Error(e)
								http.Error(w, "invalid form", 400)
								return
							}
							defer f.Close()
							if data, e := io.ReadAll(f); e != nil || !bytes.Equal(data, png) || h.Header.Get("Content-Type") != "image/png" || h.Filename != "reference.png" {
								t.Error("reference file was changed or mislabeled")
							}
						if r.FormValue("size") != size || r.FormValue("model") != m.ProviderModelKey || r.FormValue("prompt") != "test" || len(r.MultipartForm.File) != 1 ||
							r.MultipartForm.Value["width"] != nil || r.MultipartForm.Value["height"] != nil || r.FormValue("seed") != "0" || r.FormValue("num_inference_steps") != "6" ||
							len(r.MultipartForm.Value["negative_prompt"]) != 1 || r.FormValue("negative_prompt") != "" || len(r.MultipartForm.Value) != 6 {
								t.Error("wrong edit fields")
							}
						} else {
							var b map[string]any
						if r.URL.Path != "/v1/async/images/generations" || r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&b) != nil || b["size"] != size || b["model"] != m.ProviderModelKey || b["num_inference_steps"] != float64(6) ||
							b["seed"] != float64(0) || b["width"] != nil || b["height"] != nil || b["negative_prompt"] != "" || len(b) != 6 {
								t.Error("wrong generation request")
							}
						}
						fmt.Fprint(w, `{"status":"waiting","task_id":"fixture-task"}`)
					case r.Method == "GET" && r.URL.Path == "/api/v1/task/fixture-task":
						if polls.Add(1) == 1 {
							fmt.Fprint(w, `{"status":"in_progress"}`)
							return
						}
						json.NewEncoder(w).Encode(map[string]any{"status": "success", "output": map[string]string{"file_url": assets.URL + "/out.png"}})
					default:
						http.NotFound(w, r)
					}
				}))
				defer upstream.Close()
				input := canvasGenerationInput{Mode: "image", Prompt: "test", Config: providerConfig{ChannelID: "fixture", BaseURL: upstream.URL, Model: m.ProviderModelKey, InterfaceType: m.Protocol, APIKey: "fixture-key", Size: size, Count: "1"}, ImageCapability: capability.Image}
				tier := map[string]string{"1024x1024": "1k", "2048x2048": "2k"}[size]
				input.Config.ImageResolution = tier
				input.Config.ImageParameters = map[string]any{"size": size, "count": 1, "imageResolution": tier}
				references, operation := 0, "text_to_image"
				if edit {
					references, operation = 1, "image_to_image"
				}
				if match := MatchCapability(spec, ModelRequestIntent{Capability: "image", Operation: operation, Inputs: map[string]int{"image": references}, Options: map[string]any{"size": size, "imageResolution": tier, "count": 1}}); !match.Matched {
					t.Fatalf("creative catalog rejected combination: %#v", match)
				}
				if e := applyImageParameterValues(&input.Config, capability.Image); e != nil {
					t.Fatal(e)
				}
				if edit {
					input.ReferenceImages = []providerMedia{{Name: "sensitive-original-name.png", MimeType: "image/png", DataURL: fixtureData}}
				}
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				policy := declarativeProtocolPollPolicy("image")
				policy.Interval = time.Millisecond
				result, e := runProtocolAdapterTaskWithPolicy(ctx, input, adapters[0], policy)
				if e != nil {
					t.Fatal(e)
				}
				images := creationMaps(result["images"])
				if len(images) != 1 || images[0]["dataUrl"] != fixtureData || submissions.Load() != 1 || polls.Load() != 2 || downloads.Load() != 1 {
					t.Fatalf("incorrect result/counts: submit %d poll %d download %d", submissions.Load(), polls.Load(), downloads.Load())
				}
			})
		}
	}
}
