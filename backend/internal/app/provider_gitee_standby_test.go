package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"yingce/backend/internal/model"
	"yingce/backend/internal/protocol"
)

func TestGiteeStandbyPolicy(t *testing.T) {
	for _, s := range []int{400, 403, 404, 408, 409, 422, 429, 500, 502, 503, 504} {
		if giteeRejectedPrimary(providerHTTPError{StatusCode: s}) {
			t.Fatal(s)
		}
	}
	for _, s := range []int{401, 402} {
		if !giteeRejectedPrimary(providerHTTPError{StatusCode: s}) {
			t.Fatal(s)
		}
	}
	for _, e := range []error{nil, context.DeadlineExceeded, errors.New("401"), providerHTTPError{StatusCode: 401, Body: `{"data":{"task_id":"known"}}`}, providerHTTPError{StatusCode: 402, RetryAfter: time.Minute}} {
		if giteeRejectedPrimary(e) {
			t.Fatal("ambiguous/accepted/throttled should not replay")
		}
	}
}

func TestGiteeStandbyDispatchAndRecovery(t *testing.T) {
	s, db := newChannelModelTestService(t)
	if err := db.AutoMigrate(&model.TaskLog{}); err != nil {
		t.Fatal(err)
	}
	cfg := providerConfig{ChannelID: "test-channel", InterfaceType: giteeH3Protocol, BaseURL: "https://ai.gitee.com", APIKey: "fake-primary", SecretKey: "fake-secondary"}
	spec := protocol.RequestSpec{Path: "/v1/async/videos/generations", Method: "POST"}
	poll := protocol.RequestSpec{Path: "/api/v1/task/test", Method: "GET"}
	for _, tc := range []struct {
		id     string
		err    error
		key    string
		count  int
		backup bool
	}{
		{"ok", nil, cfg.SecretKey, 1, false}, {"auth", providerHTTPError{StatusCode: 401}, cfg.SecretKey, 2, true}, {"balance", providerHTTPError{StatusCode: 402}, cfg.SecretKey, 2, true}, {"empty", providerHTTPError{StatusCode: 401}, "", 1, false}, {"same", providerHTTPError{StatusCode: 401}, cfg.APIKey, 1, false}, {"uncertain", context.DeadlineExceeded, cfg.SecretKey, 1, false}, {"rejected-twice", providerHTTPError{StatusCode: 401}, cfg.SecretKey, 2, true},
	} {
		t.Run(tc.id, func(t *testing.T) {
			c := cfg
			c.SecretKey = tc.key
			ctx := context.WithValue(context.Background(), providerAnalyticsKey{}, providerAnalyticsContext{Service: s, TaskID: tc.id, UserID: "owner"})
			n := 0
			_, _, backup, err := createWithGiteeStandby(ctx, canvasGenerationInput{Config: c}, spec, func(ctx context.Context, in canvasGenerationInput, _ protocol.RequestSpec) ([]byte, *protocol.Result, error) {
				n++
				if n == 1 {
					if in.Config.APIKey != cfg.APIKey {
						t.Fatal("not primary")
					}
					return nil, nil, tc.err
				}
				if in.Config.APIKey != cfg.SecretKey || ctx.Value(giteeNoRedirect{}) != true {
					t.Fatal("incorrect standby request")
				}
				pinned, e := giteeTaskUsesStandby(ctx, c)
				if e != nil || !pinned {
					t.Fatal("dispatch before journal")
				}
				if tc.id == "rejected-twice" {
					return nil, nil, tc.err
				}
				return []byte(`{"task_id":"test"}`), nil, nil
			})
			if n != tc.count || backup != tc.backup || ((err != nil) != (tc.err != nil && (n == 1 || tc.id == "rejected-twice"))) {
				t.Fatalf("dispatch count=%d backup=%t err=%v", n, backup, err)
			}
			recovered, e := giteeTaskUsesStandby(ctx, c)
			if e != nil || recovered != tc.backup {
				t.Fatal("wrong recovered slot")
			}
			if recovered {
				pc, e := giteeStandbyPollConfig(c, poll)
				if e != nil || pc.APIKey != cfg.SecretKey {
					t.Fatal("poll did not reuse key", e)
				}
			}
			logs, e := s.repo.TaskLogs("owner", tc.id)
			if e != nil {
				t.Fatal(e)
			}
			for _, l := range logs {
				if strings.Contains(l.Message+l.Payload, "fake-") {
					t.Fatal("credentials in journal")
				}
			}
		})
	}
	for _, path := range []string{"/api/v1/task/../private", "/foo", "/api/v1/task/abc?key=test"} {
		poll.Path = path
		if _, err := giteeStandbyPollConfig(cfg, poll); err == nil {
			t.Fatal("accepted", path)
		}
	}
}
