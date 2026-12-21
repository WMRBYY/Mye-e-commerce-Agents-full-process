package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image/jpeg"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var autoPlaceholderVideoTitleRe = regexp.MustCompile(`^(上传视频|视频素材|未命名视频|本地上传视频|我的视频作品|视频生成作品|时间线渲染成片)(\s+\d{2}-\d{2}\s+\d{2}:\d{2})?$`)

// isAutoPlaceholderVideoTitle 判断标题是否为系统自动生成的占位文件名（如 "上传视频 12-18 05:52"），
// 避免将其误当作真实商品名喂给文案或封面大模型导致生成脱离视频画面的泛化商品内容。
func isAutoPlaceholderVideoTitle(title string) bool {
	clean := strings.TrimSpace(title)
	if clean == "" {
		return true
	}
	return autoPlaceholderVideoTitleRe.MatchString(clean)
}

// MarketingVideoVisualDigest 多模态视频/关键帧真实画面理解摘要（供多平台文案与 AI 封面共用）。
type MarketingVideoVisualDigest struct {
	ResourceID           string   `json:"resourceId"`
	VisionMode           string   `json:"visionMode"` // full_video | multi_keyframes | cover_image
	ModelUsed            string   `json:"modelUsed"`
	ContentCategory      string   `json:"contentCategory"` // narrative_story | product_showcase | tutorial_vlog
	VisualSummary        string   `json:"visualSummary"`
	KeyElements          []string `json:"keyElements"`
	SpokenOrSubtitleHint string   `json:"spokenOrSubtitleHint,omitempty"`
	CoverHeroDescription string   `json:"coverHeroDescription"`
	PersonProfile        string   `json:"personProfile,omitempty"`
	ProductProfile       string   `json:"productProfile,omitempty"`
	InteractionPose      string   `json:"interactionPose,omitempty"`
	CTRHookAngle         string   `json:"ctrHookAngle,omitempty"`
	RecommendedSubTag    string   `json:"recommendedSubTag,omitempty"`
	Keyframes            []string `json:"-"`
	CachedAt             time.Time
}

type cachedVideoFrameEntry struct {
	keyframes  []string
	durationMs int64
	cachedAt   time.Time
}

var (
	marketingKeyframeCacheMu sync.Mutex
	marketingKeyframeCache   = make(map[string]cachedVideoFrameEntry)
	marketingKeyframeOrder   []string

	marketingDigestCacheMu sync.Mutex
	marketingDigestCache   = make(map[string]MarketingVideoVisualDigest)
	marketingDigestOrder   []string
)

const maxMarketingVisionCacheEntries = 12

func getCachedMarketingKeyframes(resourceID string) ([]string, bool) {
	if resourceID == "" {
		return nil, false
	}
	marketingKeyframeCacheMu.Lock()
	defer marketingKeyframeCacheMu.Unlock()
	entry, ok := marketingKeyframeCache[resourceID]
	if !ok || time.Since(entry.cachedAt) > 20*time.Minute || len(entry.keyframes) == 0 {
		return nil, false
	}
	out := make([]string, len(entry.keyframes))
	copy(out, entry.keyframes)
	return out, true
}

func putCachedMarketingKeyframes(resourceID string, frames []string, durationMs int64) {
	if resourceID == "" || len(frames) == 0 {
		return
	}
	marketingKeyframeCacheMu.Lock()
	defer marketingKeyframeCacheMu.Unlock()
	if _, exists := marketingKeyframeCache[resourceID]; !exists {
		if len(marketingKeyframeOrder) >= maxMarketingVisionCacheEntries {
			evict := marketingKeyframeOrder[0]
			marketingKeyframeOrder = marketingKeyframeOrder[1:]
			delete(marketingKeyframeCache, evict)
		}
		marketingKeyframeOrder = append(marketingKeyframeOrder, resourceID)
	}
	copied := make([]string, len(frames))
	copy(copied, frames)
	marketingKeyframeCache[resourceID] = cachedVideoFrameEntry{
		keyframes:  copied,
		durationMs: durationMs,
		cachedAt:   time.Now(),
	}
}

func getCachedMarketingVisualDigest(resourceID string) (MarketingVideoVisualDigest, bool) {
	if resourceID == "" {
		return MarketingVideoVisualDigest{}, false
	}
	marketingDigestCacheMu.Lock()
	defer marketingDigestCacheMu.Unlock()
	d, ok := marketingDigestCache[resourceID]
	if !ok || time.Since(d.CachedAt) > 20*time.Minute || strings.TrimSpace(d.VisualSummary) == "" {
		return MarketingVideoVisualDigest{}, false
	}
	return d, true
}

func putCachedMarketingVisualDigest(resourceID string, digest MarketingVideoVisualDigest) {
	if resourceID == "" || strings.TrimSpace(digest.VisualSummary) == "" {
		return
	}
	marketingDigestCacheMu.Lock()
	defer marketingDigestCacheMu.Unlock()
	if _, exists := marketingDigestCache[resourceID]; !exists {
		if len(marketingDigestOrder) >= maxMarketingVisionCacheEntries {
			evict := marketingDigestOrder[0]
			marketingDigestOrder = marketingDigestOrder[1:]
			delete(marketingDigestCache, evict)
		}
		marketingDigestOrder = append(marketingDigestOrder, resourceID)
	}
	digest.CachedAt = time.Now()
	marketingDigestCache[resourceID] = digest
}

// stageMarketingVideoTempFile 将视频资源落到临时文件以支持极速多时间点关键帧抽取及完整视频理解预处理。
func (s *Service) stageMarketingVideoTempFile(ownerKey, videoResourceID string, maxBytes int64) (string, func(), error) {
	if videoResourceID == "" {
		return "", func() {}, fmt.Errorf("缺少视频资源 ID")
	}
	_, reader, err := s.OpenResource(ownerKey, videoResourceID)
	if err != nil {
		return "", func() {}, err
	}
	defer reader.Close()

	tmpDir, err := os.MkdirTemp("", "meiye-mkt-vid-")
	if err != nil {
		return "", func() {}, err
	}
	cleanup := func() { _ = os.RemoveAll(tmpDir) }
	tmpFile := filepath.Join(tmpDir, "source.mp4")
	out, err := os.Create(tmpFile)
	if err != nil {
		cleanup()
		return "", func() {}, err
	}
	written, copyErr := io.Copy(out, io.LimitReader(reader, maxBytes+1))
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil || written == 0 || written > maxBytes {
		cleanup()
		if written > maxBytes {
			return "", func() {}, fmt.Errorf("视频大小超出内联分析上限")
		}
		return "", func() {}, fmt.Errorf("读取视频资源失败")
	}
	return tmpFile, cleanup, nil
}

// extractMultiKeyframesFromVideoPath 从本地临时视频文件中极速抽取 4 个分布均匀的关键帧（12%、38%、65%、88%）。
func extractMultiKeyframesFromVideoPath(ctx context.Context, ffmpegBin, videoPath string, durationSec float64) []string {
	if ffmpegBin == "" || videoPath == "" {
		return nil
	}
	dur := durationSec
	if dur <= 0.4 {
		if probe, err := probeVideoReplicationFile(ctx, videoPath); err == nil && probe.DurationMs > 0 {
			dur = float64(probe.DurationMs) / 1000.0
		}
	}
	var ratios []float64
	if dur <= 1.2 {
		ratios = []float64{0.2}
	} else if dur <= 4.0 {
		ratios = []float64{0.15, 0.65}
	} else {
		ratios = []float64{0.12, 0.38, 0.65, 0.88}
	}

	frames := make([]string, 0, len(ratios))
	for _, r := range ratios {
		sec := dur * r
		if sec < 0 {
			sec = 0
		}
		if dur > 0.3 && sec > dur-0.15 {
			sec = dur - 0.15
		}
		var outBuf bytes.Buffer
		cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		cmd := exec.CommandContext(
			cctx,
			ffmpegBin,
			"-hide_banner", "-loglevel", "error", "-nostdin",
			"-ss", fmt.Sprintf("%.2f", sec),
			"-i", videoPath,
			"-frames:v", "1",
			"-vf", "scale='min(768,iw)':-2",
			"-f", "image2pipe",
			"-vcodec", "mjpeg",
			"-q:v", "4",
			"pipe:1",
		)
		cmd.Stdout = &outBuf
		err := cmd.Run()
		cancel()
		if err != nil || outBuf.Len() == 0 {
			continue
		}
		if _, decErr := jpeg.DecodeConfig(bytes.NewReader(outBuf.Bytes())); decErr != nil {
			continue
		}
		frames = append(frames, "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(outBuf.Bytes()))
	}
	return frames
}

// sampleMarketingVideoKeyframes 返回该视频的多时间点真实画面帧（带内存缓存 + 已有封面/商品图兜底）。
func (s *Service) sampleMarketingVideoKeyframes(ctx context.Context, ownerKey string, asset *MarketingVideoAsset, clientFrameDataURL string) []string {
	var out []string
	if strings.HasPrefix(strings.TrimSpace(clientFrameDataURL), "data:image/") {
		out = append(out, strings.TrimSpace(clientFrameDataURL))
	}
	if asset == nil {
		return out
	}

	if cached, ok := getCachedMarketingKeyframes(asset.ResourceID); ok {
		out = append(out, cached...)
	} else if ffmpegBin, lookErr := exec.LookPath("ffmpeg"); lookErr == nil && asset.ResourceID != "" {
		if tmpVideo, cleanup, stageErr := s.stageMarketingVideoTempFile(ownerKey, asset.ResourceID, 160<<20); stageErr == nil {
			extracted := extractMultiKeyframesFromVideoPath(ctx, ffmpegBin, tmpVideo, asset.Duration)
			cleanup()
			if len(extracted) > 0 {
				putCachedMarketingKeyframes(asset.ResourceID, extracted, asset.DurationMs)
				out = append(out, extracted...)
			}
		}
	}

	if coverDataURL := s.loadSmallImageDataURLForVision(ownerKey, asset); coverDataURL != "" {
		out = append(out, coverDataURL)
	}
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}

// prepareInlineVideoForVisionModel 在所选多模态模型原生支持视频输入（如 qwen3.8-omni-flash / gemini）时构造视频 DataURL。
func (s *Service) prepareInlineVideoForVisionModel(ctx context.Context, ownerKey string, asset *MarketingVideoAsset, cfg ecommerceProviderConfig) (string, []string) {
	if asset == nil || asset.ResourceID == "" {
		return "", nil
	}
	canVideo := validateVideoReplicationVisionProtocol(cfg, s.protocolRegistry()) == nil
	ffmpegBin, ffmpegErr := exec.LookPath("ffmpeg")

	tmpVideo, cleanup, stageErr := s.stageMarketingVideoTempFile(ownerKey, asset.ResourceID, 160<<20)
	if stageErr != nil {
		return "", nil
	}
	defer cleanup()

	var keyframes []string
	if cached, ok := getCachedMarketingKeyframes(asset.ResourceID); ok {
		keyframes = cached
	} else if ffmpegErr == nil {
		keyframes = extractMultiKeyframesFromVideoPath(ctx, ffmpegBin, tmpVideo, asset.Duration)
		if len(keyframes) > 0 {
			putCachedMarketingKeyframes(asset.ResourceID, keyframes, asset.DurationMs)
		}
	}

	if !canVideo {
		return "", keyframes
	}

	budget := videoReplicationVisionFileBudget(cfg, 1)
	if budget <= 0 {
		budget = 7_400_000
	}
	info, statErr := os.Stat(tmpVideo)
	if statErr == nil && info.Size() > 0 && info.Size() <= budget {
		if raw, readErr := os.ReadFile(tmpVideo); readErr == nil && len(raw) > 0 {
			mime := strings.TrimSpace(asset.MimeType)
			if !strings.HasPrefix(mime, "video/") {
				mime = "video/mp4"
			}
			return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw), keyframes
		}
	}

	if ffmpegErr == nil {
		if probe, pErr := probeVideoReplicationFile(ctx, tmpVideo); pErr == nil && probe.DurationMs > 0 {
			if encodedDataURL, encErr := prepareVideoReplicationVisionVideo(ctx, ffmpegBin, tmpVideo, probe, budget); encErr == nil {
				return encodedDataURL, keyframes
			}
		}
	}
	return "", keyframes
}

const marketingVideoDigestSystemPrompt = `你是 MeiyeAI 多模态视频内容理解与高点击率封面视觉策划专家。请仔细观看提供的完整视频（或按时间顺序抽取的多张视频关键帧），忠实还原画面中真实出现的人物、产品/核心道具、动作、场景、情绪氛围、字幕/台词或商品细节，并提炼可直接用于商业级高点击率封面海报重拍的人物与产品自动匹配方案。

严格规则：
1. 只描述画面与音轨中真实可见/可听的事实，严禁套用与画面无关的通用电商模板。
2. personProfile：精确描述画面中的主角人物（性别、年龄段、面部神态气质、发型与衣着款式颜色）；若视频中完全没有人出现，请基于商品属性与目标人群推荐最匹配出镜的模特/人物形象原型（如“25-30岁温柔知性通勤女性，浅米色针织开衫”）。
3. productProfile：精确描述核心商品/主角道具（品类、外观形态、材质质感、主色调、辨识度细节）；若为纯生活/剧情/萌娃互动视频，请如实描述最吸睛的核心视觉主体（如“毛绒灰色安抚大象玩偶，柔软长绒质感”）。
4. interactionPose：设计一个最具点击欲望的「人物+产品」商业封面互动构图姿势（例如前景黄金三角构图、眼神直视镜头或充满情绪张力的注视互动、双手自然托举/展示核心产品细节）。
5. coverHeroDescription 用于指导 AI 封面大模型出图，必须把真实人物面貌穿搭与真实产品外观无缝融合成杂志封面级视觉焦点，确保与原视频同源但光影和构图全面升级！
6. recommendedSubTag 为 2-5 个字的封面小角标词（如“治愈好物”、“实拍质感”、“细节控必看”、“萌化了”），严禁使用广告法极限词（如“第一”、“最”、“顶级”、“100%有效”）。
7. 仅输出合法 JSON：
{
  "contentCategory": "narrative_story 或 product_showcase 或 tutorial_vlog",
  "visualSummary": "80-160字完整概括视频起承转合画面内容、核心人物动作与情绪主题",
  "keyElements": ["画面关键视觉事实1", "画面关键视觉事实2", "画面关键视觉事实3"],
  "spokenOrSubtitleHint": "识别到的画面字幕或口播核心句（没有则留空字符串）",
  "personProfile": "30-70字真实人物特征（若无人出镜则建议最匹配该产品的出镜人物形象）",
  "productProfile": "30-70字核心商品或主体的形态、配色、材质与卖点特征",
  "interactionPose": "40-90字人物与产品融合的高点击率商业互动构图姿势与情绪张力",
  "ctrHookAngle": "20-45字最能刺激信息流用户停留点击的视觉/情绪钩子",
  "recommendedSubTag": "2-5字封面角标短词",
  "coverHeroDescription": "60-120字精确融合人物形象、核心产品外观、衣着、环境与电影感商业棚拍光影的封面主体描述"
}`

// analyzeMarketingVideoScene 使用后台配置的识图/视频多模态大模型（如 qwen3.8-omni-flash / gemini）理解视频真实内容。
func (s *Service) analyzeMarketingVideoScene(
	ctx context.Context,
	actorUserID, ownerKey string,
	asset *MarketingVideoAsset,
	setting MarketingWorkbenchSetting,
	clientFrameDataURL string,
	productHint string,
) (*MarketingVideoVisualDigest, error) {
	if asset == nil {
		return nil, nil
	}
	if cached, ok := getCachedMarketingVisualDigest(asset.ResourceID); ok {
		if len(cached.Keyframes) == 0 {
			cached.Keyframes = s.sampleMarketingVideoKeyframes(ctx, ownerKey, asset, clientFrameDataURL)
		}
		return &cached, nil
	}

	visionCands, err := s.resolveMarketingTextCandidatesForSetting(actorUserID, setting, true)
	if err != nil || len(visionCands) == 0 {
		return nil, err
	}

	// 测试桩模式返回基于视频元数据的确定性摘要
	if visionCands[0].Config.Mode == "mock" {
		frames := s.sampleMarketingVideoKeyframes(ctx, ownerKey, asset, clientFrameDataURL)
		subj := firstNonEmptyMarketing(productHint, asset.ProductInfo.Name)
		if subj == "" && !isAutoPlaceholderVideoTitle(asset.Title) {
			subj = asset.Title
		}
		if subj == "" {
			subj = "视频实拍核心画面主体"
		}
		d := MarketingVideoVisualDigest{
			ResourceID:           asset.ResourceID,
			VisionMode:           "multi_keyframes",
			ModelUsed:            "mock-vision",
			ContentCategory:      "product_showcase",
			VisualSummary:        fmt.Sprintf("画面展示了%s的真实场景与细节特写。", subj),
			KeyElements:          []string{subj + "主体画面", "真实场景光线"},
			PersonProfile:        "气质自然亲和的真实出镜达人/模特",
			ProductProfile:       subj + "（保留真实材质、配色与轮廓细节）",
			InteractionPose:      "前景黄金分割互动构图，人物神态生动并自然突出展示产品核心细节",
			CTRHookAngle:         "高反差情绪眼神 + 清晰质感主体特写，拉高信息流点击率",
			RecommendedSubTag:    "精选实拍",
			CoverHeroDescription: fmt.Sprintf("%s高清商业特写与自然人物互动构图", subj),
			Keyframes:            frames,
		}
		return &d, nil
	}

	usrPrompt := fmt.Sprintf("视频时长：%.1f 秒，分辨率：%d×%d。", asset.Duration, asset.Width, asset.Height)
	if !isAutoPlaceholderVideoTitle(asset.Title) {
		usrPrompt += "\n视频标题线索：" + asset.Title
	}
	if strings.TrimSpace(productHint) != "" && !isAutoPlaceholderVideoTitle(productHint) {
		usrPrompt += "\n用户补充主体/商品线索：" + strings.TrimSpace(productHint)
	}
	if asset.Script.Summary != "" {
		usrPrompt += "\n已有剧本梗概：" + asset.Script.Summary
	}

	for _, cand := range visionCands {
		videoDataURL, keyframes := s.prepareInlineVideoForVisionModel(ctx, ownerKey, asset, cand.Config)
		images := make([]string, 0, 5)
		if strings.HasPrefix(strings.TrimSpace(clientFrameDataURL), "data:image/") {
			images = append(images, strings.TrimSpace(clientFrameDataURL))
		}
		images = append(images, keyframes...)
		if len(images) == 0 {
			if fallbackImg := s.loadSmallImageDataURLForVision(ownerKey, asset); fallbackImg != "" {
				images = append(images, fallbackImg)
			}
		}
		if len(images) > 4 {
			images = images[:4]
		}
		if videoDataURL == "" && len(images) == 0 {
			continue
		}

		var parsed struct {
			ContentCategory      string   `json:"contentCategory"`
			VisualSummary        string   `json:"visualSummary"`
			KeyElements          []string `json:"keyElements"`
			SpokenOrSubtitleHint string   `json:"spokenOrSubtitleHint"`
			PersonProfile        string   `json:"personProfile"`
			ProductProfile       string   `json:"productProfile"`
			InteractionPose      string   `json:"interactionPose"`
			CTRHookAngle         string   `json:"ctrHookAngle"`
			RecommendedSubTag    string   `json:"recommendedSubTag"`
			CoverHeroDescription string   `json:"coverHeroDescription"`
		}

		// 优先尝试完整视频理解（如 qwen3.8-omni-flash / gemini），若上游网关不支持 video_url 则无缝回退多关键帧识图
		var callErr error
		visionMode := "multi_keyframes"
		if videoDataURL != "" {
			vCtx, cancel := context.WithTimeout(ctx, 55*time.Second)
			callErr = s.ecommerceMultimodalJSON(vCtx, cand.Config, "marketing-video-digest", marketingVideoDigestSystemPrompt, usrPrompt+"\n请结合完整视频画面动态与音轨进行分析。", nil, []string{videoDataURL}, &parsed)
			cancel()
			if callErr == nil && strings.TrimSpace(parsed.VisualSummary) != "" {
				visionMode = "full_video"
			}
		}
		if (videoDataURL == "" || callErr != nil || strings.TrimSpace(parsed.VisualSummary) == "") && len(images) > 0 {
			iCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
			callErr = s.ecommerceChatJSON(iCtx, cand.Config, "marketing-keyframes-digest", marketingVideoDigestSystemPrompt, usrPrompt+fmt.Sprintf("\n已附带按时间顺序抽取的 %d 张视频真实关键帧画面，请忠实分析画面内容。", len(images)), images, &parsed)
			cancel()
			if callErr == nil && strings.TrimSpace(parsed.VisualSummary) != "" {
				if len(keyframes) > 0 {
					visionMode = "multi_keyframes"
				} else {
					visionMode = "cover_image"
				}
			}
		}
		if callErr != nil || strings.TrimSpace(parsed.VisualSummary) == "" {
			continue
		}

		digest := MarketingVideoVisualDigest{
			ResourceID:           asset.ResourceID,
			VisionMode:           visionMode,
			ModelUsed:            cand.ModelName,
			ContentCategory:      firstNonEmptyMarketing(parsed.ContentCategory, "narrative_story"),
			VisualSummary:        strings.TrimSpace(parsed.VisualSummary),
			KeyElements:          appendUniqueStrings(nil, parsed.KeyElements...),
			SpokenOrSubtitleHint: strings.TrimSpace(parsed.SpokenOrSubtitleHint),
			PersonProfile:        strings.TrimSpace(parsed.PersonProfile),
			ProductProfile:       strings.TrimSpace(parsed.ProductProfile),
			InteractionPose:      strings.TrimSpace(parsed.InteractionPose),
			CTRHookAngle:         strings.TrimSpace(parsed.CTRHookAngle),
			RecommendedSubTag:    clampRunes(strings.TrimSpace(parsed.RecommendedSubTag), 6),
			CoverHeroDescription: firstNonEmptyMarketing(parsed.CoverHeroDescription, parsed.VisualSummary),
			Keyframes:            images,
		}
		putCachedMarketingVisualDigest(asset.ResourceID, digest)
		return &digest, nil
	}

	return nil, nil
}
