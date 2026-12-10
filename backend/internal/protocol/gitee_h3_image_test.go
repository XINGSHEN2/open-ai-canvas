package protocol

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestGiteeH3ImageInstallablePackage(t *testing.T) {
	dir := "../../../deploy/gitee-h3-image/"
	data, err := os.ReadFile(dir + "gitee-h3-image.yingce-plugin")
	if os.IsNotExist(err) {
		t.Skip("run deploy/gitee-h3-image/package.py to validate the binary artifact")
	}
	if err != nil {
		t.Fatal(err)
	}
	p, err := ParsePluginPackage(data)
	if err != nil {
		t.Fatal(err)
	}
	var packed, source map[string]any
	plain, err := os.ReadFile(dir + "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []struct {
		data []byte
		obj  *map[string]any
	}{{plain, &source}, {p.ManifestRaw, &packed}} {
		if err = json.Unmarshal(input.data, input.obj); err != nil {
			t.Fatal(err)
		}
	}
	if packed["documentation"] == nil {
		t.Fatal("package lacks installation and data disclosure documentation")
	}
	delete(packed, "documentation")
	if !reflect.DeepEqual(packed, source) {
		t.Fatal("installed manifest differs from source")
	}
	providers, err := LoadInstalledProviders(p.ManifestRaw, nil)
	if err != nil || len(providers) != 1 || providers[0].Metadata().ID != "gitee-h3-image" {
		t.Fatalf("package not loadable: %v", err)
	}
}

func giteeImageAdapter(t *testing.T) Adapter {
	t.Helper()
	raw, err := os.ReadFile("../../../deploy/gitee-h3-image/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	providers, err := LoadInstalledProviders(raw, nil)
	if err != nil || len(providers) != 1 {
		t.Fatalf("load: %v, count=%d", err, len(providers))
	}
	a := providers[0]
	if a.Metadata().ID != "gitee-h3-image" || a.Metadata().RequiresPublicMediaURLs {
		t.Fatal("unexpected provider or public relay enabled")
	}
	return a
}

func TestGiteeH3ImageRoutes(t *testing.T) {
	a := giteeImageAdapter(t)
	for _, size := range []string{"1024x1024", "2048x2048"} {
		for _, edit := range []bool{false, true} {
			name := "generate"
			if edit {
				name = "edit"
			}
			t.Run(name+"/"+size, func(t *testing.T) {
				in := GenerationRequest{Capability: CapabilityImage, Model: "minimax-h3-image", Prompt: "把彩球改成蓝色", AspectRatio: size, ImageCount: 1}
				tier := map[string]string{"1024x1024": "1k", "2048x2048": "2k"}[size]
				in.ImageParameters = map[string]any{"count": 1, "imageResolution": tier, "size": size}
				ref := MediaReference{Name: "private-name.png", URL: "/api/resources/owned/content", DataURL: "data:image/png;base64,AQID", MIMEType: "image/png", Role: "edit_source"}
				if edit {
					in.Images = []MediaReference{ref}
				}
				s, err := a.BuildCreate(context.Background(), RequestContext{Request: in})
				if err != nil {
					t.Fatal(err)
				}
				b := manifestTestBody(t, s)
				wantBody := map[string]any{"model": in.Model, "prompt": in.Prompt, "size": size, "negative_prompt": "", "num_inference_steps": float64(6), "seed": float64(0)}
				if s.Method != "POST" || s.Auth.Type != "bearer" || s.Auth.Field != "apiKey" || !reflect.DeepEqual(b, wantBody) {
					t.Fatalf("unexpected contract: %#v %#v", s, b)
				}
				if edit {
					if s.Path != "/v1/async/images/edits" || s.ContentType != "multipart/form-data" || len(s.Files) != 1 {
						t.Fatalf("edit: %#v %#v", s, b)
					}
					f := s.Files[0]
					if f.Name != "image" || f.Filename != "reference.png" || f.MIMEType != ref.MIMEType || f.Reference.DataURL != ref.DataURL {
						t.Fatalf("wrong upload: %#v", f)
					}
				} else if s.Path != "/v1/async/images/generations" || s.ContentType != "application/json" || len(s.Files) != 0 {
					t.Fatalf("generation: %#v %#v", s, b)
				}
				raw, _ := json.Marshal(b)
				for _, token := range []string{"private-name", "data:image", "/api/resources", "output_dir", "image_url", "response_format"} {
					if strings.Contains(string(raw), token) {
						t.Fatalf("unexpected field or private data in body: %s", token)
					}
				}
			})
		}
	}
}

func TestGiteeH3ImageOptions(t *testing.T) {
	a := giteeImageAdapter(t)
	for _, tc := range []struct{ size, tier, want string }{
		{"", "", "1024x1024"}, {"1:1", "2K", "2048x2048"}, {"", "2k", "2048x2048"}, {"2048x2048", "2k", "2048x2048"},
		{"16:9", "", ""}, {"512x512", "", ""}, {"1024x1024", "2k", ""}, {"2048x2048", "1K", ""}, {"", "4k", ""},
	} {
		r := GenerationRequest{Capability: CapabilityImage, Model: "minimax-h3-image", Prompt: "test", AspectRatio: tc.size, Resolution: tc.tier}
		spec, err := a.BuildCreate(context.Background(), RequestContext{Request: r})
		if tc.want == "" {
			if err == nil {
				t.Fatalf("accepted %q/%q", tc.size, tc.tier)
			}
			continue
		}
		if err != nil || manifestTestBody(t, spec)["size"] != tc.want {
			t.Fatalf("%q/%q: %#v %v", tc.size, tc.tier, spec.Body, err)
		}
	}
	r := GenerationRequest{Model: "minimax-h3-image", Prompt: strings.Repeat("字", 2000)}
	if _, err := a.BuildCreate(context.Background(), RequestContext{Request: r}); err != nil {
		t.Fatal("2000 Unicode characters rejected:", err)
	}
	for _, change := range []func(*GenerationRequest){
		func(r *GenerationRequest) { r.Model = "minimax-h3-image-gitee" },
		func(r *GenerationRequest) { r.Prompt = "  " },
		func(r *GenerationRequest) { r.Prompt += "字" },
		func(r *GenerationRequest) { r.ImageCount = 2 },
		func(r *GenerationRequest) { r.Images = []MediaReference{{}, {}} },
		func(r *GenerationRequest) { r.Images = []MediaReference{{Role: "mask"}} },
		func(r *GenerationRequest) { r.Videos = []MediaReference{{}} },
		func(r *GenerationRequest) { r.Audios = []MediaReference{{}} },
	} {
		invalid := r
		change(&invalid)
		if _, err := a.BuildCreate(context.Background(), RequestContext{Request: invalid}); err == nil {
			t.Fatal("invalid generation accepted")
		}
	}
}

func TestGiteeH3ImageFileField(t *testing.T) {
	a := giteeImageAdapter(t)
	for mime, name := range map[string]string{"image/jpeg": "reference.jpg", "image/webp": "reference.webp", "image/png": "reference.png"} {
		ref := MediaReference{Name: "owner-identifying-original-name", MIMEType: mime, DataURL: "data:" + mime + ";base64,AQID", Role: "edit_source"}
		spec, err := a.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Capability: CapabilityImage, Model: "minimax-h3-image", Prompt: "编辑", Images: []MediaReference{ref}}})
		if err != nil || len(spec.Files) != 1 || spec.Files[0].Filename != name || spec.Files[0].MIMEType != mime || spec.Files[0].Reference.DataURL != ref.DataURL {
			t.Fatalf("incorrect %s field: %v %#v", mime, err, spec.Files)
		}
	}
}

func TestGiteeH3ImageDualReferences(t *testing.T) {
	a := giteeImageAdapter(t)
	in := GenerationRequest{Model: "minimax-h3-image", Prompt: "merge", Images: []MediaReference{
		{MIMEType: "image/png", DataURL: "data:image/png;base64,AQID"},
		{MIMEType: "image/jpeg", DataURL: "data:image/jpeg;base64,BAUG"},
	}}
	s, err := a.BuildCreate(context.Background(), RequestContext{Request: in})
	if err != nil || len(s.Files) != 2 {
		t.Fatalf("two references: %v %#v", err, s.Files)
	}
	for i, f := range s.Files {
		if f.Name != "image" || f.Filename != []string{"reference.png", "reference-2.jpg"}[i] || f.MIMEType != in.Images[i].MIMEType || f.Reference.DataURL != in.Images[i].DataURL {
			t.Fatalf("wrong multipart order or metadata at %d", i)
		}
	}
	in.Images[1].Role = "mask"
	if _, err := a.BuildCreate(context.Background(), RequestContext{Request: in}); err == nil {
		t.Fatal("accepted second image as mask")
	}
}

func TestGiteeH3ImageTaskLifecycle(t *testing.T) {
	a := giteeImageAdapter(t)
	ctx := context.Background()
	created, err := a.ParseCreate(ctx, []byte(`{"task_id":"upstream-1","status":"waiting"}`))
	if err != nil || created.TaskID != "upstream-1" || created.Status != StatusPending || created.Result != nil {
		t.Fatalf("%#v %v", created, err)
	}
	p := PollContext{TaskID: created.TaskID, BaseURL: "https://ai.gitee.com"}
	s, err := a.BuildPoll(ctx, p)
	if err != nil || s.Method != "GET" || s.Path != "/api/v1/task/upstream-1" || s.Auth.Type != "bearer" || len(s.Files) > 0 || s.Body != nil {
		t.Fatalf("%#v %v", s, err)
	}
	for _, tc := range []struct {
		raw      string
		status   Status
		hasImage bool
	}{
		{`{"status":"waiting"}`, StatusPending, false},
		{`{"status":"in_progress","output":{"file_url":"https://example.org/not-ready.png"}}`, StatusProcessing, false},
		{`{"status":"success","output":{"file_url":"https://example.org/image.png"}}`, StatusSucceeded, true},
		{`{"status":"success","message":"ok","output":{}}`, StatusFailed, false},
		{`{"status":"failure","error":{"message":"bad input"}}`, StatusFailed, false},
		{`{"status":"failure","output":{"error":{"code":400,"message":"input descriptor rejected"}}}`, StatusFailed, false},
		{`{"status":"cancelled"}`, StatusCancelled, false},
	} {
		state, err := a.ParsePoll(ctx, p, []byte(tc.raw))
		if err != nil || state.Status != tc.status || state.TaskID != p.TaskID || (state.Result != nil) != tc.hasImage {
			t.Fatalf("%s -> %#v %v", tc.raw, state, err)
		}
		if tc.hasImage && (len(state.Result.Images) != 1 || state.Result.Images[0].URL != "https://example.org/image.png" || !state.Result.Images[0].Ephemeral || state.Message != "") {
			t.Fatalf("invalid final image: %#v", state)
		}
		if state.Status == StatusFailed && (state.Message == "" || state.Message == "ok") {
			t.Fatal("failure lost its reason")
		}
		if strings.Contains(tc.raw, "input descriptor rejected") && state.Message != "input descriptor rejected" {
			t.Fatalf("nested provider error was hidden: %q", state.Message)
		}
	}
}
