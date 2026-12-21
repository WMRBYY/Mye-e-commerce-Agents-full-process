package app

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"yingce/backend/internal/model"
)

var (
	rawJSONLeakPattern = regexp.MustCompile(`\{\s*"(?:borrowedTechnique|originalTimeRange|newSegmentMapping|shootingMethod|version|genre|visualStyle|artDirection|conflicts)"`)
	surfaceNames       = []string{"底面", "底部", "背面", "后背", "背后", "正面", "前面", "左侧", "右侧", "顶面", "顶部"}
)

// validateViralPreGeneration executes deterministic pre-generation checks BEFORE
// any paid video tasks are submitted:
// 1. No raw JSON object leakage into segment prompts.
// 2. No excluded raw reference background terms in new-scene shots.
// 3. No invented functions listed in ProductFacts.Unknowns (conservative check).
// 4. No cross-surface part-location vs posture contradictions (e.g., port located
//    on 底面/底部 while an insertion/plugging shot places the cable into 背面/后背!).
// 5. All @图片N tokens resolve inside the segment's actual image references.
func validateViralPreGeneration(
	script ViralScript,
	inputs *ViralScriptInputs,
	segments []ViralGenerateSegment,
	shots []VideoReplicationShot,
	images []model.VideoReplicationAsset,
	userSupplement string,
) []string {
	var blockingIssues []string
	var facts *ProductFactProfile
	if inputs != nil {
		facts = inputs.ProductFacts
	}
	// 1. Raw JSON leakage
	for i, seg := range segments {
		if rawJSONLeakPattern.MatchString(seg.Prompt) {
			blockingIssues = append(blockingIssues, fmt.Sprintf("第 %d 段提示词混入原始 JSON 参考结构，已拦截防止污染生成画面", i+1))
		}
	}
	// 2. Excluded raw reference background leakage
	if facts != nil && len(facts.ExcludedRawEnvs) > 0 {
		for i, seg := range segments {
			for _, env := range facts.ExcludedRawEnvs {
				env = strings.TrimSpace(env)
				if len([]rune(env)) < 3 || strings.Contains(userSupplement, env) {
					continue
				}
				// Ignore lines explicitly forbidding the environment ("严禁出现原素材拍摄环境：...").
				for _, line := range strings.Split(seg.Prompt, "\n") {
					if strings.Contains(line, "严禁") || strings.Contains(line, "禁止") || strings.Contains(line, "不含") || strings.Contains(line, "排除") {
						continue
					}
					if strings.Contains(line, env) {
						blockingIssues = append(blockingIssues, fmt.Sprintf("第 %d 段残留了原素材拍摄环境「%s」，请替换为新剧情场景", i+1, env))
						break
					}
				}
			}
		}
	}
	// 3. Part-location vs operation-surface contradiction (100% generic from ProductFactProfile.Parts!)
	if facts != nil && len(facts.Parts) > 0 {
		for idx, sh := range script.Shots {
			actionText := sh.Visual
			if sh.OperationSpec != nil {
				actionText += " " + sh.OperationSpec.ProductPosture + " " + sh.OperationSpec.TargetPart + " " + sh.OperationSpec.ContactPoint + " " + sh.OperationSpec.ExecutionSteps
			}
			for _, part := range facts.Parts {
				if part.Certainty != "confirmed" || part.Name == "" {
					continue
				}
				confirmedFace := extractCanonicalSurface(part.VisibleOn + " " + part.Location)
				if confirmedFace == "" {
					continue
				}
				if !strings.Contains(actionText, part.Name) && !(sh.OperationSpec != nil && strings.Contains(sh.OperationSpec.TargetPart, part.Name)) {
					continue
				}
				// Only flag explicit opposite/incompatible surface claims in the same operation shot.
				claimedFace := ""
				if sh.OperationSpec != nil {
					claimedFace = extractCanonicalSurface(sh.OperationSpec.TargetPart + " " + sh.OperationSpec.ContactPoint)
				}
				if claimedFace == "" {
					if m := regexp.MustCompile(`(?:插入|插进|接入|按压|点击|旋开|打开|扣在)(?:[^\n。；，]{0,8})(底面|底部|背面|后背|背后|正面|前面|顶面|顶部|左侧|右侧)`).FindStringSubmatch(sh.Visual); len(m) == 2 {
						claimedFace = canonicalizeSurface(m[1])
					}
				}
				if claimedFace != "" && claimedFace != confirmedFace && !isCompatibleSurfacePair(confirmedFace, claimedFace) {
					blockingIssues = append(blockingIssues, fmt.Sprintf("镜头 %d（%g–%g秒）操作部件「%s」位置冲突：档案确认位于%s，但分镜写成了%s", idx+1, sh.Start, sh.End, part.Name, confirmedFace, claimedFace))
				}
			}
		}
	}
	// 4. Conservative unconfirmed-function check against explicit negated/unknown assertions in facts.Unknowns
	if facts != nil && len(facts.Unknowns) > 0 {
		for idx, sh := range script.Shots {
			if sh.OperationSpec == nil && sh.ProductionMode == ProductionModeAIOriginal {
				continue
			}
			combined := sh.Visual + " " + sh.Voiceover
			for _, unk := range facts.Unknowns {
				u := strings.TrimSpace(unk)
				if len([]rune(u)) < 4 {
					continue
				}
				// Generic extraction: strip uncertainty phrasing from unknowns and block shots
				// that affirmatively claim an unconfirmed behavior/mechanism without hedging.
				for _, tok := range extractUnknownFeatureTokens(u) {
					if !strings.Contains(combined, tok) {
						continue
					}
					if hasAffirmativeClaim(combined, tok) && !hasUncertaintyQualifier(combined) {
						blockingIssues = append(blockingIssues, fmt.Sprintf("镜头 %d（%g–%g秒）写入了未确认的商品行为「%s」，与商品事实档案 unknowns（%s）冲突", idx+1, sh.Start, sh.End, tok, u))
						break
					}
				}
			}
		}
	}
	// 5. Image index integrity check
	for i, seg := range segments {
		if i < len(shots) && shots[i].ProductionMode == ProductionModeRealClipBgReplace {
			continue
		}
		for _, m := range viralImageMention.FindAllStringSubmatch(seg.Prompt, -1) {
			n, err := strconv.Atoi(m[1])
			if err != nil || n < 1 || n > len(images) {
				blockingIssues = append(blockingIssues, fmt.Sprintf("第 %d 段引用了不存在的 @图片%s（共 %d 张图）", i+1, m[1], len(images)))
			}
		}
	}
	return blockingIssues
}

func canonicalizeSurface(s string) string {
	switch s {
	case "底面", "底部":
		return "底面"
	case "背面", "后背", "背后":
		return "背面"
	case "正面", "前面":
		return "正面"
	case "顶面", "顶部":
		return "顶面"
	case "左侧":
		return "左侧"
	case "右侧":
		return "右侧"
	default:
		return ""
	}
}

func extractCanonicalSurface(text string) string {
	for _, name := range surfaceNames {
		if strings.Contains(text, name) {
			return canonicalizeSurface(name)
		}
	}
	return ""
}

func isCompatibleSurfacePair(a, b string) bool {
	if a == b {
		return true
	}
	return false
}

// suppressLeakageLines strips raw JSON alignment remnants defensively when rebuilding legacy prompts.
func scrubSegmentRawJSON(prompt string) string {
	var kept []string
	for _, line := range strings.Split(prompt, "\n") {
		if rawJSONLeakPattern.MatchString(line) {
			if formatted := formatAlignmentEntry(strings.TrimSpace(line)); formatted != "" {
				kept = append(kept, formatted)
			}
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// segmentHasOnlyAIOriginalShots checks whether a segment has zero product video reference needs.
func segmentUsesProductRef(shots []ViralScriptShot, start, end int) bool {
	return slices.ContainsFunc(shots, func(sh ViralScriptShot) bool {
		return sh.End > float64(start) && sh.Start < float64(end) && (viralShotMentionsPrimaryProduct(sh) || sh.OperationSpec != nil || sh.ProductionMode != ProductionModeAIOriginal)
	})
}

var (
	unknownStripPhrases = []string{"尚不明确", "暂未确认", "未确认", "不确定", "不知道", "是否有", "有没有", "是否支持", "是否具备", "是否包含", "是否可以", "是否能", "是否会", "能否", "是否", "具体", "实际", "详细", "未知", "待确认", "？", "?"}
	unknownSplitPattern = regexp.MustCompile(`[，,、/；;：\s]+|(?:以及|或者|与|或)`)
	affirmativeCues     = []string{"亮起", "触发", "开启", "启动", "生效", "无效", "不可", "自动", "验证", "实测", "证明", "切换", "锁止", "锁定", "报警", "弹出", "闪烁", "熄灭", "发声", "播放", "响起", "断电", "保护"}
	uncertaintyCues     = []string{"可能", "或许", "猜测", "推测", "未确认", "待确认", "仅供参考", "需确认"}
)

func extractUnknownFeatureTokens(unknown string) []string {
	cleaned := strings.TrimSpace(unknown)
	for _, p := range unknownStripPhrases {
		cleaned = strings.ReplaceAll(cleaned, p, " ")
	}
	rawParts := unknownSplitPattern.Split(cleaned, -1)
	seen := map[string]bool{}
	var tokens []string
	for _, part := range rawParts {
		tok := strings.TrimSpace(part)
		if len([]rune(tok)) < 3 || seen[tok] {
			continue
		}
		seen[tok] = true
		tokens = append(tokens, tok)
	}
	return tokens
}

func hasAffirmativeClaim(text, token string) bool {
	idx := strings.Index(text, token)
	if idx < 0 {
		return false
	}
	// Inspect a window around the matched token for affirmative mechanism cues.
	start := max(0, idx-24)
	end := min(len(text), idx+len(token)+36)
	window := text[start:end]
	for _, cue := range affirmativeCues {
		if strings.Contains(window, cue) {
			return true
		}
	}
	return false
}

func hasUncertaintyQualifier(text string) bool {
	for _, cue := range uncertaintyCues {
		if strings.Contains(text, cue) {
			return true
		}
	}
	return false
}
