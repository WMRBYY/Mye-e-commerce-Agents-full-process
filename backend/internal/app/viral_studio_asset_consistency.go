package app

import (
	"regexp"
	"slices"
	"strings"
)

const (
	studioLiveActionCharacterLock = "真人实拍写实摄影质感，自然真实人体比例，严禁Q版、卡通或3D手办化。"
	studioPlaceholderRoleSuffix   = "贴合本剧时代与身份的角色造型"
)

var (
	studioParentheticalPattern = regexp.MustCompile(`（[^）]*）|\([^)]*\)`)
	studioNegatedStylePattern  = regexp.MustCompile(`(?:严禁|禁止|不要|避免|非|无|不采用|不得出现)[^。；;\n]*(?:Q版|q版|卡通|动漫|手办|二次元|漫画|盲盒|粘土|黏土|3D|3d)[^。；;\n]*`)
	studioDistinctPrefixes     = []string{"假", "前", "表", "堂", "继", "亲", "后", "另一", "男", "女"}
	studioStrictDistinctExtra  = []string{"小", "老", "大", "二", "三", "四", "真", "新", "干", "旁", "对手"}
	studioModifierPrefixes     = []string{
		"微服私访", "微服出巡", "微服", "便装", "便衣", "乔装", "易容", "换装", "变装",
		"古装", "现代", "宋代", "唐代", "明代", "清代", "古代", "汉代", "秦代", "民国",
		"宫廷", "御膳", "皇宫", "酒楼", "客栈", "街边",
		"白衣", "黑衣", "青衣", "红衣", "锦衣", "粗布", "神秘",
		"年轻", "中年", "老年", "反派", "主角",
	}
	studioStylizedStyleIDs  = []string{"eastern-5", "eastern-6", "eastern-9", "youth-9", "youth-13", "felt-miniature-hybrid"}
	studioStylizedCreativeIDs = []string{"mini-world", "micro-world-real-sell", "dy-vfx-3", "fruit-mini", "painting-awakes"}
	studioStylizedKeywords  = []string{
		"卡通", "动漫", "二次元", "国漫", "日漫", "漫画", "Q版", "q版",
		"萌系", "盲盒", "手办", "粘土", "黏土", "皮影", "纸雕", "木偶",
		"绘本", "水墨动画", "像素", "3D动画", "3d动画", "动画风格",
		"chibi", "cartoon", "anime", "pixar", "disney",
	}
	studioEraKeywords = []string{"宋代", "唐代", "明代", "清代", "汉代", "秦代", "民国", "古代", "现代", "古装"}
)

func cleanStudioAssetName(name string) string {
	return strings.Trim(viralStudioStoryText(name, 60), "【】角色：场景 ")
}

func normalizeStudioCharacterBase(name string) string {
	cleaned := cleanStudioAssetName(name)
	cleaned = studioParentheticalPattern.ReplaceAllString(cleaned, "")
	return strings.TrimSpace(cleaned)
}

// isStudioCharacterSuffixAlias checks whether longName is a modified variant of
// shortName by suffix match only (never prefix match, so "老板" vs "老板娘" or
// "皇帝" vs "皇帝侍卫" will never merge).
func isStudioCharacterSuffixAlias(longName, shortName string) (string, bool) {
	longBase := normalizeStudioCharacterBase(longName)
	shortBase := normalizeStudioCharacterBase(shortName)
	if len([]rune(shortBase)) < 2 || longBase == shortBase {
		return "", false
	}
	if !strings.HasSuffix(longBase, shortBase) {
		return "", false
	}
	prefix := strings.TrimSpace(strings.TrimSuffix(longBase, shortBase))
	plen := len([]rune(prefix))
	if plen < 1 || plen > 6 {
		return "", false
	}
	return prefix, true
}

func isDistinctPersonPrefix(prefix string) bool {
	return slices.Contains(studioDistinctPrefixes, prefix)
}

func isStrictDistinctRawAssetPrefix(prefix string) bool {
	return isDistinctPersonPrefix(prefix) || slices.Contains(studioStrictDistinctExtra, prefix)
}

func isCharacterModifierPrefix(prefix string) bool {
	return slices.Contains(studioModifierPrefixes, prefix)
}

func isPlaceholderCharacterDescription(name, desc string) bool {
	d := strings.TrimSpace(desc)
	if d == "" || d == strings.TrimSpace(name) {
		return true
	}
	if strings.Contains(d, studioPlaceholderRoleSuffix) {
		return true
	}
	return false
}

func studioCharacterAssetRichness(a viralStudioStoryAsset, hasDirectLines bool) int {
	score := 0
	if !a.VoiceOnly {
		score += 1000
	}
	if !isPlaceholderCharacterDescription(a.Name, a.Description) {
		score += 500 + min(400, len([]rune(strings.TrimSpace(a.Description))))
	}
	if strings.TrimSpace(a.Prompt) != "" {
		score += 200
	}
	if hasDirectLines {
		score += 10
	}
	return score
}

func shouldMergeRawCharacterAssets(a, b viralStudioStoryAsset, hasLinesA, hasLinesB bool) bool {
	baseA := normalizeStudioCharacterBase(a.Name)
	baseB := normalizeStudioCharacterBase(b.Name)
	if baseA != "" && baseA == baseB {
		return true
	}
	if prefix, ok := isStudioCharacterSuffixAlias(a.Name, b.Name); ok {
		if isCharacterModifierPrefix(prefix) {
			return true
		}
		if !isStrictDistinctRawAssetPrefix(prefix) && (!hasLinesA || !hasLinesB || isPlaceholderCharacterDescription(a.Name, a.Description) || isPlaceholderCharacterDescription(b.Name, b.Description)) {
			return true
		}
	}
	if prefix, ok := isStudioCharacterSuffixAlias(b.Name, a.Name); ok {
		if isCharacterModifierPrefix(prefix) {
			return true
		}
		if !isStrictDistinctRawAssetPrefix(prefix) && (!hasLinesA || !hasLinesB || isPlaceholderCharacterDescription(a.Name, a.Description) || isPlaceholderCharacterDescription(b.Name, b.Description)) {
			return true
		}
	}
	return false
}

func mergeStudioCharacterPair(winner, loser viralStudioStoryAsset) viralStudioStoryAsset {
	if winner.VoiceOnly && !loser.VoiceOnly {
		winner.VoiceOnly = false
	}
	if isPlaceholderCharacterDescription(winner.Name, winner.Description) && !isPlaceholderCharacterDescription(loser.Name, loser.Description) {
		winner.Description = loser.Description
	}
	if strings.TrimSpace(winner.Prompt) == "" && strings.TrimSpace(loser.Prompt) != "" {
		winner.Prompt = loser.Prompt
	}
	if winner.VoiceGender == "" && loser.VoiceGender != "" {
		winner.VoiceGender = loser.VoiceGender
	}
	if strings.TrimSpace(winner.VoicePrompt) == "" && strings.TrimSpace(loser.VoicePrompt) != "" {
		winner.VoicePrompt = loser.VoicePrompt
	}
	if strings.TrimSpace(winner.VoiceText) == "" && strings.TrimSpace(loser.VoiceText) != "" {
		winner.VoiceText = loser.VoiceText
	}
	return winner
}

// dedupeRawStudioCharacterAssets cleans and merges duplicate character assets
// (e.g. rich "微服皇帝" + thin stub "皇帝", or "皇帝" + "皇帝（微服）"),
// returning the deduplicated slice and an alias->canonical map.
func dedupeRawStudioCharacterAssets(raw []viralStudioStoryAsset, rawSpeakerLines map[string][]string) ([]viralStudioStoryAsset, map[string]string) {
	aliasToCanonical := map[string]string{}
	var result []viralStudioStoryAsset
	seenScene := map[string]bool{}

	for _, a := range raw {
		a.Name = cleanStudioAssetName(a.Name)
		a.Kind = strings.ToLower(strings.TrimSpace(a.Kind))
		if a.Name == "" || (a.Kind != "character" && a.Kind != "scene") {
			continue
		}
		a.Description = viralStudioStoryText(a.Description, 480)
		a.Prompt = viralStudioStoryText(a.Prompt, 1800)
		if a.Kind == "character" {
			a.VoiceGender = normalizeViralStudioVoiceGender(a.VoiceGender)
			a.VoicePrompt = viralStudioStoryText(a.VoicePrompt, 360)
			a.VoiceText = strings.Trim(viralStudioStoryText(a.VoiceText, 100), "“”\"'「」『』 ")
		}
		if a.Kind == "scene" {
			if seenScene[a.Name] {
				continue
			}
			seenScene[a.Name] = true
			result = append(result, a)
			continue
		}

		// Merge exact or alias character duplicate.
		merged := false
		for i := range result {
			existing := result[i]
			if existing.Kind != "character" {
				continue
			}
			hasLinesExisting := len(rawSpeakerLines[existing.Name]) > 0
			hasLinesCur := len(rawSpeakerLines[a.Name]) > 0
			if existing.Name != a.Name && !shouldMergeRawCharacterAssets(existing, a, hasLinesExisting, hasLinesCur) {
				continue
			}
			if existing.Name == a.Name {
				if studioCharacterAssetRichness(a, hasLinesCur) > studioCharacterAssetRichness(existing, hasLinesExisting) {
					result[i] = mergeStudioCharacterPair(a, existing)
				} else {
					result[i] = mergeStudioCharacterPair(existing, a)
				}
			} else if studioCharacterAssetRichness(a, hasLinesCur) > studioCharacterAssetRichness(existing, hasLinesExisting) {
				oldName := existing.Name
				result[i] = mergeStudioCharacterPair(a, existing)
				aliasToCanonical[oldName] = a.Name
				for k, v := range aliasToCanonical {
					if v == oldName {
						aliasToCanonical[k] = a.Name
					}
				}
			} else {
				result[i] = mergeStudioCharacterPair(existing, a)
				aliasToCanonical[a.Name] = existing.Name
			}
			merged = true
			break
		}
		if !merged {
			result = append(result, a)
		}
	}
	return result, aliasToCanonical
}

// resolveStudioSpeakerAlias maps a dialogue speaker name onto an existing
// character asset when it is an unambiguous alias (exact, normalized base, or
// non-distinct suffix alias). Returns "" if unmatched or ambiguous.
func resolveStudioSpeakerAlias(speaker string, chars []viralStudioStoryAsset, directSpeakerSet map[string]bool) string {
	sp := strings.TrimSpace(speaker)
	if sp == "" {
		return ""
	}
	for _, c := range chars {
		if c.Kind == "character" && c.Name == sp {
			return c.Name
		}
	}
	spBase := normalizeStudioCharacterBase(sp)
	if spBase != "" {
		var baseMatches []string
		for _, c := range chars {
			if c.Kind == "character" && normalizeStudioCharacterBase(c.Name) == spBase {
				baseMatches = append(baseMatches, c.Name)
			}
		}
		if len(baseMatches) == 1 {
			return baseMatches[0]
		}
	}
	var suffixMatches []string
	for _, c := range chars {
		if c.Kind != "character" {
			continue
		}
		if prefix, ok := isStudioCharacterSuffixAlias(c.Name, sp); ok && !isDistinctPersonPrefix(prefix) {
			suffixMatches = append(suffixMatches, c.Name)
			continue
		}
		if prefix, ok := isStudioCharacterSuffixAlias(sp, c.Name); ok && !isDistinctPersonPrefix(prefix) {
			suffixMatches = append(suffixMatches, c.Name)
		}
	}
	if len(suffixMatches) == 1 {
		return suffixMatches[0]
	}
	if len(suffixMatches) > 1 {
		var orphaned []string
		for _, name := range suffixMatches {
			if !directSpeakerSet[name] {
				orphaned = append(orphaned, name)
			}
		}
		if len(orphaned) == 1 {
			return orphaned[0]
		}
	}
	return ""
}

// canonicalizeStudioSegmentSpeakers rewrites dialogue speaker labels that are
// unambiguous aliases of canonical character assets. Returns the updated
// segments slice (only mutated if a rewrite occurred) and the alias map.
func canonicalizeStudioSegmentSpeakers(segments []ViralStorySegment, rawAssets []viralStudioStoryAsset) ([]ViralStorySegment, []viralStudioStoryAsset, map[string]string, bool) {
	rawSpeakerLines := map[string][]string{}
	directSpeakerSet := map[string]bool{}
	for _, seg := range segments {
		for _, d := range seg.Dialogues {
			sp := strings.TrimSpace(d.Speaker)
			ln := strings.TrimSpace(d.Line)
			if sp == "" || ln == "" {
				continue
			}
			directSpeakerSet[sp] = true
			rawSpeakerLines[sp] = append(rawSpeakerLines[sp], ln)
		}
	}
	cleanedAssets, aliasToCanonical := dedupeRawStudioCharacterAssets(rawAssets, rawSpeakerLines)

	var charAssets []viralStudioStoryAsset
	for _, a := range cleanedAssets {
		if a.Kind == "character" {
			charAssets = append(charAssets, a)
		}
	}

	speakerResolved := map[string]string{}
	for sp := range directSpeakerSet {
		if canon, ok := aliasToCanonical[sp]; ok && canon != "" && canon != sp {
			speakerResolved[sp] = canon
			continue
		}
		if canon := resolveStudioSpeakerAlias(sp, charAssets, directSpeakerSet); canon != "" && canon != sp {
			speakerResolved[sp] = canon
		}
	}

	if len(speakerResolved) == 0 {
		return segments, cleanedAssets, aliasToCanonical, false
	}

	rewrote := false
	outSegs := slices.Clone(segments)
	for i := range outSegs {
		if len(outSegs[i].Dialogues) == 0 {
			continue
		}
		dlgs := slices.Clone(outSegs[i].Dialogues)
		changed := false
		for j := range dlgs {
			sp := strings.TrimSpace(dlgs[j].Speaker)
			if canon, ok := speakerResolved[sp]; ok && canon != "" && canon != sp {
				dlgs[j].Speaker = canon
				changed = true
				rewrote = true
			}
		}
		if changed {
			outSegs[i].Dialogues = dlgs
		}
	}
	return outSegs, cleanedAssets, aliasToCanonical, rewrote
}

func inferStoryEraHint(assets []viralStudioStoryAsset, segments []ViralStorySegment) string {
	var corpus strings.Builder
	for _, a := range assets {
		if !isPlaceholderCharacterDescription(a.Name, a.Description) {
			corpus.WriteString(a.Description)
			corpus.WriteByte(' ')
		}
	}
	for _, seg := range segments {
		corpus.WriteString(seg.Action)
		corpus.WriteByte(' ')
	}
	text := corpus.String()
	for _, era := range studioEraKeywords {
		if strings.Contains(text, era) {
			return era
		}
	}
	return ""
}

func hasStylizedMediumKeyword(text string) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}
	stripped := strings.ReplaceAll(text, studioLiveActionCharacterLock, "")
	stripped = studioNegatedStylePattern.ReplaceAllString(stripped, "")
	lower := strings.ToLower(stripped)
	for _, kw := range studioStylizedKeywords {
		if strings.Contains(lower, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}

func studioUsesStylizedChoice(p VideoReplicationParameters) bool {
	if p.Viral == nil {
		return false
	}
	if slices.Contains(studioStylizedStyleIDs, strings.TrimSpace(p.Viral.StudioChoices.Style)) {
		return true
	}
	for _, id := range []string{strings.TrimSpace(p.Viral.StudioChoices.Template), strings.TrimSpace(p.Viral.StudioChoices.Creative)} {
		if id != "" && slices.Contains(studioStylizedCreativeIDs, id) {
			return true
		}
	}
	return false
}

func studioUsesStylizedArtMedium(p VideoReplicationParameters, assets []viralStudioStoryAsset) bool {
	if studioUsesStylizedChoice(p) {
		return true
	}
	if p.Viral != nil {
		fields := []string{
			p.Viral.StudioChoices.Template,
			p.Viral.StudioChoices.Creative,
			p.Viral.DramaStyle,
			p.Viral.VideoStyle,
			p.Viral.Supplement,
		}
		if p.Viral.CreativeSettings != nil {
			fields = append(fields, p.Viral.CreativeSettings.CustomRequirement)
		}
		for _, f := range fields {
			if hasStylizedMediumKeyword(f) {
				return true
			}
		}
	}
	for _, a := range assets {
		if a.Kind == "character" && !a.VoiceOnly {
			if hasStylizedMediumKeyword(a.Description) {
				return true
			}
		}
	}
	return false
}

func ensureStudioCharacterStyleConsistency(p VideoReplicationParameters, assets []viralStudioStoryAsset) {
	if studioUsesStylizedArtMedium(p, assets) {
		return
	}
	lockRunes := len([]rune(studioLiveActionCharacterLock))
	for i := range assets {
		a := &assets[i]
		if a.Kind != "character" || a.VoiceOnly {
			continue
		}
		if !strings.Contains(a.Description, "严禁Q版") && !strings.Contains(a.Description, "真人实拍写实") {
			base := strings.TrimSpace(a.Description)
			if base == "" {
				a.Description = studioLiveActionCharacterLock
			} else if strings.Contains(base, "服化道适配") {
				// Prepend live-action lock so trailing b.Character constraints are never sliced off.
				idx := strings.Index(base, "服化道适配")
				prefix := strings.TrimRight(strings.TrimSpace(base[:idx]), "。；; ")
				tail := strings.TrimSpace(base[idx:])
				maxTail := max(1, 499-lockRunes-1)
				if len([]rune(tail)) >= maxTail {
					a.Description = studioLiveActionCharacterLock + videoReplicationClipRunes(tail, maxTail)
				} else {
					rem := max(0, 499-lockRunes-len([]rune(tail))-2)
					if rem > 0 && prefix != "" {
						a.Description = studioLiveActionCharacterLock + videoReplicationClipRunes(prefix, rem) + "。" + tail
					} else {
						a.Description = studioLiveActionCharacterLock + tail
					}
				}
			} else {
				base = strings.TrimRight(videoReplicationClipRunes(base, max(1, 499-lockRunes)), "。；; ")
				a.Description = base + "。" + studioLiveActionCharacterLock
			}
		}
		if !strings.Contains(a.Prompt, "严禁Q版") && !strings.Contains(a.Prompt, "真人实拍写实") {
			base := strings.TrimSpace(a.Prompt)
			if base == "" {
				a.Prompt = studioLiveActionCharacterLock
			} else {
				a.Prompt = studioLiveActionCharacterLock + videoReplicationClipRunes(base, max(1, 2000-lockRunes))
			}
		}
	}
}
