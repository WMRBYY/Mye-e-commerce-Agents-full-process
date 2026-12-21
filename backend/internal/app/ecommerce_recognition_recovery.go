package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"yingce/backend/internal/model"
)

func referenceScreenExactRatio(slotRatio string, screen *model.EcommerceReferenceScreen) bool {
	if screen == nil || screen.Width <= 0 || screen.Height <= 0 {
		return false
	}
	target := referenceRatio(slotRatio)
	if target <= 0 {
		return false
	}
	source := float64(screen.Width) / float64(screen.Height)
	if source <= 0 {
		return false
	}
	return math.Abs(target/source-1) <= 0.02
}

func usesReferenceTextOverlay(draft EcommerceDraft, ratio string, screen *model.EcommerceReferenceScreen) bool {
	if !ecommerceReferenceDetail(draft) || screen == nil {
		return false
	}
	return screen.TextLayerVersion == 1 && referenceScreenExactRatio(ratio, screen)
}

func referenceAllScreensUseTextOverlay(draft EcommerceDraft) bool {
	if !ecommerceReferenceDetail(draft) || draft.AutoPackage == nil || len(draft.AutoPackage.Slots) == 0 {
		return false
	}
	for _, slot := range draft.AutoPackage.Slots {
		if !usesReferenceTextOverlay(draft, slot.Ratio, slot.ReferenceScreen) {
			return false
		}
	}
	return true
}

func truncateUTF8Bytes(s string, maxBytes int) string {
	s = strings.TrimSpace(s)
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	n := maxBytes
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return strings.TrimSpace(s[:n])
}

func ecommerceTruncateRunes(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return strings.TrimSpace(string(runes[:maxRunes]))
}

func synthesizeReferenceSummaryFromOutline(outline []ecommercePackageOutline) string {
	if len(outline) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "参考图共识别 %d 屏", len(outline))
	seenVisual := map[string]bool{}
	var visuals []string
	var layouts []string
	for _, item := range outline {
		if item.ReferenceScreen == nil {
			continue
		}
		if v := strings.TrimSpace(item.ReferenceScreen.Visual); v != "" && !seenVisual[v] && len(visuals) < 3 {
			seenVisual[v] = true
			visuals = append(visuals, ecommerceTruncateRunes(v, 48))
		}
		if l := strings.TrimSpace(item.ReferenceScreen.Layout); l != "" && len(layouts) < 3 {
			layouts = append(layouts, ecommerceTruncateRunes(l, 36))
		}
	}
	if len(visuals) > 0 {
		fmt.Fprintf(&b, "；视觉与色彩：%s", strings.Join(visuals, "；"))
	}
	if len(layouts) > 0 {
		fmt.Fprintf(&b, "；版式特征：%s", strings.Join(layouts, "；"))
	}
	return truncateUTF8Bytes(b.String(), 2000)
}

func synthesizeReferenceSummaryFromPlan(images []model.EcommercePlanTask) string {
	if len(images) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "参考图共 %d 屏", len(images))
	var details []string
	for _, img := range images {
		if img.ReferenceScreen == nil {
			continue
		}
		part := ecommerceTruncateRunes(firstNonEmpty(strings.TrimSpace(img.ReferenceScreen.Visual), strings.TrimSpace(img.ReferenceScreen.Layout), strings.TrimSpace(img.Theme)), 40)
		if part != "" {
			details = append(details, part)
		}
		if len(details) >= 3 {
			break
		}
	}
	if len(details) > 0 {
		fmt.Fprintf(&b, "；整体风格与排版：%s", strings.Join(details, "；"))
	}
	return truncateUTF8Bytes(b.String(), 2000)
}

var freeDetailDefaultOutlineTemplates = [][2]string{
	{"首屏高光", "杂志级开篇主视觉，完整展示商品核心外形与品牌气质"},
	{"核心卖点", "提炼商品可见设计与核心使用价值，清晰图文分层呈现"},
	{"细节工艺", "近景聚焦商品可见纹理、边缘、接缝与做工质感"},
	{"使用场景", "自然生活化场景展示商品日常使用状态与氛围"},
	{"体验质感", "通过光影与构图突出上手质感与空间搭配效果"},
	{"多角度展示", "切换观察角度呈现商品不同可见面与轮廓比例"},
	{"买家分享", "自然实拍拼贴风格展示真实桌面或日常使用画面"},
	{"细节特写", "局部放大可见结构与标识细节，强化品质感知"},
	{"场景延展", "切换第二生活或工作场景，拓展购买代入感"},
	{"质感收尾", "氛围定格陈列收束整页，保留干净自然的视觉尾韵"},
}

// extractRecognitionCandidate attempts to parse a recognition JSON object from
// text or reasoning output, repairing unambiguous truncation where possible.
func extractRecognitionCandidate(result map[string]any) (ecommercePackageRecognition, bool) {
	var rec ecommercePackageRecognition
	text := stringValue(result["text"])
	if err := ecommerceParseJSON(text, &rec); err == nil {
		return rec, true
	}
	if repaired, ok := repairTruncatedJSONObject(text); ok {
		if err := ecommerceParseJSON(repaired, &rec); err == nil {
			return rec, true
		}
	}
	if reasoning := strings.TrimSpace(stringValue(result["reasoning"])); reasoning != "" {
		if err := ecommerceParseJSON(reasoning, &rec); err == nil && (len(rec.Outline) > 0 || strings.TrimSpace(rec.Product.ProductName) != "" || strings.TrimSpace(rec.Product.Category) != "") {
			return rec, true
		}
		if repaired, ok := repairTruncatedJSONObject(reasoning); ok {
			if err := ecommerceParseJSON(repaired, &rec); err == nil && (len(rec.Outline) > 0 || strings.TrimSpace(rec.Product.ProductName) != "" || strings.TrimSpace(rec.Product.Category) != "") {
				return rec, true
			}
		}
	}
	return rec, false
}

// repairTruncatedJSONObject closes any open string/container at the end of a
// length-truncated JSON object (or drops the incomplete trailing outline item).
func repairTruncatedJSONObject(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSpace(raw)
	start := strings.IndexByte(raw, '{')
	if start < 0 {
		return "", false
	}
	s := raw[start:]
	var stack []byte
	inString, escaped := false, false
	lastSafeObjEnd := -1
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inString {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{', '[':
			stack = append(stack, c)
		case '}':
			if len(stack) > 0 && stack[len(stack)-1] == '{' {
				stack = stack[:len(stack)-1]
				if len(stack) == 0 {
					return s[:i+1], true
				}
				if len(stack) == 2 && stack[0] == '{' && stack[1] == '[' {
					lastSafeObjEnd = i + 1
				}
			}
		case ']':
			if len(stack) > 0 && stack[len(stack)-1] == '[' {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if lastSafeObjEnd > 0 {
		candidate := strings.TrimRight(s[:lastSafeObjEnd], ", \n\r\t") + "]}"
		if json.Valid([]byte(candidate)) {
			return candidate, true
		}
	}
	// Generic tail closure when cut mid-value.
	var b strings.Builder
	b.WriteString(strings.TrimRight(s, " \n\r\t,"))
	if inString {
		if escaped {
			b.WriteByte(' ')
		}
		b.WriteByte('"')
	}
	// Remove dangling key or colon before closing.
	closed := b.String()
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i] == '{' {
			closed += "}"
		} else {
			closed += "]"
		}
	}
	if json.Valid([]byte(closed)) {
		return closed, true
	}
	return "", false
}

func normalizeEcommerceProduct(draft EcommerceDraft, p *ecommercePackageProduct) {
	p.ProductName = ecommerceTruncateRunes(p.ProductName, 60)
	for _, field := range []*string{&p.Category, &p.Brand, &p.Materials, &p.Specifications, &p.Packaging, &p.Style, &p.Audience, &p.Scene, &p.Claims, &p.GeometryLock, &p.PrintedTexts} {
		*field = truncateUTF8Bytes(*field, 7900)
	}
	if strings.TrimSpace(p.ProductName) == "" && strings.TrimSpace(p.Category) == "" {
		if name := ecommerceTruncateRunes(draft.ProductName, 60); name != "" {
			p.ProductName = name
		}
		if cat := truncateUTF8Bytes(draft.Category, 7900); cat != "" {
			p.Category = cat
		}
	}
	hasEvidence := strings.TrimSpace(p.Claims) != "" || strings.TrimSpace(p.GeometryLock) != "" || strings.TrimSpace(p.PrintedTexts) != "" || strings.TrimSpace(p.Style) != ""
	if strings.TrimSpace(p.ProductName) == "" && strings.TrimSpace(p.Category) == "" && hasEvidence {
		p.Category = "电商商品"
	}
}

func normalizeReferenceOutlineScreens(draft EcommerceDraft, rec *ecommercePackageRecognition) {
	if len(rec.Outline) == 0 {
		return
	}
	// Merge adjacent shortest screens if model exceeded 20 screens.
	for len(rec.Outline) > 20 {
		bestIdx := 0
		bestSpan := math.MaxInt
		for i := 0; i < len(rec.Outline)-1; i++ {
			a, b := rec.Outline[i].ReferenceScreen, rec.Outline[i+1].ReferenceScreen
			if a == nil || b == nil || a.SourceResourceID != b.SourceResourceID {
				continue
			}
			span := 1000000
			if a.TopPixel != nil && b.BottomPixel != nil {
				span = *b.BottomPixel - *a.TopPixel
			}
			if span < bestSpan {
				bestSpan = span
				bestIdx = i
			}
		}
		a, b := rec.Outline[bestIdx], rec.Outline[bestIdx+1]
		if a.ReferenceScreen != nil && b.ReferenceScreen != nil {
			if b.ReferenceScreen.BottomPixel != nil {
				bp := *b.ReferenceScreen.BottomPixel
				a.ReferenceScreen.BottomPixel = &bp
			}
			if b.ReferenceScreen.Bottom > a.ReferenceScreen.Bottom {
				a.ReferenceScreen.Bottom = b.ReferenceScreen.Bottom
			}
			a.ReferenceScreen.Content = truncateUTF8Bytes(strings.TrimSpace(a.ReferenceScreen.Content+" / "+b.ReferenceScreen.Content), 3000)
			a.ReferenceScreen.BottomJoin = b.ReferenceScreen.BottomJoin
		}
		a.Description = truncateUTF8Bytes(strings.TrimSpace(a.Description+"；"+b.Description), 1500)
		rec.Outline[bestIdx] = a
		rec.Outline = append(rec.Outline[:bestIdx+1], rec.Outline[bestIdx+2:]...)
	}

	sourceByID := map[string]EcommerceReference{}
	sourceOrder := map[string]int{}
	for idx, src := range draft.LayoutReferences {
		sourceByID[src.ResourceID] = src
		sourceOrder[src.ResourceID] = idx
	}

	// Ensure every outline item has a ReferenceScreen and valid SourceResourceID.
	for i := range rec.Outline {
		item := &rec.Outline[i]
		if item.ReferenceScreen == nil {
			item.ReferenceScreen = &model.EcommerceReferenceScreen{}
		}
		sc := item.ReferenceScreen
		if _, ok := sourceByID[sc.SourceResourceID]; !ok {
			if len(draft.LayoutReferences) == 1 {
				sc.SourceResourceID = draft.LayoutReferences[0].ResourceID
			} else if len(draft.LayoutReferences) > 1 {
				idx := i * len(draft.LayoutReferences) / len(rec.Outline)
				sc.SourceResourceID = draft.LayoutReferences[idx].ResourceID
			}
		}
		item.Title = truncateUTF8Bytes(defaultString(strings.TrimSpace(item.Title), fmt.Sprintf("第%d屏", i+1)), 240)
		item.Description = truncateUTF8Bytes(defaultString(strings.TrimSpace(item.Description), firstNonEmpty(strings.TrimSpace(sc.Content), "保留参考屏版式与视觉层级，替换为当前商品")), 1500)
		sc.Content = truncateUTF8Bytes(defaultString(strings.TrimSpace(sc.Content), item.Title+"："+item.Description), 4000)
		sc.Layout = truncateUTF8Bytes(defaultString(strings.TrimSpace(sc.Layout), "保留参考原屏图文层级、主视觉比例与留白关系"), 4000)
		sc.Visual = truncateUTF8Bytes(defaultString(strings.TrimSpace(sc.Visual), "延续参考原屏背景色调、光影质感与装饰元素"), 4000)
		switch sc.ProductView {
		case "whole", "detail", "supporting", "none":
		default:
			sc.ProductView = "whole"
		}
		if i < len(rec.Outline)-1 && strings.TrimSpace(sc.BottomJoin) == "" {
			sc.BottomJoin = "上下边缘共用主背景色柔和渐变过渡，无硬分割线与外框"
		}
		sc.BottomJoin = truncateUTF8Bytes(sc.BottomJoin, 1100)
	}

	// Group contiguous items by source order if the model interleaved them slightly.
	if len(draft.LayoutReferences) > 1 {
		sort.SliceStable(rec.Outline, func(i, j int) bool {
			return sourceOrder[rec.Outline[i].ReferenceScreen.SourceResourceID] < sourceOrder[rec.Outline[j].ReferenceScreen.SourceResourceID]
		})
	}

	// Ensure contiguous exact pixel coverage per source image.
	for i := 0; i < len(rec.Outline); {
		srcID := rec.Outline[i].ReferenceScreen.SourceResourceID
		j := i
		for j < len(rec.Outline) && rec.Outline[j].ReferenceScreen.SourceResourceID == srcID {
			j++
		}
		src := sourceByID[srcID]
		height := src.Height
		if height <= 0 {
			height = 1000
		}
		count := j - i
		allHavePixels := true
		for k := i; k < j; k++ {
			sc := rec.Outline[k].ReferenceScreen
			if sc.TopPixel == nil || sc.BottomPixel == nil || *sc.BottomPixel <= *sc.TopPixel {
				allHavePixels = false
				break
			}
		}
		if allHavePixels {
			prevBottom := 0
			for k := i; k < j; k++ {
				sc := rec.Outline[k].ReferenceScreen
				top := prevBottom
				bottom := *sc.BottomPixel
				if k == j-1 || bottom > height {
					bottom = height
				}
				if bottom <= top {
					remaining := j - k
					bottom = top + max(1, (height-top)/remaining)
					if k == j-1 {
						bottom = height
					}
				}
				tVal, bVal := top, bottom
				sc.TopPixel, sc.BottomPixel = &tVal, &bVal
				sc.Top = float64(tVal) / float64(height)
				sc.Bottom = float64(bVal) / float64(height)
				prevBottom = bVal
			}
		} else {
			prevBottom := 0.0
			for k := i; k < j; k++ {
				sc := rec.Outline[k].ReferenceScreen
				top := prevBottom
				bottom := sc.Bottom
				if math.IsNaN(bottom) || math.IsInf(bottom, 0) || bottom <= top || bottom > 1 {
					bottom = float64(k-i+1) / float64(count)
				}
				if k == j-1 {
					bottom = 1.0
				}
				tVal := int(math.Round(top * float64(height)))
				bVal := int(math.Round(bottom * float64(height)))
				if k == i {
					tVal = 0
				}
				if k == j-1 {
					bVal = height
				}
				if bVal <= tVal {
					bVal = min(height, tVal+max(1, (height-tVal)/max(1, j-k)))
				}
				sc.TopPixel, sc.BottomPixel = &tVal, &bVal
				sc.Top = float64(tVal) / float64(height)
				sc.Bottom = float64(bVal) / float64(height)
				prevBottom = sc.Bottom
			}
		}
		i = j
	}

	for i := range rec.Outline {
		rec.Outline[i].ReferenceScreen.ScreenIndex = i + 1
	}

	if strings.TrimSpace(rec.ReferenceSummary) == "" {
		rec.ReferenceSummary = synthesizeReferenceSummaryFromOutline(rec.Outline)
	}
	rec.ReferenceSummary = truncateUTF8Bytes(rec.ReferenceSummary, 31000)
}

func normalizeEcommerceRecognitionResult(draft EcommerceDraft, result map[string]any) bool {
	if draft.AutoPackage == nil {
		return false
	}
	rec, ok := extractRecognitionCandidate(result)
	if !ok {
		return false
	}
	normalizeEcommerceProduct(draft, &rec.Product)
	if rec.Outline == nil {
		rec.Outline = []ecommercePackageOutline{}
	}
	if ecommerceReferenceDetail(draft) {
		normalizeReferenceOutlineScreens(draft, &rec)
	} else {
		want := len(draft.AutoPackage.Slots)
		if len(rec.Outline) > want {
			rec.Outline = rec.Outline[:want]
		}
		for i := range rec.Outline {
			tmpl := freeDetailDefaultOutlineTemplates[i%len(freeDetailDefaultOutlineTemplates)]
			rec.Outline[i].Title = truncateUTF8Bytes(defaultString(strings.TrimSpace(rec.Outline[i].Title), tmpl[0]), 240)
			rec.Outline[i].Description = truncateUTF8Bytes(defaultString(strings.TrimSpace(rec.Outline[i].Description), tmpl[1]), 1500)
		}
		for len(rec.Outline) < want {
			idx := len(rec.Outline)
			tmpl := freeDetailDefaultOutlineTemplates[idx%len(freeDetailDefaultOutlineTemplates)]
			desc := tmpl[1]
			if name := firstNonEmpty(strings.TrimSpace(rec.Product.ProductName), strings.TrimSpace(rec.Product.Category)); name != "" {
				desc = name + "：" + tmpl[1]
			}
			rec.Outline = append(rec.Outline, ecommercePackageOutline{
				Title:       tmpl[0],
				Description: truncateUTF8Bytes(desc, 1500),
			})
		}
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return false
	}
	result["text"] = string(raw)
	return true
}

func stripInjectedThinkingFields(body map[string]interface{}, injected []string) bool {
	changed := false
	for _, field := range injected {
		if _, exists := body[field]; exists {
			delete(body, field)
			changed = true
		}
	}
	return changed
}

func isThinkingParamRejectedError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	if !strings.Contains(msg, "400") && !strings.Contains(msg, "invalid") && !strings.Contains(msg, "unknown") && !strings.Contains(msg, "unsupported") && !strings.Contains(msg, "拒绝") {
		return false
	}
	for _, token := range []string{"thinking", "reasoning_effort", "enable_thinking", "unknown parameter", "unrecognized request argument", "extra fields not permitted"} {
		if strings.Contains(msg, token) {
			return true
		}
	}
	return false
}

// retryEcommerceRecognition performs up to two bounded recovery calls when the
// first recognition output fails validation (e.g. thinking budget exhausted or
// invalid JSON): first retrying the same model with thinking explicitly off,
// then retrying the configured vision fallback model if available.
func (s *Service) retryEcommerceRecognition(ctx context.Context, userID string, input canvasGenerationInput, cause error) (map[string]any, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var draft EcommerceDraft
	rawDraft, _ := json.Marshal(input.Metadata["ecommerceDraft"])
	_ = json.Unmarshal(rawDraft, &draft)

	reminder := "\n【格式修正重试】上一次返回未通过校验：" + cause.Error() + "。立即只输出一个合法 JSON 对象，禁止代码块、解释或长推理；顶级必须包含 product、referenceSummary（参考创作必填）与完整 outline 数组。"
	baseRetry := input
	baseRetry.StreamText, baseRetry.OnTextDelta, baseRetry.OnReasoningDelta = false, nil, nil
	baseRetry.TextHistory = nil
	baseRetry.TextOptions.ThinkingLevel = ThinkingLevelOff
	baseRetry.Prompt = input.Prompt + reminder
	if baseRetry.MaxOutputTokens <= 0 {
		baseRetry.MaxOutputTokens = 16384
		if ecommerceReferenceDetail(draft) {
			baseRetry.MaxOutputTokens = 24000
		}
	}

	candidates := []struct {
		label string
		cfg   providerConfig
	}{
		{label: "primary-thinking-off", cfg: baseRetry.Config},
	}
	if s.repo != nil {
		if setting, saved, err := s.storedEcommerceOrchestrationSetting(); err == nil && saved && !emptyOrchestrationModel(setting.Vision.Fallback) {
			fbRole := EcommerceOrchestrationRole{Model: setting.Vision.Fallback}
			if ref, ok := s.ecommerceStageModelRef(fbRole); ok {
				if fbCfg, err := s.ecommerceConfiguredTextFor(userID, ecommerceProviderConfig{Mode: "live"}, ref, "识图"); err == nil && fbCfg.TextProvider != nil {
					if fbCfg.TextProvider.ChannelID != input.Config.ChannelID || fbCfg.TextProvider.Model != input.Config.Model {
						candidates = append(candidates, struct {
							label string
							cfg   providerConfig
						}{label: "vision-fallback", cfg: *fbCfg.TextProvider})
					}
				}
			}
		}
	}

	lastErr := cause
	for _, candidate := range candidates {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		attempt := baseRetry
		attempt.Config = candidate.cfg
		if attempt.Config.CapabilityConfig != nil && attempt.Config.CapabilityConfig.Text != nil && attempt.Config.CapabilityConfig.Text.MaxOutputTokens > 0 && attempt.MaxOutputTokens > attempt.Config.CapabilityConfig.Text.MaxOutputTokens {
			attempt.MaxOutputTokens = attempt.Config.CapabilityConfig.Text.MaxOutputTokens
		}
		slog.Info("retrying ecommerce recognition", "attempt", candidate.label, "model", attempt.Config.Model, "reason", cause.Error())
		out, err := runTextTask(ctx, attempt)
		if err != nil {
			lastErr = err
			slog.Warn("ecommerce recognition recovery call failed", "attempt", candidate.label, "model", attempt.Config.Model, "error", err)
			continue
		}
		normalizeEcommerceRecognitionResult(draft, out)
		if vErr := s.validateEcommerceWorkbenchResult(userID, attempt, out); vErr != nil {
			lastErr = vErr
			slog.Warn("ecommerce recognition recovery validation failed", "attempt", candidate.label, "model", attempt.Config.Model, "error", vErr)
			continue
		}
		return out, nil
	}
	return nil, lastErr
}
