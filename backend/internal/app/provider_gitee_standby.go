package app

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"yingce/backend/internal/protocol"
)

// A server-written task event stores the slot before backup dispatch: recovery must
// never query a backup-owned task with a different principal, nor create it again.
const giteeStandbyMarker = "Gitee H3 创建任务已选择备用 API Key"

type giteeNoRedirect struct{}
type giteeCreateFunc func(context.Context, canvasGenerationInput, protocol.RequestSpec) ([]byte, *protocol.Result, error)

func officialGitee(config providerConfig) bool {
	return config.InterfaceType == giteeH3Protocol && strings.TrimSuffix(config.BaseURL, "/") == "https://ai.gitee.com"
}

func giteeBackupKey(c providerConfig) string {
	key := strings.TrimSpace(c.SecretKey)
	if key == strings.TrimSpace(c.APIKey) {
		return ""
	}
	return key
}

func giteeRejectedPrimary(err error) bool {
	var e providerHTTPError
	if !errors.As(err, &e) || e.RetryAfter > 0 || (e.StatusCode != http.StatusUnauthorized && e.StatusCode != http.StatusPaymentRequired) {
		return false
	}
	// Even a rejection must not be replayed if the response identifies a possible task.
	if id, parseErr := extractProviderTaskID([]byte(e.Body)); id != "" || parseErr != nil {
		return false
	}
	return true
}

func createWithGiteeStandby(ctx context.Context, input canvasGenerationInput, spec protocol.RequestSpec, send giteeCreateFunc) ([]byte, *protocol.Result, bool, error) {
	c := input.Config
	dest, _ := protocolRequestURL(c.BaseURL, spec)
	eligible := officialGitee(c) && giteeBackupKey(c) != "" && spec.Method == "POST" && dest == "https://ai.gitee.com/v1/async/videos/generations"
	if eligible {
		ctx = context.WithValue(ctx, giteeNoRedirect{}, true)
	}
	body, result, err := send(ctx, input, spec)
	if !eligible || !giteeRejectedPrimary(err) || ctx.Err() != nil {
		return body, result, false, err
	}
	meta, _ := ctx.Value(providerAnalyticsKey{}).(providerAnalyticsContext)
	if meta.Service == nil || meta.UserID == "" || meta.TaskID == "" || meta.ProviderRequestID != "" {
		return body, result, false, err
	}
	if logErr := meta.Service.log(meta.UserID, meta.TaskID, "info", giteeStandbyMarker, c.ChannelID); logErr != nil {
		return nil, nil, false, errors.New("无法保存 Gitee 凭据槽位，未使用备用 Key 提交")
	}
	input.Config.APIKey = giteeBackupKey(c)
	input.Config.SecretKey = ""
	body, result, err = send(ctx, input, spec)
	return body, result, true, err
}

func giteeTaskUsesStandby(ctx context.Context, c providerConfig) (bool, error) {
	if !officialGitee(c) {
		return false, nil
	}
	m, _ := ctx.Value(providerAnalyticsKey{}).(providerAnalyticsContext)
	if m.Service == nil || m.TaskID == "" {
		return false, nil
	}
	logs, err := m.Service.repo.TaskLogs(m.UserID, m.TaskID)
	if err != nil {
		return false, errors.New("读取 Gitee 任务凭据槽位失败")
	}
	for _, l := range logs {
		if l.Message == giteeStandbyMarker && l.Payload == c.ChannelID {
			return true, nil
		}
	}
	return false, nil
}

func pollWithGiteeSlot(ctx context.Context, c providerConfig, spec protocol.RequestSpec, backup bool) ([]byte, error) {
	if backup {
		var err error
		c, err = giteeStandbyPollConfig(c, spec)
		if err != nil {
			return nil, err
		}
		ctx = context.WithValue(ctx, giteeNoRedirect{}, true)
	}
	return executeProtocolRequest(ctx, c, spec)
}

func giteeStandbyPollConfig(c providerConfig, spec protocol.RequestSpec) (providerConfig, error) {
	raw, err := protocolRequestURL(c.BaseURL, spec)
	u, parseErr := url.Parse(raw)
	if err != nil || parseErr != nil || !officialGitee(c) || spec.Method != "GET" || u.Scheme != "https" || u.Host != "ai.gitee.com" || u.User != nil || u.RawQuery != "" || !strings.HasPrefix(u.Path, "/api/v1/task/") {
		return providerConfig{}, errors.New("Gitee 备用凭据只允许查询官方任务端点")
	}
	id := strings.TrimPrefix(u.Path, "/api/v1/task/")
	if id == "" || strings.Contains(id, "/") || id == "." || id == ".." {
		return providerConfig{}, errors.New("无效的 Gitee 任务路径")
	}
	c.APIKey = giteeBackupKey(c)
	if c.APIKey == "" {
		return providerConfig{}, errors.New("此 Gitee 任务由备用 Key 创建，请恢复该凭据后查询；不会重新提交")
	}
	c.SecretKey = ""
	return c, nil
}
