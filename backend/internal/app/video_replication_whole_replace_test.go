package app

import (
	"encoding/json"
	"strings"
	"testing"

	"yingce/backend/internal/model"
)

func TestReplicationSegmentRelativeTimesAndStickerDedupe(t *testing.T) {
	const seg2Raw = "同一低角度手持跟拍继续，白底浅棕斑犬与红棕色松鼠玩偶位于地面中景。15至17秒狗松开后肢并绕到玩偶侧后方；17至19秒低头叼住蓬松卷尾拖行；20至22秒将玩偶按倒，侧躺用前肢环抱啃咬；23至25秒起身用鼻尖顶、前爪拍；26至28秒追到窝垫边缘低头嗅咬。"
	got := normalizeReplicationSegmentTimes(seg2Raw, 15000, 28000)
	for _, want := range []string{"0至2秒", "2至4秒", "5至7秒", "8至10秒", "11至13秒"} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected shifted clip-local time %q in %q", want, got)
		}
	}
	for _, stale := range []string{"15至17秒", "17至19秒", "20至22秒", "26至28秒"} {
		if strings.Contains(got, stale) {
			t.Fatalf("unshifted global timestamp %q remained in %q", stale, got)
		}
	}
	// Already clip-local timestamps must remain untouched.
	if same := normalizeReplicationSegmentTimes(got, 15000, 28000); same != got {
		t.Fatalf("already-local timestamps were mutated: %q -> %q", got, same)
	}
	// Stripping adapted burned-in sticker edits preserves non-subtitle scene edits.
	edits := stripAdaptedSubtitleSceneEdits("画面中央字幕文字“跳跳🐷”→修改为“跳跳🐿️”；左侧蓝色坐垫→浅灰坐垫", true)
	if edits != "左侧蓝色坐垫→浅灰坐垫" {
		t.Fatalf("unexpected stripped scene edits: %q", edits)
	}
	changes := stripAdaptedSubtitleSceneEdits("字幕中的猪名与猪形表情改为“跳跳松鼠”，全片不出现猪相关字样；其余三行静态字幕的位置、句式与居家手持节奏保持。", true)
	if changes != "" {
		t.Fatalf("expected pure burned-subtitle preservation clause to be cleared when SubtitlesAdapted=true, got %q", changes)
	}
	clauses := videoReplicationSceneEditClauses("左侧蓝色坐垫→修改为浅灰坐垫", "@视频1")
	if len(clauses) != 1 || clauses[0] != "把 @视频1 中的左侧蓝色坐垫替换成浅灰坐垫" {
		t.Fatalf("double verb remained in scene edit clause: %v", clauses)
	}
}

func TestReplicationLongSingleShotMultiSegmentFrames(t *testing.T) {
	video := VideoReplicationVideoAnalysis{
		DurationMs: 28000,
		Shots: []VideoReplicationSourceShot{
			{Index: 0, StartMs: 0, EndMs: 28000, KeyframeResourceID: "mid-14s"},
		},
	}
	segments := []videoReplicationAutoSegment{
		{Index: 1, StartMs: 0, EndMs: 15000, Start: 0, End: 15, Seconds: 15},
		{Index: 2, StartMs: 15000, EndMs: 28000, Start: 15, End: 28, Seconds: 13},
	}
	rawPicked := videoReplicationStructureFrames(video, segments, 10)
	inRange := make([][]VideoReplicationSourceShot, len(segments))
	count := 0
	for i := range segments {
		inRange[i] = replicationInSegmentFrames(rawPicked[i], segments[i])
		count += len(inRange[i])
	}
	if len(inRange[0]) != 1 || len(inRange[1]) != 0 {
		t.Fatalf("expected 14s frame only in segment 1, got seg1=%d seg2=%d", len(inRange[0]), len(inRange[1]))
	}
	extra := replicationSegmentExtraFrameTimes(video, segments, inRange, 10-count)
	if len(extra[0]) < 3 || len(extra[1]) < 4 {
		t.Fatalf("expected dense in-segment sampling for 15s+13s continuous video, got %v", extra)
	}
	if extra[0][0] > 500 || extra[1][0] < 15000 || extra[1][0] > 15500 {
		t.Fatalf("expected near-frame-0 anchor in each segment, got seg1[0]=%d seg2[0]=%d", extra[0][0], extra[1][0])
	}
	for _, ts := range extra[1] {
		if ts < 15000 || ts >= 28000 {
			t.Fatalf("segment 2 sample %d out of [15000, 28000)", ts)
		}
	}
}

func TestReplicationWholeProductEditLeadAndBodyReview(t *testing.T) {
	one := 1
	params := VideoReplicationParameters{
		Workspace:   "video",
		Auto:        true,
		ReplaceMode: "combination",
		SubjectHint: "跳跳猪玩具",
		ProductName: "跳跳松鼠玩具",
	}
	board := VideoReplicationStoryboard{
		SourceLook:       "戴蓝头盔的浅色毛绒小猪",
		NewSubject:       "红棕色趴卧大尾巴松鼠玩偶",
		Subtitles:        true,
		SubtitlesAdapted: true,
		Changes:          "字幕中的猪名与猪形表情改为“跳跳松鼠”；其余三行静态字幕的位置、句式与居家手持节奏保持。",
		Shots: []VideoReplicationShot{{
			ID:              "shot_seg2",
			Index:           0,
			DurationSec:     13,
			SourceStartMs:   15000,
			SourceEndMs:     28000,
			ProductPresence: "hero",
			SceneEdits:      "画面中央字幕文字“跳跳🐷”→修改为“跳跳🐿️”。",
		}},
	}
	analysis := &VideoReplicationAnalysis{
		Counts: VideoReplicationCounts{People: "0（全程无出镜人物，仅有宠物狗与玩具）"},
		Materials: []VideoReplicationMaterialProfile{{
			AssetID:  "a1",
			Category: model.VideoReplicationAssetProductImage,
			Profile: map[string]any{
				"visualRole":  "body",
				"evidence":    "画面展示同一松鼠玩偶的正面、侧面及背面三个角度，呈趴卧姿态。",
				"orientation": "包含正视、左视及后视。",
			},
		}},
		Videos: []VideoReplicationVideoAnalysis{{
			DurationMs: 28000,
			Shots: []VideoReplicationSourceShot{{
				StartMs:        0,
				EndMs:          28000,
				PersonAction:   "无（全程无人物出镜）",
				ProductDisplay: "17-19s狗叼住蓝色盔缘拖行；20-25s狗侧卧环抱；26-28s被狗身遮挡",
			}},
		}},
		Structure: &VideoReplicationStructure{
			Skills: []string{"replicate-combination", "replicate-product"},
			Segments: []VideoReplicationStructureSegment{{
				Index:    1,
				Presence: "hero",
				Placements: []replicationPlacement{{
					Cut:    1,
					Target: "product",
					State:  "visible",
					Count:  &one,
					At:     "地面中景，随狗的动作移动",
					Clear:  "移除蓝色头盔造型、粉色猪鼻与猪耳特征",
					Result: "替换为红棕色趴卧松鼠",
				}},
			}},
		},
	}
	refs := []map[string]string{{"assetId": "a1", "category": model.VideoReplicationAssetProductImage, "resourceId": "r1"}}
	cleanBoard := board
	cleanBoard.Changes = stripAdaptedSubtitleSceneEdits(cleanBoard.Changes, true)
	cleanShot := board.Shots[0]
	cleanShot.SceneEdits = stripAdaptedSubtitleSceneEdits(cleanShot.SceneEdits, true)
	skillPrompt := replicationSkillEdit("product", params, cleanShot, cleanBoard, "你的文案需要改成不要叫跳跳猪 改成跳跳松鼠", refs)
	if !strings.HasPrefix(skillPrompt, "编辑视频：把 @视频1 中的跳跳猪玩具（戴蓝头盔的浅色毛绒小猪）替换成 @图片1 中的商品（红棕色趴卧大尾巴松鼠玩偶）。\n整件替换锁：") {
		t.Fatalf("missing front-loaded edit command and whole-product lock:\n%s", skillPrompt)
	}
	if strings.Contains(skillPrompt, "替换成修改为") || strings.Contains(skillPrompt, "其余三行静态字幕") {
		t.Fatalf("contradictory sticker instructions remained:\n%s", skillPrompt)
	}
	placed, err := replicationPlacedReferences(analysis, "product", videoReplicationTarget{index: 0, sourceStartMs: 15000, sourceEndMs: 28000}, refs)
	if err != nil || strings.Contains(placed, "清除移除") || !strings.Contains(placed, "清除蓝色头盔造型") {
		t.Fatalf("placement clear verb malformed: err=%v placed=%s", err, placed)
	}
	visual := videoReplicationVisualContractFor(analysis, "product", params, refs)
	if strings.Contains(visual, "不蜡像脸") || !strings.Contains(visual, "原片无人出镜") {
		t.Fatalf("zero-person pet video still received human face prose: %s", visual)
	}
	binding := replicationMaterialBindings(analysis, refs)
	if !strings.Contains(binding, "多角度视图资料") || !strings.Contains(binding, "禁止并排画出多视图") {
		t.Fatalf("expected multi-view single-item clarification in binding: %s", binding)
	}

	// Body review must sample occluded/rolling floor cuts and reject partial helmet-only recoloring leaving pink snout.
	w := replicationReviewWindow{Start: 15000, End: 28000, Count: 1}
	samples := replicationPhysicalSamples([]string{"product"}, analysis, &board, w, 28000, 28000)
	if len(samples) != 1 || len(samples[0].BodyCells) == 0 || samples[0].Focus != "遮挡及翻滚中的实物" {
		t.Fatalf("expected BodyCells populated for occluded/floor pet interaction cut, got %+v", samples)
	}
	if label := replicationBodyConflict("棕色外壳下边缘仍露出旧猪鼻与粉色猪耳"); label != "旧实物残留" {
		t.Fatalf("expected partial pig snout/ear residue to trigger 旧实物残留, got %q", label)
	}
	_ = json.Marshal
}
