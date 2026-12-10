package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"yingce/backend/internal/model"
)

type uguuTestTransport func(*http.Request) (*http.Response, error)

func (f uguuTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestUguuUploadContract(t *testing.T) {
	client := &http.Client{Transport: uguuTestTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != uguuEndpoint || r.Header.Get("Authorization") != "" {
			t.Fatal("unexpected endpoint or credential leak")
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatal(err)
		}
		defer r.MultipartForm.RemoveAll()
		if r.FormValue("time") != "" || r.FormValue("reqtype") != "" {
			t.Fatal("legacy fields sent")
		}
		file, header, err := r.FormFile("files[]")
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		body, _ := io.ReadAll(file)
		if string(body) != "image-data" || header.Filename != "reference.png" {
			t.Fatal("incorrect file")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"success":true,"files":[{"url":"https://h.uguu.se/example.png"}]}`))}, nil
	})}
	link, err := uploadUguu(context.Background(), client, []byte("image-data"), "image/png")
	if err != nil || link != "https://h.uguu.se/example.png" {
		t.Fatalf("%s %v", link, err)
	}
}

func TestUguuMOVUploadContract(t *testing.T) {
	client := &http.Client{Transport: uguuTestTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != uguuEndpoint || r.Header.Get("Authorization") != "" { t.Fatal("unexpected endpoint or credentials") }
		if err := r.ParseMultipartForm(1 << 20); err != nil { t.Fatal(err) }
		defer r.MultipartForm.RemoveAll()
		file, header, err := r.FormFile("files[]")
		if err != nil { t.Fatal(err) }
		defer file.Close()
		body, _ := io.ReadAll(file)
		if header.Filename != "reference.mov" || string(body) != "mov-data" { t.Fatal("MOV renamed or modified") }
		return &http.Response{StatusCode:200, Body:io.NopCloser(strings.NewReader(`{"success":true,"files":[{"url":"https://h.uguu.se/reference.mov"}]}`))}, nil
	})}
	link, err := uploadUguu(context.Background(), client, []byte("mov-data"), "video/quicktime")
	if err != nil || link != "https://h.uguu.se/reference.mov" { t.Fatalf("%s %v",link,err) }
}

func TestUguuUnsupportedFormatDoesNotUpload(t *testing.T) {
	client := &http.Client{Transport: uguuTestTransport(func(*http.Request) (*http.Response,error) { t.Fatal("unsupported format uploaded"); return nil,nil })}
	if _,err := uploadUguu(context.Background(),client,[]byte("avi"),"video/x-msvideo"); err == nil { t.Fatal("unsupported format accepted") }
}

func TestUguuRejectsInvalidResponse(t *testing.T) {
	for _, raw := range []string{"http://h.uguu.se/x.png", "https://evil.example/x.png", "https://h.uguu.se@evil.example/x.png", "error uploading", "https://h.uguu.se/x.png?token=secret", "https://n.uguu.se.evil.example/x.png", "https://eviluguu.se/x.png", "https://n.uguu.se:8443/x.png", "https://n.uguu.se/x.png#fragment", "https://n.uguu.se/x.mov"} {
		t.Run(raw, func(t *testing.T) {
			client := &http.Client{Transport: uguuTestTransport(func(*http.Request) (*http.Response, error) {
				body, _ := json.Marshal(map[string]any{"success":true,"files":[]map[string]string{{"url":raw}}})
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
			})}
			if _, err := uploadUguu(context.Background(), client, []byte("x"), "image/png"); err == nil {
				t.Fatal("accepted invalid response")
			}
		})
	}
}

func TestUguuReturnedFileHosts(t *testing.T) {
	for _, host := range []string{"h.uguu.se", "n.uguu.se"} {
		t.Run(host, func(t *testing.T) {
			link := "https://" + host + "/reference.png"
			client := &http.Client{Transport: uguuTestTransport(func(*http.Request) (*http.Response, error) {
				body, _ := json.Marshal(map[string]any{"success":true,"files":[]map[string]string{{"url":link}}})
				return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(string(body)))},nil
			})}
			got, err := uploadUguu(context.Background(), client, []byte("png"), "image/png")
			if err != nil || got != link { t.Fatalf("%s: %v", got,err) }
		})
	}
}

func TestGiteeMediaRequiresConsent(t *testing.T) {
	var svc Service
	in := canvasGenerationInput{Config: providerConfig{InterfaceType: giteeH3Protocol}}
	if err := svc.prepareGiteeMedia(context.Background(), "user", &in); err == nil {
		t.Fatal("missing consent accepted")
	}
	in.Config.InterfaceType = "minimax-video"
	if err := svc.prepareGiteeMedia(context.Background(), "user", &in); err != nil {
		t.Fatal("local H3 changed")
	}
}

func TestGiteeCatalogWithoutResolutionControl(t *testing.T) {
	raw, err := os.ReadFile("../../../deploy/gitee-h3/model.json")
	if err != nil {
		t.Fatal(err)
	}
	var request ChannelModelRequest
	if err = json.Unmarshal(raw, &request); err != nil {
		t.Fatal(err)
	}
	spec, err := CapabilitySpecFromModelCapabilityConfig(request.CapabilityConfig, "video")
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(request.CapabilityConfig)
	defaults, err := channelModelDefaultOptions(model.ChannelModel{ModelKey: request.ModelKey, ProviderModelKey: request.ProviderModelKey, Protocol: model.ChannelInterfaceType(request.Protocol), Capability: "video", CapabilityConfigJSON: string(encoded)}, spec)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := defaults["vquality"]; ok {
		t.Fatal("unsupported resolution added")
	}
}

func TestGiteeTextSkipsPublicUpload(t *testing.T) {
	var svc Service
	input := canvasGenerationInput{Config: providerConfig{InterfaceType: giteeH3Protocol}, Metadata: map[string]any{"videoEditOperation": "text_to_video"}}
	if err := svc.prepareGiteeMedia(context.Background(), "user", &input); err != nil {
		t.Fatal(err)
	}
	input.ReferenceImages = []providerMedia{{ID: "a"}}
	if err := svc.prepareGiteeMedia(context.Background(), "user", &input); err == nil {
		t.Fatal("text task accepted a reference")
	}
}

func TestGiteeModeValidationBeforeUpload(t *testing.T) {
	for _, tc := range []struct {
		op     string
		images []providerMedia
		bad    bool
	}{
		{"image_to_video", []providerMedia{{ID: "a", Role: "first_frame"}, {ID: "b", Role: "last_frame"}}, false},
		{"image_to_video", []providerMedia{{ID: "a", Role: "first_frame"}, {ID: "b", Role: "first_frame"}}, true},
		{"image_to_video", []providerMedia{{ID: "a"}, {ID: "b"}}, true},
		{"reference_to_video", []providerMedia{{ID: "a", Role: "last_frame"}}, true},
		{"reference_to_video", nil, true},
	} {
		in := canvasGenerationInput{Metadata: map[string]any{"videoEditOperation": tc.op}, ReferenceImages: tc.images}
		err := validateGiteeMode(&in)
		if (err != nil) != tc.bad {
			t.Fatalf("%s: %v", tc.op, err)
		}
	}
}
