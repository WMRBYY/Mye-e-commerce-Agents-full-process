package app

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"

	"gorm.io/gorm"
)

const (
	MarketingExtensionCurrentVersion = "0.3.1"
	MarketingExtensionMinVersion     = "0.1.0"
	marketingPairingTTL              = 5 * time.Minute
	marketingDeviceOnlineWindow      = 3 * time.Minute
	marketingMediaTicketTTL          = 20 * time.Minute
)

// MarketingExtensionReleaseHighlights 描述当前内置扩展版本的核心升级点，供扩展端与工作台统一展示。
var MarketingExtensionReleaseHighlights = []string{
	"大屏作品同步自动采集真实视频封面并永久缓存至站内",
	"支持实时刷新播放、点赞、评论、收藏、分享等互动数据",
	"保留深曜石玻璃 UI、刷新检查更新与一键「重载插件」按钮",
}

var (
	marketingMediaSecretOnce sync.Once
	marketingMediaSecretKey  []byte
)

func marketingTicketSecret() []byte {
	marketingMediaSecretOnce.Do(func() {
		raw := strings.TrimSpace(os.Getenv("MEIYE_MARKETING_TICKET_SECRET"))
		if raw == "" {
			raw = strings.TrimSpace(os.Getenv("CANVAS_SESSION_SECRET"))
		}
		if raw == "" {
			var rnd [32]byte
			_, _ = rand.Read(rnd[:])
			marketingMediaSecretKey = rnd[:]
			return
		}
		sum := sha256.Sum256([]byte("meiye-marketing-media-v1:" + raw))
		marketingMediaSecretKey = sum[:]
	})
	return marketingMediaSecretKey
}

func marketingSHA256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func randomHexToken(bytesLen int) (string, error) {
	buf := make([]byte, bytesLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// ---------- 10.2 一次性安全设备配对与限权设备凭证 ----------

type MarketingDevicePairingTicket struct {
	PairingID   string    `json:"pairingId"`
	PairingCode string    `json:"pairingCode"`
	PairingHint string    `json:"pairingHint"`
	WorkspaceID string    `json:"workspaceId"`
	ExpiresAt   time.Time `json:"expiresAt"`
	ExpiresIn   int       `json:"expiresInSeconds"`
	MinVersion  string    `json:"minExtensionVersion"`
}

type MarketingDeviceConfirmRequest struct {
	PairingCode      string `json:"pairingCode"`
	DeviceName       string `json:"deviceName"`
	BrowserType      string `json:"browserType"`
	ExtensionVersion string `json:"extensionVersion"`
	ExtensionOrigin  string `json:"extensionOrigin,omitempty"`
}

type MarketingDeviceConfirmResponse struct {
	DeviceID            string    `json:"deviceId"`
	DeviceToken         string    `json:"deviceToken"`
	DeviceName          string    `json:"deviceName"`
	UserID              string    `json:"userId"`
	AccountLabel        string    `json:"accountLabel"`
	WorkspaceID         string    `json:"workspaceId"`
	ConnectedAt         time.Time `json:"connectedAt"`
	MinExtensionVersion string    `json:"minExtensionVersion"`
	VersionCompatible   bool      `json:"versionCompatible"`
}

type MarketingDeviceView struct {
	ID                string     `json:"id"`
	DeviceName        string     `json:"deviceName"`
	BrowserType       string     `json:"browserType"`
	ExtensionVersion  string     `json:"extensionVersion"`
	TokenPrefix       string     `json:"tokenPrefix"`
	Status            string     `json:"status"` // connected | offline | revoked | version_incompatible
	VersionCompatible bool       `json:"versionCompatible"`
	LastSeenAt        *time.Time `json:"lastSeenAt,omitempty"`
	CreatedAt         time.Time  `json:"createdAt"`
	RevokedAt         *time.Time `json:"revokedAt,omitempty"`
}

func IsMarketingExtensionVersionCompatible(version string) bool {
	v := parseSemverTuple(version)
	min := parseSemverTuple(MarketingExtensionMinVersion)
	for i := 0; i < 3; i++ {
		if v[i] > min[i] {
			return true
		}
		if v[i] < min[i] {
			return false
		}
	}
	return true
}

// IsMarketingExtensionUpdateAvailable 判断客户端上报的版本是否低于当前服务端发布的最新扩展版本。
func IsMarketingExtensionUpdateAvailable(currentVersion string) bool {
	trimmed := strings.TrimSpace(currentVersion)
	if trimmed == "" {
		return false
	}
	cur := parseSemverTuple(trimmed)
	latest := parseSemverTuple(MarketingExtensionCurrentVersion)
	for i := 0; i < 3; i++ {
		if latest[i] > cur[i] {
			return true
		}
		if latest[i] < cur[i] {
			return false
		}
	}
	return false
}

func parseSemverTuple(raw string) [3]int {
	var out [3]int
	clean := strings.TrimPrefix(strings.TrimSpace(raw), "v")
	parts := strings.Split(clean, ".")
	for i := 0; i < len(parts) && i < 3; i++ {
		n, _ := strconv.Atoi(parts[i])
		out[i] = n
	}
	return out
}

// CreateMarketingDevicePairing 创建 5 分钟有效、仅可使用一次的浏览器插件设备配对码。
func (s *Service) CreateMarketingDevicePairing(actorUserID, teamID string) (*MarketingDevicePairingTicket, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	rawHex, err := randomHexToken(16)
	if err != nil {
		return nil, err
	}
	pairingCode := "MYP-" + strings.ToUpper(rawHex[:6]) + "-" + strings.ToUpper(rawHex[6:12]) + "-" + rawHex[12:]
	hint := strings.ToUpper(rawHex[:6])
	now := time.Now().UTC()
	row := &model.MarketingDevicePairing{
		ID:              kernel.NewID(),
		UserID:          actorUserID,
		WorkspaceID:     workspaceID,
		PairingCodeHash: marketingSHA256Hex(pairingCode),
		PairingHint:     hint,
		ExpiresAt:       now.Add(marketingPairingTTL),
		CreatedAt:       now,
	}
	if err := s.repo.CreateMarketingDevicePairing(row); err != nil {
		return nil, err
	}
	return &MarketingDevicePairingTicket{
		PairingID:   row.ID,
		PairingCode: pairingCode,
		PairingHint: hint,
		WorkspaceID: workspaceID,
		ExpiresAt:   row.ExpiresAt,
		ExpiresIn:   int(marketingPairingTTL.Seconds()),
		MinVersion:  MarketingExtensionMinVersion,
	}, nil
}

// ConfirmMarketingDevicePairing 消费一次性配对码并签发仅限该设备与工作空间使用的限权凭证。
// 绝不向插件暴露用户网站主会话 Cookie 或模型 API Key。
func (s *Service) ConfirmMarketingDevicePairing(req MarketingDeviceConfirmRequest) (*MarketingDeviceConfirmResponse, error) {
	code := strings.TrimSpace(req.PairingCode)
	if code == "" || !strings.HasPrefix(code, "MYP-") {
		return nil, BadAuthRequest("配对码格式无效，请在营销工作台重新点击「连接浏览器助手」")
	}
	extVer := strings.TrimSpace(req.ExtensionVersion)
	if extVer == "" {
		return nil, BadAuthRequest("缺少浏览器插件版本号")
	}
	if !IsMarketingExtensionVersionCompatible(extVer) {
		return nil, BadAuthRequest(fmt.Sprintf("插件版本 %s 过低，请升级至 %s 或更高版本后再连接", extVer, MarketingExtensionMinVersion))
	}
	extOrigin := strings.TrimSpace(req.ExtensionOrigin)
	if extOrigin != "" && !strings.HasPrefix(extOrigin, "chrome-extension://") && !strings.HasPrefix(extOrigin, "extension://") {
		return nil, BadAuthRequest("非法的浏览器扩展来源标识")
	}

	rawToken, err := randomHexToken(28)
	if err != nil {
		return nil, err
	}
	deviceToken := "mkd_" + rawToken
	deviceName := strings.TrimSpace(req.DeviceName)
	if deviceName == "" {
		deviceName = "MeiyeAI 营销助手"
	}
	browserType := strings.TrimSpace(req.BrowserType)
	if browserType == "" {
		browserType = "Chrome"
	}
	now := time.Now().UTC()
	device := &model.MarketingDevice{
		ID:               kernel.NewID(),
		DeviceName:       clampRunes(deviceName, 80),
		BrowserType:      clampRunes(browserType, 32),
		ExtensionVersion: clampRunes(extVer, 24),
		ExtensionOrigin:  clampRunes(extOrigin, 110),
		TokenHash:        marketingSHA256Hex(deviceToken),
		TokenPrefix:      deviceToken[:10] + "…",
		Status:           model.MarketingDeviceActive,
		LastSeenAt:       &now,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	pairing, err := s.repo.ConsumeMarketingDevicePairingAndCreateDevice(marketingSHA256Hex(code), now, device)
	if errors.Is(err, repository.ErrMarketingPairingInvalid) {
		return nil, Unauthorized("配对凭证无效、已过期或已被使用，请重新生成配对")
	}
	if err != nil {
		return nil, err
	}

	accountLabel := s.repo.MarketingUserDisplayLabel(pairing.UserID)

	return &MarketingDeviceConfirmResponse{
		DeviceID:            device.ID,
		DeviceToken:         deviceToken,
		DeviceName:          device.DeviceName,
		UserID:              pairing.UserID,
		AccountLabel:        accountLabel,
		WorkspaceID:         pairing.WorkspaceID,
		ConnectedAt:         now,
		MinExtensionVersion: MarketingExtensionMinVersion,
		VersionCompatible:   true,
	}, nil
}

// AuthenticateMarketingDevice 校验来自浏览器插件的 Bearer 设备凭证并刷新在线心跳。
func (s *Service) AuthenticateMarketingDevice(rawAuthHeader, extVersion string) (*model.MarketingDevice, error) {
	token := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rawAuthHeader), "Bearer"))
	token = strings.TrimSpace(token)
	if !strings.HasPrefix(token, "mkd_") || len(token) < 32 {
		return nil, Unauthorized("设备凭证无效或缺失，请重新关联浏览器助手")
	}
	device, err := s.repo.MarketingDeviceByTokenHash(marketingSHA256Hex(token))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, Unauthorized("设备关联已撤销或已失效，请在 MeiyeAI 营销工作台重新关联")
	}
	if err != nil {
		return nil, err
	}
	checkVer := firstNonEmptyMarketing(extVersion, device.ExtensionVersion)
	if !IsMarketingExtensionVersionCompatible(checkVer) {
		return nil, Forbidden(fmt.Sprintf("浏览器助手版本 %s 与当前服务端不兼容（要求 >= %s），请更新扩展程序", checkVer, MarketingExtensionMinVersion))
	}
	now := time.Now().UTC()
	_ = s.repo.TouchMarketingDevice(device.ID, extVersion, now)
	device.LastSeenAt = &now
	return device, nil
}

func toMarketingDeviceView(d model.MarketingDevice, now time.Time) MarketingDeviceView {
	compat := IsMarketingExtensionVersionCompatible(d.ExtensionVersion)
	st := "offline"
	if d.RevokedAt != nil || d.Status == model.MarketingDeviceRevoked {
		st = "revoked"
	} else if !compat {
		st = "version_incompatible"
	} else if d.LastSeenAt != nil && now.Sub(*d.LastSeenAt) <= marketingDeviceOnlineWindow {
		st = "connected"
	}
	return MarketingDeviceView{
		ID:                d.ID,
		DeviceName:        d.DeviceName,
		BrowserType:       d.BrowserType,
		ExtensionVersion:  d.ExtensionVersion,
		TokenPrefix:       d.TokenPrefix,
		Status:            st,
		VersionCompatible: compat,
		LastSeenAt:        d.LastSeenAt,
		CreatedAt:         d.CreatedAt,
		RevokedAt:         d.RevokedAt,
	}
}

func (s *Service) ListMarketingDevices(actorUserID, teamID string) ([]MarketingDeviceView, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.ListMarketingDevices(actorUserID, workspaceID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	out := make([]MarketingDeviceView, 0, len(rows))
	for _, row := range rows {
		out = append(out, toMarketingDeviceView(row, now))
	}
	return out, nil
}

func (s *Service) RevokeMarketingDevice(actorUserID, teamID, deviceID string) error {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return err
	}
	revoked, err := s.repo.RevokeMarketingDevice(actorUserID, workspaceID, strings.TrimSpace(deviceID), time.Now().UTC())
	if err != nil {
		return err
	}
	if !revoked {
		return NotFound("未找到该关联设备或设备已撤销")
	}
	return nil
}

// ---------- 9.2 云端视频/封面短时签名直传访问凭证（零 Base64、支持 Range 流式读取） ----------

type marketingMediaTicketPayload struct {
	DeviceID   string `json:"d"`
	TaskItemID string `json:"ti"`
	OwnerKey   string `json:"ok"`
	ResourceID string `json:"r"`
	Exp        int64  `json:"exp"`
}

func (s *Service) MintMarketingMediaTicket(deviceID, taskItemID, ownerKey, resourceID string, now time.Time) (string, error) {
	if resourceID == "" {
		return "", nil
	}
	payload := marketingMediaTicketPayload{
		DeviceID:   deviceID,
		TaskItemID: taskItemID,
		OwnerKey:   ownerKey,
		ResourceID: resourceID,
		Exp:        now.Add(marketingMediaTicketTTL).Unix(),
	}
	rawJSON, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	b64 := base64.RawURLEncoding.EncodeToString(rawJSON)
	mac := hmac.New(sha256.New, marketingTicketSecret())
	_, _ = mac.Write([]byte(b64))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return b64 + "." + sig, nil
}

func (s *Service) OpenMarketingMediaByTicket(ticket, rangeHeader string) (*ResourceStream, string, error) {
	parts := strings.Split(strings.TrimSpace(ticket), ".")
	if len(parts) != 2 {
		return nil, "", Unauthorized("临时素材访问凭证格式无效")
	}
	mac := hmac.New(sha256.New, marketingTicketSecret())
	_, _ = mac.Write([]byte(parts[0]))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(parts[1]), []byte(expectedSig)) != 1 {
		return nil, "", Unauthorized("临时素材访问签名校验未通过")
	}
	rawJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, "", Unauthorized("临时素材凭证解码失败")
	}
	var payload marketingMediaTicketPayload
	if err := json.Unmarshal(rawJSON, &payload); err != nil {
		return nil, "", Unauthorized("临时素材凭证结构无效")
	}
	if time.Now().UTC().Unix() > payload.Exp {
		return nil, "", Unauthorized("临时素材访问地址已过期，请插件重新同步任务领取新凭证")
	}
	// 确认设备未被撤销
	if payload.DeviceID != "" {
		var dev model.MarketingDevice
		if err := s.repo.MarketingDeviceCheckActive(payload.DeviceID, &dev); err != nil {
			return nil, "", Unauthorized("关联设备已被撤销，拒绝读取云端素材")
		}
	}
	stream, err := s.OpenResourceRange(payload.OwnerKey, payload.ResourceID, rangeHeader)
	if err != nil {
		return nil, "", err
	}
	ext := ".mp4"
	if stream != nil && stream.Resource != nil {
		switch {
		case strings.Contains(stream.Resource.MimeType, "png"):
			ext = ".png"
		case strings.Contains(stream.Resource.MimeType, "jpeg"), strings.Contains(stream.Resource.MimeType, "jpg"):
			ext = ".jpg"
		case strings.Contains(stream.Resource.MimeType, "webp"):
			ext = ".webp"
		case strings.Contains(stream.Resource.MimeType, "quicktime"):
			ext = ".mov"
		}
	}
	fileName := "meiye-" + payload.ResourceID + ext
	return stream, fileName, nil
}

// ---------- 第十四部分：平台账号管理（严格区分官方 OAuth 与本地浏览器登录态） ----------

type MarketingConnectAccountRequest struct {
	Platform          string `json:"platform"`
	ConnectionType    string `json:"connectionType"` // browser_assisted | official_oauth
	AccountIdentifier string `json:"accountIdentifier"`
	Nickname          string `json:"nickname"`
	Avatar            string `json:"avatar,omitempty"`
	DeviceID          string `json:"deviceId,omitempty"`
	VerifiedLoggedIn  bool   `json:"verifiedLoggedIn"`
}

type MarketingAccountView struct {
	model.MarketingAccount
	PlatformName          string   `json:"platformName"`
	DeviceName            string   `json:"deviceName,omitempty"`
	DeviceOnline          bool     `json:"deviceOnline"`
	EffectiveStatus       string   `json:"effectiveStatus"`
	SupportedPublishModes []string `json:"supportedPublishModes"`
	LoginURL              string   `json:"loginUrl"`
	CreatorUploadURL      string   `json:"creatorUploadUrl"`
}

func (s *Service) ListMarketingAccounts(actorUserID, teamID string) ([]MarketingAccountView, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	accounts, err := s.repo.ListMarketingAccounts(actorUserID, workspaceID)
	if err != nil {
		return nil, err
	}
	devices, err := s.repo.ListMarketingDevices(actorUserID, workspaceID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	devMap := make(map[string]MarketingDeviceView, len(devices))
	for _, d := range devices {
		devMap[d.ID] = toMarketingDeviceView(d, now)
	}

	out := make([]MarketingAccountView, 0, len(accounts))
	for _, acc := range accounts {
		cap, _ := s.MarketingPlatformByID(acc.Platform)
		effStatus := acc.Status
		devName := ""
		devOnline := false
		if acc.DeviceID != "" {
			if dv, ok := devMap[acc.DeviceID]; ok {
				devName = dv.DeviceName
				devOnline = dv.Status == "connected"
				if acc.ConnectionType == model.MarketingConnectionBrowserAssisted && !devOnline && effStatus == model.MarketingAccountLinked {
					effStatus = model.MarketingAccountDeviceOffline
				}
			}
		}
		if acc.ConnectionType == model.MarketingConnectionOfficialOAuth && acc.TokenExpiresAt != nil && acc.TokenExpiresAt.Before(now) {
			effStatus = model.MarketingAccountTokenExpired
		}
		modes := []string{}
		if cap.OfficialAPIConfigured && acc.ConnectionType == model.MarketingConnectionOfficialOAuth {
			modes = append(modes, "官方授权API发布")
		}
		if cap.SupportsBrowserAssist {
			if cap.RequiresManualConfirm {
				modes = append(modes, "浏览器辅助预填 + 人工确认")
			} else {
				modes = append(modes, "浏览器辅助发布")
			}
		}
		modes = append(modes, "发布素材包导出")

		out = append(out, MarketingAccountView{
			MarketingAccount:      acc,
			PlatformName:          firstNonEmptyMarketing(cap.Name, acc.Platform),
			DeviceName:            devName,
			DeviceOnline:          devOnline,
			EffectiveStatus:       effStatus,
			SupportedPublishModes: modes,
			LoginURL:              cap.LoginURL,
			CreatorUploadURL:      cap.CreatorUploadURL,
		})
	}
	return out, nil
}

func (s *Service) ConnectMarketingAccount(actorUserID, teamID string, req MarketingConnectAccountRequest) (*MarketingAccountView, map[string]any, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, nil, err
	}
	cap, ok := s.MarketingPlatformByID(req.Platform)
	if !ok {
		return nil, nil, BadAuthRequest("不支持的平台：" + req.Platform)
	}

	connType := strings.TrimSpace(req.ConnectionType)
	if connType == "" {
		connType = model.MarketingConnectionBrowserAssisted
	}

	// 官方 OAuth 分支：真实检查应用凭据并构造标准 OAuth 授权地址；未配置应用密钥时如实提示，绝不伪造已授权状态！
	if connType == model.MarketingConnectionOfficialOAuth {
		if !cap.SupportsOfficialAPI {
			return nil, nil, BadAuthRequest(cap.Name + " 官方暂未开放通用第三方视频直发 API，请使用「浏览器本地登录关联」方式")
		}
		if !cap.OfficialAPIConfigured {
			return nil, nil, BadAuthRequest(cap.OfficialAPIStatusNote)
		}
		authURL, stateToken := s.buildMarketingOfficialOAuthURL(cap, actorUserID, workspaceID)
		return nil, map[string]any{
			"requiresRedirect": true,
			"authorizationUrl": authURL,
			"state":            stateToken,
			"platform":         cap.ID,
		}, nil
	}

	if connType != model.MarketingConnectionBrowserAssisted {
		return nil, nil, BadAuthRequest("不支持的账号关联方式：" + connType)
	}
	if !cap.SupportsBrowserAssist {
		return nil, nil, BadAuthRequest(cap.Name + " 当前仅支持素材包导出")
	}

	// 校验同一浏览器设备下同一平台多账号冲突提示：同一个浏览器 Profile 目录同一时刻只能保持一个平台账号登录会话！
	deviceID := strings.TrimSpace(req.DeviceID)
	if deviceID != "" {
		dev, devErr := s.repo.MarketingDeviceForScope(actorUserID, workspaceID, deviceID)
		if devErr != nil || dev.RevokedAt != nil {
			return nil, nil, BadAuthRequest("所选关联浏览器设备不存在或已撤销")
		}
		existingAccounts, _ := s.repo.ListMarketingAccounts(actorUserID, workspaceID)
		for _, ex := range existingAccounts {
			if ex.Platform == cap.ID && ex.DeviceID == deviceID && ex.AccountIdentifier != strings.TrimSpace(req.AccountIdentifier) {
				return nil, nil, BadAuthRequest(fmt.Sprintf("同一浏览器设备（%s）的默认用户目录在同一平台（%s）只能维持一个活跃登录会话；如需管理第二个账号，请在独立浏览器配置目录中安装并关联新设备，防止发错账号", dev.DeviceName, cap.Name))
			}
		}
	}

	nickname := strings.TrimSpace(req.Nickname)
	identifier := strings.TrimSpace(req.AccountIdentifier)
	if nickname == "" && identifier == "" {
		return nil, nil, BadAuthRequest("请填写目标平台账号昵称或账号唯一标识（发布前浏览器助手将核对实际登录账号以防发错号）")
	}
	if nickname == "" {
		nickname = identifier
	}
	if identifier == "" {
		identifier = nickname
	}

	now := time.Now().UTC()
	status := model.MarketingAccountNeedsReconfirm
	reason := "已登记目标账号标识，首次发布或点击「检查连接」时将通过浏览器助手核实实际登录态"
	var lastChecked *time.Time
	if req.VerifiedLoggedIn && deviceID != "" {
		status = model.MarketingAccountLinked
		reason = "浏览器助手已确认当前创作者后台处于登录态"
		lastChecked = &now
	}

	row := &model.MarketingAccount{
		ID:                kernel.NewID(),
		UserID:            actorUserID,
		WorkspaceID:       workspaceID,
		Platform:          cap.ID,
		AccountIdentifier: clampRunes(identifier, 140),
		Nickname:          clampRunes(nickname, 140),
		Avatar:            clampRunes(strings.TrimSpace(req.Avatar), 480),
		ConnectionType:    model.MarketingConnectionBrowserAssisted,
		Status:            status,
		StatusReason:      reason,
		DeviceID:          deviceID,
		LastCheckedAt:     lastChecked,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if err := s.repo.UpsertMarketingAccount(row); err != nil {
		return nil, nil, err
	}

	views, err := s.ListMarketingAccounts(actorUserID, teamID)
	if err != nil {
		return nil, nil, err
	}
	for _, v := range views {
		if v.ID == row.ID {
			return &v, nil, nil
		}
	}
	return nil, nil, nil
}

func (s *Service) buildMarketingOfficialOAuthURL(cap MarketingPlatformCapabilities, userID, workspaceID string) (string, string) {
	nonce, _ := randomHexToken(12)
	statePayload := fmt.Sprintf("%s|%s|%s|%s", cap.ID, userID, workspaceID, nonce)
	mac := hmac.New(sha256.New, marketingTicketSecret())
	_, _ = mac.Write([]byte(statePayload))
	state := base64.RawURLEncoding.EncodeToString([]byte(statePayload)) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	redirectURI := strings.TrimRight(firstNonEmptyMarketing(os.Getenv("MEIYE_PUBLIC_ORIGIN"), "https://meiyeai.cn"), "/") + "/api/marketing/oauth/" + cap.ID + "/callback"

	switch cap.ID {
	case "youtube":
		clientID := os.Getenv("MEIYE_YOUTUBE_OAUTH_CLIENT_ID")
		q := url.Values{
			"client_id":     {clientID},
			"redirect_uri":  {redirectURI},
			"response_type": {"code"},
			"scope":         {strings.Join(cap.RequiredOfficialScopes, " ")},
			"access_type":   {"offline"},
			"prompt":        {"consent"},
			"state":         {state},
		}
		return "https://accounts.google.com/o/oauth2/v2/auth?" + q.Encode(), state
	case "douyin":
		clientKey := os.Getenv("MEIYE_DOUYIN_OPEN_CLIENT_ID")
		q := url.Values{
			"client_key":    {clientKey},
			"redirect_uri":  {redirectURI},
			"response_type": {"code"},
			"scope":         {strings.Join(cap.RequiredOfficialScopes, ",")},
			"state":         {state},
		}
		return "https://open.douyin.com/platform/oauth/connect/?" + q.Encode(), state
	case "tiktok":
		clientKey := os.Getenv("MEIYE_TIKTOK_OPEN_CLIENT_ID")
		q := url.Values{
			"client_key":    {clientKey},
			"redirect_uri":  {redirectURI},
			"response_type": {"code"},
			"scope":         {strings.Join(cap.RequiredOfficialScopes, ",")},
			"state":         {state},
		}
		return "https://www.tiktok.com/v2/auth/authorize/?" + q.Encode(), state
	default:
		return cap.LoginURL, state
	}
}

type MarketingAccountCheckReport struct {
	AccountID      string `json:"accountId"`
	LoggedIn       bool   `json:"loggedIn"`
	ActualNickname string `json:"actualNickname,omitempty"`
	ActualID       string `json:"actualId,omitempty"`
	Avatar         string `json:"avatar,omitempty"`
	Reason         string `json:"reason,omitempty"`
}

// ReportMarketingAccountCheck 由前端或已配对浏览器插件回传真实创作者后台登录态与账号一致性检查结果。
func (s *Service) ReportMarketingAccountCheck(actorUserID, teamID string, report MarketingAccountCheckReport) (*MarketingAccountView, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	acc, err := s.repo.MarketingAccountForScope(actorUserID, workspaceID, strings.TrimSpace(report.AccountID))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, NotFound("关联账号不存在")
	}
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	nextStatus := model.MarketingAccountNotLoggedIn
	reason := firstNonEmptyMarketing(report.Reason, "检测到当前浏览器尚未登录该平台创作者后台")
	if report.LoggedIn {
		// 严格核对实际登录账号与目标账号是否一致，严禁发错账号！
		actualNick := strings.TrimSpace(report.ActualNickname)
		actualID := strings.TrimSpace(report.ActualID)
		if actualNick != "" && acc.Nickname != "" && !strings.EqualFold(actualNick, acc.Nickname) && !strings.EqualFold(actualID, acc.AccountIdentifier) {
			nextStatus = model.MarketingAccountNeedsReconfirm
			reason = fmt.Sprintf("检测到浏览器当前登录账号「%s」与登记目标账号「%s」不一致，已拦截自动发布以防发错账号，请切换账号或更新绑定", actualNick, acc.Nickname)
		} else {
			nextStatus = model.MarketingAccountLinked
			reason = "浏览器本地创作者后台登录态正常且账号核对一致"
		}
	}

	if _, err := s.repo.UpdateMarketingAccountStatus(actorUserID, workspaceID, acc.ID, nextStatus, reason, report.ActualNickname, report.Avatar, now); err != nil {
		return nil, err
	}
	views, err := s.ListMarketingAccounts(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	for _, v := range views {
		if v.ID == acc.ID {
			return &v, nil
		}
	}
	return nil, NotFound("关联账号不存在")
}

func (s *Service) DeleteMarketingAccount(actorUserID, teamID, accountID string) error {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return err
	}
	deleted, err := s.repo.DeleteMarketingAccount(actorUserID, workspaceID, strings.TrimSpace(accountID))
	if err != nil {
		return err
	}
	if !deleted {
		return NotFound("关联账号不存在或已解除关联")
	}
	return nil
}
