package app

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
)

// ProductPartFact records a single physical component, port, button, accessory,
// or structural feature observed on the uploaded product media or confirmed by the user.
// No category-specific fields are hardcoded: the schema works for any product type.
type ProductPartFact struct {
	Name      string `json:"name"`
	Location  string `json:"location,omitempty"`  // e.g. 底面白色圆盘内侧、右侧把手前端、瓶身顶部按压头
	Function  string `json:"function,omitempty"`  // verified function or "未知"
	Certainty string `json:"certainty"`           // confirmed | inferred | unknown
	Source    string `json:"source,omitempty"`    // image:N | video:N@start-end | user | inference
	VisibleOn string `json:"visibleOn,omitempty"` // 正面 | 背面 | 左侧 | 右侧 | 底面 | 顶面 | 内部
}

// ProductOperationFact records a verified or inferred physical operation sequence.
type ProductOperationFact struct {
	Name            string `json:"name"`
	TargetPart      string `json:"targetPart,omitempty"`
	PreState        string `json:"preState,omitempty"`
	ProductPosture  string `json:"productPosture,omitempty"`
	ContactPoint    string `json:"contactPoint,omitempty"`
	MotionDirection string `json:"motionDirection,omitempty"`
	Steps           string `json:"steps,omitempty"`
	Feedback        string `json:"feedback,omitempty"`
	EndState        string `json:"endState,omitempty"`
	Certainty       string `json:"certainty"` // confirmed | inferred | unknown
	Source          string `json:"source,omitempty"`
}

// ReferenceOperationClip represents a reusable real-action segment extracted from a
// reference video, strictly quarantined from its original shooting background.
type ReferenceOperationClip struct {
	ID                 string                  `json:"id"`
	VideoIndex         int                     `json:"videoIndex"` // 1-based reference video index
	StartSec           float64                 `json:"startSec"`
	EndSec             float64                 `json:"endSec"`
	OperationName      string                  `json:"operationName"`
	TargetPart         string                  `json:"targetPart,omitempty"`
	ActionSequence     string                  `json:"actionSequence,omitempty"`
	ProductState       string                  `json:"productState,omitempty"`
	MotionTrajectory   string                  `json:"motionTrajectory,omitempty"`
	FunctionalFeedback string                  `json:"functionalFeedback,omitempty"`
	PrecisionLevel     string                  `json:"precisionLevel,omitempty"` // high | medium | low
	QualityScore       int                     `json:"qualityScore,omitempty"`   // 0-100
	Reusable           bool                    `json:"reusable"`
	RawEnvironment     string                  `json:"rawEnvironment,omitempty"`
	ForegroundBox      *VideoReplicationRegion `json:"foregroundBox,omitempty"` // normalized 0..1 box covering product + operating hand + tool
}

// ProductFactProfile is the universal structured fact dossier that flows from
// Step 1 (recognition) through story, storyboard, generation, and post-gen QC.
type ProductFactProfile struct {
	Version          int                      `json:"version"`
	ProductSummary   string                   `json:"productSummary,omitempty"`
	DimensionsScale  string                   `json:"dimensionsScale,omitempty"`
	Materials        []string                 `json:"materials,omitempty"`
	Parts            []ProductPartFact        `json:"parts,omitempty"`
	ConfirmedOps     []ProductOperationFact   `json:"confirmedOps,omitempty"`
	InferredUsage    []string                 `json:"inferredUsage,omitempty"`
	Unknowns         []string                 `json:"unknowns,omitempty"`
	PhysicalRules    []string                 `json:"physicalRules,omitempty"`
	ExcludedRawEnvs  []string                 `json:"excludedRawEnvs,omitempty"`
	ReferenceOpClips []ReferenceOperationClip `json:"referenceOpClips,omitempty"`
}

// ViralShotOperationSpec is the mandatory 8-element constraint attached to any
// storyboard shot that operates or demonstrates a product feature.
type ViralShotOperationSpec struct {
	PreState           string `json:"preState,omitempty"`
	ProductPosture     string `json:"productPosture,omitempty"`
	TargetPart         string `json:"targetPart,omitempty"`
	ContactPoint       string `json:"contactPoint,omitempty"`
	MotionDirection    string `json:"motionDirection,omitempty"`
	ExecutionSteps     string `json:"executionSteps,omitempty"`
	ObservableFeedback string `json:"observableFeedback,omitempty"`
	EndState           string `json:"endState,omitempty"`
}

const (
	ProductionModeAIOriginal        = "ai_original"
	ProductionModeReferenceDriven   = "reference_driven"
	ProductionModeRealClipBgReplace = "real_clip_bg_replace"
)

const productFactsSchema = `,"productFacts":{"version":1,"productSummary":"仅描述商品本体外观/结构/比例（严禁含拍摄桌面/电脑/房间背景）","dimensionsScale":"相对手掌或常规参照物的可见比例，未知填未知","materials":["可见材质"],"parts":[{"name":"部件/接口/按钮/配件名","location":"精确所在面与位置（如底面圆盘内侧、正面左上角）","function":"已确认功能或未知","certainty":"confirmed|inferred|unknown","source":"image:1 或 video:1@2.0-5.0 或 user","visibleOn":"正面|背面|左侧|右侧|底面|顶面|内部"}],"confirmedOps":[{"name":"操作名","targetPart":"部位","preState":"操作前状态","productPosture":"商品姿态与朝向","contactPoint":"手/工具接触点","motionDirection":"运动方向","steps":"动作顺序","feedback":"可观察反馈","endState":"完成状态","certainty":"confirmed","source":"video:1@0.0-4.0 或 user"}],"inferredUsage":["合理推测用法（仅建议，不可当确定功能）"],"unknowns":["未确认的功能/按键映射/内部结构/参数"],"physicalRules":["基于该商品结构推导的物理交互边界"],"excludedRawEnvs":["原始素材中严禁继承的拍摄背景/桌面/电脑/显示器/键盘/灯光/无关人物"]}`

const productFactsRecognitionRule = `
【全品类商品结构与事实分离铁律】
1. 适用于任意品类商品，只采信实物图片、参考视频实拍与用户说明，严禁套用模板或编造未确认的功能、按键映射、指示灯、电路机制或内部结构。
2. 明确区分 certainty：confirmed（素材清晰可见或用户明确说明）、inferred（合理推测）、unknown（无法确认）。
3. 每一个可见部件、按钮、接口、开合处或配件，必须在 parts[].location 与 parts[].visibleOn 中精确记录所在面（正面/背面/左侧/右侧/底面/顶面/内部）！例如接口若只在底面可见，严禁写成背面或侧面。
4. 严格剥离原始拍摄环境：将商品图与参考视频中的桌面、电脑、显示器、键盘、杂物、灯光色温、原房间陈设、无关人物与台词列入 excludedRawEnvs，绝不可混入 productSummary 或当作新视频背景！
5. 看不清或未实测验证的功能（如某个按键具体对应什么功能、充电时是否能工作/是否亮灯、具体功率/续航/载重等）必须写入 unknowns。`

func normalizeFactCertainty(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "confirmed", "已确认", "确认", "可见", "用户":
		return "confirmed"
	case "inferred", "推测", "推断", "猜测":
		return "inferred"
	default:
		return "unknown"
	}
}

func normalizePrecisionLevel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "high", "高", "精密", "精确":
		return "high"
	case "low", "低", "简单":
		return "low"
	default:
		return "medium"
	}
}

func normalizeForegroundBoxSlice(raw []float64) *VideoReplicationRegion {
	if len(raw) != 4 {
		return nil
	}
	x0, y0, x1, y1 := raw[0], raw[1], raw[2], raw[3]
	if math.IsNaN(x0+y0+x1+y1) || math.IsInf(x0+y0+x1+y1, 0) {
		return nil
	}
	// Accept either 0..1000 or 0..1 normalized coordinates.
	if x1 > 1.5 || y1 > 1.5 || x0 > 1.5 || y0 > 1.5 {
		x0, y0, x1, y1 = x0/1000.0, y0/1000.0, x1/1000.0, y1/1000.0
	}
	// Accept either [x1,y1,x2,y2] or [x,y,w,h].
	w, h := x1-x0, y1-y0
	if w <= 0 || h <= 0 {
		w, h = x1, y1
	}
	x0 = max(0.0, min(0.98, x0))
	y0 = max(0.0, min(0.98, y0))
	w = max(0.02, min(1.0-x0, w))
	h = max(0.02, min(1.0-y0, h))
	return &VideoReplicationRegion{X: x0, Y: y0, W: w, H: h}
}

func normalizeProductStringList(values []string, limit, maxRunes int) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, min(limit, len(values)))
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		cleaned := videoReplicationClipRunes(strings.TrimSpace(v), maxRunes)
		if cleaned == "" || seen[cleaned] {
			continue
		}
		seen[cleaned] = true
		out = append(out, cleaned)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func normalizeReferenceOperationClip(clip ReferenceOperationClip, idx int, videos []VideoReplicationVideoAnalysis) (ReferenceOperationClip, bool) {
	if math.IsNaN(clip.StartSec) || math.IsNaN(clip.EndSec) || math.IsInf(clip.StartSec, 0) || math.IsInf(clip.EndSec, 0) {
		return ReferenceOperationClip{}, false
	}
	if clip.VideoIndex <= 0 {
		clip.VideoIndex = 1
	}
	if len(videos) > 0 {
		if clip.VideoIndex > len(videos) {
			return ReferenceOperationClip{}, false
		}
		maxDur := float64(videos[clip.VideoIndex-1].DurationMs) / 1000.0
		if maxDur > 0 {
			if clip.StartSec < 0 {
				clip.StartSec = 0
			}
			if clip.EndSec > maxDur+0.25 {
				clip.EndSec = maxDur
			}
		}
	}
	if clip.StartSec < 0 || clip.EndSec-clip.StartSec < 0.8 {
		return ReferenceOperationClip{}, false
	}
	clip.StartSec = math.Round(clip.StartSec*10) / 10
	clip.EndSec = math.Round(clip.EndSec*10) / 10
	clip.OperationName = videoReplicationClipRunes(strings.TrimSpace(clip.OperationName), 80)
	if clip.OperationName == "" {
		return ReferenceOperationClip{}, false
	}
	if strings.TrimSpace(clip.ID) == "" {
		clip.ID = fmt.Sprintf("opclip-%d-%d", clip.VideoIndex, idx+1)
	}
	clip.TargetPart = videoReplicationClipRunes(strings.TrimSpace(clip.TargetPart), 80)
	clip.ActionSequence = videoReplicationClipRunes(strings.TrimSpace(clip.ActionSequence), 260)
	clip.ProductState = videoReplicationClipRunes(strings.TrimSpace(clip.ProductState), 120)
	clip.MotionTrajectory = videoReplicationClipRunes(strings.TrimSpace(clip.MotionTrajectory), 160)
	clip.FunctionalFeedback = videoReplicationClipRunes(strings.TrimSpace(clip.FunctionalFeedback), 160)
	clip.PrecisionLevel = normalizePrecisionLevel(clip.PrecisionLevel)
	clip.RawEnvironment = videoReplicationClipRunes(strings.TrimSpace(clip.RawEnvironment), 180)
	if clip.QualityScore < 0 {
		clip.QualityScore = 0
	}
	if clip.QualityScore > 100 {
		clip.QualityScore = 100
	}
	if b := clip.ForegroundBox; b != nil {
		if math.IsNaN(b.X+b.Y+b.W+b.H) || math.IsInf(b.X+b.Y+b.W+b.H, 0) || b.W < 0.02 || b.H < 0.02 || b.X < 0 || b.Y < 0 || b.X+b.W > 1.01 || b.Y+b.H > 1.01 {
			clip.ForegroundBox = nil
		}
	}
	return clip, true
}

func normalizeProductFactProfile(in *ProductFactProfile, videos []VideoReplicationVideoAnalysis) *ProductFactProfile {
	if in == nil {
		return nil
	}
	out := &ProductFactProfile{
		Version:         1,
		ProductSummary:  videoReplicationClipRunes(strings.TrimSpace(in.ProductSummary), 360),
		DimensionsScale: videoReplicationClipRunes(strings.TrimSpace(in.DimensionsScale), 160),
		Materials:       normalizeProductStringList(in.Materials, 12, 60),
		InferredUsage:   normalizeProductStringList(in.InferredUsage, 12, 160),
		Unknowns:        normalizeProductStringList(in.Unknowns, 16, 160),
		PhysicalRules:   normalizeProductStringList(in.PhysicalRules, 16, 200),
		ExcludedRawEnvs: normalizeProductStringList(in.ExcludedRawEnvs, 20, 120),
	}
	for _, p := range in.Parts {
		name := videoReplicationClipRunes(strings.TrimSpace(p.Name), 80)
		if name == "" {
			continue
		}
		out.Parts = append(out.Parts, ProductPartFact{
			Name:      name,
			Location:  videoReplicationClipRunes(strings.TrimSpace(p.Location), 140),
			Function:  videoReplicationClipRunes(strings.TrimSpace(p.Function), 140),
			Certainty: normalizeFactCertainty(p.Certainty),
			Source:    videoReplicationClipRunes(strings.TrimSpace(p.Source), 80),
			VisibleOn: videoReplicationClipRunes(strings.TrimSpace(p.VisibleOn), 40),
		})
		if len(out.Parts) >= 24 {
			break
		}
	}
	for _, op := range in.ConfirmedOps {
		name := videoReplicationClipRunes(strings.TrimSpace(op.Name), 80)
		if name == "" {
			continue
		}
		out.ConfirmedOps = append(out.ConfirmedOps, ProductOperationFact{
			Name:            name,
			TargetPart:      videoReplicationClipRunes(strings.TrimSpace(op.TargetPart), 80),
			PreState:        videoReplicationClipRunes(strings.TrimSpace(op.PreState), 140),
			ProductPosture:  videoReplicationClipRunes(strings.TrimSpace(op.ProductPosture), 140),
			ContactPoint:    videoReplicationClipRunes(strings.TrimSpace(op.ContactPoint), 120),
			MotionDirection: videoReplicationClipRunes(strings.TrimSpace(op.MotionDirection), 120),
			Steps:           videoReplicationClipRunes(strings.TrimSpace(op.Steps), 220),
			Feedback:        videoReplicationClipRunes(strings.TrimSpace(op.Feedback), 160),
			EndState:        videoReplicationClipRunes(strings.TrimSpace(op.EndState), 140),
			Certainty:       normalizeFactCertainty(op.Certainty),
			Source:          videoReplicationClipRunes(strings.TrimSpace(op.Source), 80),
		})
		if len(out.ConfirmedOps) >= 16 {
			break
		}
	}
	for i, clip := range in.ReferenceOpClips {
		if normalized, ok := normalizeReferenceOperationClip(clip, i, videos); ok {
			out.ReferenceOpClips = append(out.ReferenceOpClips, normalized)
			if len(out.ReferenceOpClips) >= 16 {
				break
			}
		}
	}
	if out.ProductSummary == "" && len(out.Parts) == 0 && len(out.ConfirmedOps) == 0 && len(out.Unknowns) == 0 && len(out.ExcludedRawEnvs) == 0 && len(out.ReferenceOpClips) == 0 {
		return nil
	}
	return out
}

func mergeProductFactsWithReference(facts *ProductFactProfile, summary VideoReplicationSummary, videos []VideoReplicationVideoAnalysis, insight ViralInsight) *ProductFactProfile {
	out := &ProductFactProfile{Version: 1}
	if facts != nil {
		cp := *facts
		out = &cp
	}
	if strings.TrimSpace(out.ProductSummary) == "" {
		out.ProductSummary = videoReplicationClipRunes(strings.TrimSpace(insight.Identity), 320)
	}
	if rawEnv := strings.TrimSpace(summary.RawEnvironment); rawEnv != "" {
		for _, tok := range splitEnvTerms(rawEnv) {
			out.ExcludedRawEnvs = append(out.ExcludedRawEnvs, tok)
		}
	}
	for _, clip := range summary.OperationClips {
		if strings.TrimSpace(clip.RawEnvironment) != "" {
			for _, tok := range splitEnvTerms(clip.RawEnvironment) {
				out.ExcludedRawEnvs = append(out.ExcludedRawEnvs, tok)
			}
		}
		if !slices.ContainsFunc(out.ReferenceOpClips, func(existing ReferenceOperationClip) bool {
			return existing.ID == clip.ID || (existing.VideoIndex == clip.VideoIndex && math.Abs(existing.StartSec-clip.StartSec) < 0.3 && math.Abs(existing.EndSec-clip.EndSec) < 0.3)
		}) {
			out.ReferenceOpClips = append(out.ReferenceOpClips, clip)
		}
	}
	for _, u := range insight.Unknowns {
		if strings.TrimSpace(u) != "" {
			out.Unknowns = append(out.Unknowns, u)
		}
	}
	return normalizeProductFactProfile(out, videos)
}

func splitEnvTerms(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '；' || r == ';' || r == '、' || r == ',' || r == '，' || r == '\n' || r == '/'
	})
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if len([]rune(p)) >= 2 {
			out = append(out, p)
		}
	}
	if len(out) == 0 && len([]rune(strings.TrimSpace(raw))) >= 2 {
		out = append(out, strings.TrimSpace(raw))
	}
	return out
}

// Generic raw-environment noise terms common in casual handheld demos.
var rawShootingEnvPattern = regexp.MustCompile(`(?:(?:居家)?办公桌|电脑桌|电脑屏幕|显示屏|显示器|机械键盘|彩虹键盘|背光键盘|RGB键盘|屏幕粉光|屏幕冷光|杂乱桌面|原拍摄桌面|桌面杂物|手机支架)`)

// sanitizeRawEnvFromCreativeBrief removes raw handheld demo background artifacts
// (desk, monitor, keyboard, screen glow) from CreativeBrief unless the user
// explicitly requested that environment or supplied a matching scene photo.
func sanitizeRawEnvFromCreativeBrief(brief *ViralCreativeBrief, excludedEnvs []string, hasUserScenePhoto bool, userSupplement string) {
	if brief == nil || hasUserScenePhoto {
		return
	}
	strip := func(text string) string {
		if strings.TrimSpace(text) == "" {
			return text
		}
		for _, env := range excludedEnvs {
			env = strings.TrimSpace(env)
			if len([]rune(env)) < 2 || strings.Contains(userSupplement, env) {
				continue
			}
			text = strings.ReplaceAll(text, env, "")
		}
		if !rawShootingEnvPattern.MatchString(userSupplement) {
			text = rawShootingEnvPattern.ReplaceAllString(text, "新剧情指定场景")
		}
		text = strings.Join(strings.Fields(strings.NewReplacer("、、", "、", "，，", "，", "；；", "；", "++", "+", " + ", " ", "新剧情指定场景与新剧情指定场景", "新剧情指定场景").Replace(text)), " ")
		return strings.Trim(text, " ，,、；;")
	}
	brief.Genre = strip(brief.Genre)
	brief.VisualStyle = strip(brief.VisualStyle)
	brief.ArtDirection = strip(brief.ArtDirection)
	if len(brief.Preserve) > 0 {
		filtered := make([]string, 0, len(brief.Preserve))
		for _, item := range brief.Preserve {
			drop := false
			for _, env := range excludedEnvs {
				env = strings.TrimSpace(env)
				if len([]rune(env)) >= 2 && !strings.Contains(userSupplement, env) && strings.Contains(item, env) {
					drop = true
					break
				}
			}
			if !drop && !rawShootingEnvPattern.MatchString(userSupplement) && rawShootingEnvPattern.MatchString(item) {
				drop = true
			}
			if !drop {
				filtered = append(filtered, item)
			}
		}
		brief.Preserve = filtered
	}
	if brief.Genre == "" {
		brief.Genre = "原创剧情电商短视频"
	}
	if brief.VisualStyle == "" {
		brief.VisualStyle = "按新剧情场景自然布光，清晰呈现商品真实材质与色彩"
	}
}

// productFactPhysicalRules builds universal, ZERO-category-hardcoded physical &
// structural interaction rules dynamically from the ProductFactProfile dossier.
func productFactPhysicalRules(facts *ProductFactProfile, insight ViralInsight) string {
	var b strings.Builder
	b.WriteString("【全品类商品结构与物理一致性约束（严禁硬编码或跨面错位）】\n")
	b.WriteString("- 商品尚未登场（NOT_PRESENT）时不检查支撑/接触/使用动作。\n")
	b.WriteString("- 商品露出（VISIBLE）时须平稳放置于新剧情场景的真实承载面（桌面/地面/台面/支架/手持/穿戴等），严禁悬空。\n")
	b.WriteString("- 商品操作/使用（IN_USE / RESULT）必须写清：操作前状态 → 商品姿态与朝向 → 目标部件所在面 → 手/工具接触点 → 运动方向 → 执行过程 → 可观察反馈 → 完成状态。严禁切镜后改变部件所在面（如某接口位于底面/侧面，操作镜头必须先展示该面朝向工具或手部再接触，绝不可插入其他表面！）。\n")
	b.WriteString("- 严格依据真实比例、材质、重量与连接关系，禁止失真特技、穿模、变形、凭空增加不存在的按钮/屏幕/指示灯或未确认参数。\n")
	if facts != nil {
		if facts.ProductSummary != "" {
			fmt.Fprintf(&b, "- 已确认本体摘要：%s\n", facts.ProductSummary)
		}
		if facts.DimensionsScale != "" {
			fmt.Fprintf(&b, "- 比例参考：%s\n", facts.DimensionsScale)
		}
		var confirmedParts []string
		for _, p := range facts.Parts {
			if p.Certainty == "confirmed" {
				loc := firstNonEmpty(p.Location, p.VisibleOn)
				if loc != "" {
					confirmedParts = append(confirmedParts, fmt.Sprintf("%s（位于%s，功能：%s）", p.Name, loc, firstNonEmpty(p.Function, "未确认")))
				} else {
					confirmedParts = append(confirmedParts, fmt.Sprintf("%s（功能：%s）", p.Name, firstNonEmpty(p.Function, "未确认")))
				}
			}
		}
		if len(confirmedParts) > 0 {
			fmt.Fprintf(&b, "- 已确认部件与精确位置：%s\n", strings.Join(confirmedParts, "；"))
		}
		if len(facts.ConfirmedOps) > 0 {
			var ops []string
			for _, op := range facts.ConfirmedOps {
				if op.Certainty == "confirmed" {
					ops = append(ops, fmt.Sprintf("%s（%s→%s→%s）", op.Name, firstNonEmpty(op.ProductPosture, op.TargetPart), op.MotionDirection, op.Feedback))
				}
			}
			if len(ops) > 0 {
				fmt.Fprintf(&b, "- 已确认真实操作：%s\n", strings.Join(ops, "；"))
			}
		}
		if len(facts.PhysicalRules) > 0 {
			fmt.Fprintf(&b, "- 商品自身物理边界：%s\n", strings.Join(facts.PhysicalRules, "；"))
		}
		if len(facts.Unknowns) > 0 {
			fmt.Fprintf(&b, "- 未知/未确认项（严禁编造或演成确定事实）：%s\n", strings.Join(facts.Unknowns, "；"))
		}
		if len(facts.ExcludedRawEnvs) > 0 {
			fmt.Fprintf(&b, "- 原素材拍摄环境隔离（严禁写入新剧情场景）：%s\n", strings.Join(facts.ExcludedRawEnvs, "；"))
		}
	} else if len(insight.Unknowns) > 0 {
		fmt.Fprintf(&b, "- 未知/未确认项（严禁编造）：%s\n", strings.Join(insight.Unknowns, "；"))
	}
	return strings.TrimSpace(b.String())
}

// buildCompactProductFactLock produces a concise, prompt-safe structural lock
// for a single video generation segment.
func buildCompactProductFactLock(facts *ProductFactProfile, insight ViralInsight, onlyVisibleParts bool) string {
	if facts == nil {
		if insight.Identity != "" {
			return "商品事实：" + insight.Identity + "。操作和结果以本段逐镜画面及确认依据为准。"
		}
		return ""
	}
	var parts []string
	if facts.ProductSummary != "" {
		parts = append(parts, facts.ProductSummary)
	} else if insight.Identity != "" {
		parts = append(parts, insight.Identity)
	}
	if onlyVisibleParts && len(facts.Parts) > 0 {
		var locItems []string
		for _, p := range facts.Parts {
			if p.Certainty != "confirmed" {
				continue
			}
			where := strings.TrimSpace(strings.Trim(p.VisibleOn+" "+p.Location, " "))
			if where != "" {
				locItems = append(locItems, p.Name+"在"+where)
			}
			if len(locItems) >= 6 {
				break
			}
		}
		if len(locItems) > 0 {
			parts = append(parts, "部件位置锁定："+strings.Join(locItems, "；"))
		}
	}
	out := strings.Join(parts, "。")
	if len(facts.ExcludedRawEnvs) > 0 {
		out += "。严禁出现原素材拍摄环境：" + strings.Join(facts.ExcludedRawEnvs[:min(6, len(facts.ExcludedRawEnvs))], "、")
	}
	return strings.TrimSpace(out)
}

// formatOperationSpecLine serializes a shot's 8-element operation spec concisely for video models.
func formatOperationSpecLine(spec *ViralShotOperationSpec) string {
	if spec == nil {
		return ""
	}
	var parts []string
	add := func(label, val string) {
		if v := strings.TrimSpace(val); v != "" {
			parts = append(parts, label+v)
		}
	}
	add("起态：", spec.PreState)
	add("姿态：", spec.ProductPosture)
	add("部位：", spec.TargetPart)
	add("接触：", spec.ContactPoint)
	add("方向：", spec.MotionDirection)
	add("过程：", spec.ExecutionSteps)
	add("反馈：", spec.ObservableFeedback)
	add("终态：", spec.EndState)
	if len(parts) == 0 {
		return ""
	}
	return "操作约束：" + strings.Join(parts, "；")
}

// formatAlignmentEntry turns a potentially raw JSON alignment object into a
// readable Chinese line so raw JSON never leaks into video model prompts.
func formatAlignmentEntry(entry string) string {
	trimmed := strings.TrimSpace(entry)
	if trimmed == "" {
		return ""
	}
	if !strings.HasPrefix(trimmed, "{") {
		return trimmed
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
		return ""
	}
	borrowed := strings.TrimSpace(stringValue(obj["borrowedTechnique"]))
	origRange := strings.TrimSpace(stringValue(obj["originalTimeRange"]))
	mapping := strings.TrimSpace(stringValue(obj["newSegmentMapping"]))
	method := strings.TrimSpace(stringValue(obj["shootingMethod"]))
	var parts []string
	if origRange != "" {
		parts = append(parts, "参考原片"+origRange)
	}
	if borrowed != "" {
		parts = append(parts, "借鉴手法："+borrowed)
	}
	if method != "" {
		parts = append(parts, "拍法："+method)
	}
	if mapping != "" {
		parts = append(parts, "用于："+mapping)
	}
	return strings.Join(parts, "，")
}

// alignmentMatchesSegment returns true when an alignment entry belongs to [start, end]
// (or is global/non-segment-specific). Entries explicitly targeting another segment number are excluded.
var segmentNumberPattern = regexp.MustCompile(`第\s*(\d+)\s*段`)

func alignmentMatchesSegment(line string, segIndex int, start, end int) bool {
	if line == "" {
		return false
	}
	matches := segmentNumberPattern.FindAllStringSubmatch(line, -1)
	if len(matches) == 0 {
		return true
	}
	targetSeg := fmt.Sprintf("%d", segIndex)
	for _, m := range matches {
		if m[1] == targetSeg {
			return true
		}
	}
	// If it mentions time range overlapping [start, end], also allow it.
	if start >= 0 && end > start {
		if strings.Contains(line, fmt.Sprintf("%d–%d", start, end)) || strings.Contains(line, fmt.Sprintf("%d-%d", start, end)) {
			return true
		}
	}
	return false
}

func anyFloatValue(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case json.Number:
		f, _ := x.Float64()
		return f
	default:
		return 0
	}
}

// enrichViralUsageStepsFromOpClips merges reusable confirmed reference-video
// operation clips into Insight.UsageSteps without duplicating existing steps.
func enrichViralUsageStepsFromOpClips(insight *ViralInsight, clips []ReferenceOperationClip) {
	if insight == nil || len(clips) == 0 {
		return
	}
	added := 0
	for _, clip := range clips {
		if !clip.Reusable {
			continue
		}
		summary := strings.TrimSpace(firstNonEmpty(clip.ActionSequence, clip.OperationName))
		if summary == "" {
			continue
		}
		if part := strings.TrimSpace(clip.TargetPart); part != "" && !strings.Contains(summary, part) {
			summary = part + "：" + summary
		}
		if fb := strings.TrimSpace(clip.FunctionalFeedback); fb != "" && !strings.Contains(summary, fb) {
			summary += "（反馈：" + fb + "）"
		}
		entry := "【参考实拍】" + videoReplicationClipRunes(summary, 120)
		dup := false
		for _, existing := range insight.UsageSteps {
			if existing == entry || (clip.OperationName != "" && strings.Contains(existing, clip.OperationName)) {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		insight.UsageSteps = append(insight.UsageSteps, entry)
		added++
		if added >= 4 {
			break
		}
	}
}
