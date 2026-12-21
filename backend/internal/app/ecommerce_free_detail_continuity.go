package app

import (
	"fmt"
	"image"
	"io"
	"slices"
	"strings"

	"yingce/backend/internal/model"
)

const freeDetailWholePageMethod = `【花瓣旗舰纯白标题带+模块化长页，而非重复雾化散图】所有品类先按花瓣高赞商业详情页设计一张章节节奏鲜明的连续纵向画布，images只是交付切片，切片边界不是内容章节边界。用16%–20%高纯白(#FFFFFF)或洁净底色非对称双行标题带作为高级模块分隔（左双行深墨#221815+中灰#666666利益标，右(02)–(09)章节编号，严禁Lorem ipsum乱码），配统一12–16px纯白白缝(gutter)与16–20px微圆角维持全页秩序；段内主体必须大胆轮换版式原型（4格错落概览、高反差撞色概念隐喻舞台、1+2弧形箭头微距标注格、斜切双模式对照、●实心圆点人物生活近景、上1大下2小多场景拼贴、浅灰#F4F4F4洁净收束一览卡）！严禁全篇用同一种米白木桌/碎叶影雾气渐隐；照片装入边缘利落的满幅舞台或微圆角白缝画框，人物、商品、文字不在切线处被截断。`

// Only include immediate neighbors (previous, current, next) so a 10–20 screen
// detail page does not drown the image model in unrelated screens' descriptions.
func freeDetailWholePagePrompt(plan model.EcommercePlan, page model.EcommercePlanTask) string {
	var out strings.Builder
	out.WriteString("【连续长页衔接】切片边界不是内容章节边界；只绘制当前段内容，不把相邻段主体重复画入本段。")
	current := -1
	for i, p := range plan.Images {
		if p.ID == page.ID {
			current = i
			break
		}
	}
	if current < 0 {
		return out.String()
	}
	fmt.Fprintf(&out, "当前交付第%d/%d段。", current+1, len(plan.Images))
	if current > 0 {
		prev := plan.Images[current-1]
		fmt.Fprintf(&out, "\n上一段（第%d段，仅用于上下衔接，不重复绘制）：%s", current, ecommerceTruncate(prev.MainVisual, 80))
	}
	fmt.Fprintf(&out, "\n当前段（第%d段）：%s", current+1, ecommerceTruncate(page.MainVisual, 100))
	if current+1 < len(plan.Images) {
		next := plan.Images[current+1]
		fmt.Fprintf(&out, "\n下一段（第%d段，仅预留自然过渡，不提前绘制）：%s", current+2, ecommerceTruncate(next.MainVisual, 80))
	}
	return out.String()
}

// freeDetailPageHasCleanHeaderBand returns true when a screen deliberately
// begins with a clean #FFFFFF Huaban header band or finishes as a clean
// #F4F4F4 quiet-close card, so the previous screen's dark bottom-edge color
// must not bleed into or override the planned light surface.
func freeDetailPageHasCleanHeaderBand(page *model.EcommercePlanTask) bool {
	if page == nil {
		return false
	}
	if page.FreeDetailShot != nil && page.FreeDetailShot.Layout == "quiet-close" {
		return true
	}
	combined := page.Prompt + "\n" + page.Composition
	for _, marker := range []string{"纯白标题带", "纯白双行标题带", "顶部18%纯白", "顶部16%", "非对称双行标题带", "#FFFFFF", "#ffffff"} {
		if strings.Contains(combined, marker) {
			return true
		}
	}
	return false
}

// Reconstruct the window from durable receipts on every tick. Out-of-order
// completions free a slot without changing the display order or replaying tasks.
func (s *Service) freeDetailPipelineEdge(userID string, plan model.EcommercePlan, index int) (string, bool, error) {
	ids := make([]string, index)
	for i := range ids {
		ids[i] = plan.Images[i].TaskID
		if ids[i] == "" {
			return "", false, nil
		}
	}
	states, err := s.repo.EcommerceImageStates(userID, ids)
	if err != nil {
		return "", false, err
	}
	active := 0
	for i, id := range ids {
		switch states[id] {
		case model.TaskStatusFailed, model.TaskStatusCancelled:
			return "", false, BadAuthRequest(fmt.Sprintf("第 %d 段未成功，已暂停提交新图片，请重试失败图片后继续", i+1))
		case model.TaskStatusSucceeded:
		default:
			active++
		}
	}
	if active >= 2 {
		return "", false, nil
	}
	if states[ids[index-1]] == model.TaskStatusSucceeded {
		return s.freeDetailPreviousEdge(userID, plan, index)
	}
	// Both prompts already contain the same bottomJoin on opposite edges.
	return "", strings.TrimSpace(plan.Images[index-1].BottomJoin) != "", nil
}

// Instead of feeding an extreme 15:4 bottom-20% image strip (which can sever
// products and distort spatial priors in multi-reference image models), extract
// the actual bottom-edge pixel palette as an explicit text continuity directive.
func (s *Service) freeDetailPreviousEdge(userID string, plan model.EcommercePlan, index int) (string, bool, error) {
	previous := plan.Images[index-1]
	if previous.TaskID == "" {
		return "", false, nil
	}
	task, err := s.repo.TaskForUser(userID, previous.TaskID)
	if err != nil {
		return "", false, err
	}
	switch task.Status {
	case model.TaskStatusFailed, model.TaskStatusCancelled:
		return "", false, BadAuthRequest(fmt.Sprintf("第 %d 段未成功，已停止后续衔接生成，请重试失败图片后继续", index))
	case model.TaskStatusSucceeded:
	default:
		return "", false, nil
	}
	representations, err := s.repo.AssetRepresentationsForTask(task.ID)
	if err != nil {
		return "", false, err
	}
	source := ""
	for _, representation := range representations {
		if representation.Role == "output" && representation.ResourceID != "" {
			source = representation.ResourceID
			break
		}
	}
	if source == "" {
		source, _ = taskOutputResource(task.ResultJSON, task.Type)
	}
	if source == "" {
		return "", false, BadAuthRequest(fmt.Sprintf("第 %d 段缺少可读取的生成图片，未提交后续生成", index))
	}
	resource, err := s.repo.ResourceForUser(userID, source)
	if err != nil {
		return "", false, err
	}
	if resource.Kind != "image" || resource.Status != model.ResourceStatusReady {
		return "", false, BadAuthRequest("上一段衔接图片尚未就绪")
	}
	_, body, err := s.OpenResource(userID, source)
	if err != nil {
		return "", false, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, (32<<20)+1))
	if err != nil {
		return "", false, err
	}
	if len(data) > 32<<20 {
		return "", false, BadAuthRequest("上一段衔接图片超过处理上限")
	}
	src, _, err := decodeImageWithEXIF(data)
	if err != nil {
		return "", false, err
	}
	return sampleBottomEdgeContinuity(src), true, nil
}

// sampleBottomEdgeContinuity measures the background RGB hex colors across the
// left, center and right thirds of the bottom 4% strip of the previous screen,
// filtering out high-gradient foreground pixels so an edge-touching product
// silhouette does not poison the next screen's top background color.
func sampleBottomEdgeContinuity(src image.Image) string {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return ""
	}
	stripH := max(1, min(h, (h*4+99)/100))
	startY := b.Max.Y - stripH
	stepX := max(1, w/180)
	stepY := max(1, stripH/8)
	deltaRGB := func(x1, y1, x2, y2 int) int {
		r1, g1, b1, _ := src.At(x1, y1).RGBA()
		r2, g2, b2, _ := src.At(x2, y2).RGBA()
		dr := int(r1>>8) - int(r2>>8)
		dg := int(g1>>8) - int(g2>>8)
		db := int(b1>>8) - int(b2>>8)
		if dr < 0 {
			dr = -dr
		}
		if dg < 0 {
			dg = -dg
		}
		if db < 0 {
			db = -db
		}
		return max(dr, max(dg, db))
	}
	median := func(rs, gs, bs []uint8) (uint8, uint8, uint8) {
		if len(rs) == 0 {
			return 245, 245, 245
		}
		slices.Sort(rs)
		slices.Sort(gs)
		slices.Sort(bs)
		mid := len(rs) / 2
		return rs[mid], gs[mid], bs[mid]
	}
	sampleThird := func(x0, x1 int) (uint8, uint8, uint8, bool) {
		var smoothR, smoothG, smoothB []uint8
		var allR, allG, allB []uint8
		for y := startY; y < b.Max.Y; y += stepY {
			for x := x0; x < x1; x += stepX {
				r, g, bl, _ := src.At(x, y).RGBA()
				r8, g8, b8 := uint8(r>>8), uint8(g>>8), uint8(bl>>8)
				allR = append(allR, r8)
				allG = append(allG, g8)
				allB = append(allB, b8)
				nx := min(b.Max.X-1, x+stepX)
				ny := max(b.Min.Y, y-stepY)
				if deltaRGB(x, y, nx, y) <= 14 && deltaRGB(x, y, x, ny) <= 14 {
					smoothR = append(smoothR, r8)
					smoothG = append(smoothG, g8)
					smoothB = append(smoothB, b8)
				}
			}
		}
		if len(smoothR)*4 >= len(allR) && len(smoothR) > 0 {
			r, g, bl := median(smoothR, smoothG, smoothB)
			return r, g, bl, true
		}
		r, g, bl := median(allR, allG, allB)
		return r, g, bl, false
	}
	t1 := b.Min.X + w/3
	t2 := b.Min.X + (w*2)/3
	if t1 <= b.Min.X {
		t1 = b.Max.X
	}
	if t2 <= t1 {
		t2 = b.Max.X
	}
	lr, lg, lb, ls := sampleThird(b.Min.X, t1)
	cr, cg, cb, cs := sampleThird(t1, t2)
	rr, rg, rb, rs := sampleThird(t2, b.Max.X)
	if t1 == b.Max.X {
		cr, cg, cb, cs = lr, lg, lb, ls
		rr, rg, rb, rs = lr, lg, lb, ls
	} else if t2 == b.Max.X {
		rr, rg, rb, rs = cr, cg, cb, cs
	}
	// If the center third looks like a foreground object touching the bottom cut
	// while left & right thirds share a smooth background, use the left/right
	// background average for center continuity instead of cloning foreground dark patches.
	edgeDist := func(r1, g1, b1, r2, g2, b2 uint8) int {
		dr := int(r1) - int(r2)
		dg := int(g1) - int(g2)
		db := int(b1) - int(b2)
		if dr < 0 {
			dr = -dr
		}
		if dg < 0 {
			dg = -dg
		}
		if db < 0 {
			db = -db
		}
		return max(dr, max(dg, db))
	}
	if ls && rs && edgeDist(lr, lg, lb, rr, rg, rb) <= 28 {
		avgR, avgG, avgB := uint8((int(lr)+int(rr))/2), uint8((int(lg)+int(rg))/2), uint8((int(lb)+int(rb))/2)
		if !cs || edgeDist(cr, cg, cb, avgR, avgG, avgB) > 36 {
			cr, cg, cb = avgR, avgG, avgB
		}
	}
	luma := (float64(lr)+float64(cr)+float64(rr))*0.2126/3 +
		(float64(lg)+float64(cg)+float64(rg))*0.7152/3 +
		(float64(lb)+float64(cb)+float64(rb))*0.0722/3
	tone := "中等明度"
	if luma >= 195 {
		tone = "浅色高明度"
	} else if luma <= 75 {
		tone = "深色低明度"
	}
	return fmt.Sprintf("上一段最下沿衔接带实测色：左侧 #%02X%02X%02X、中部 #%02X%02X%02X、右侧 #%02X%02X%02X（%s）。仅在顶部极窄衔接带(4%%–6%%)顺接该底色保持干净过渡，绝不锁死本屏内部主视觉背景与布光！进入本屏主体后必须按策划大胆呈现高反差商业棚拍舞台、纯净标题带、白缝圆角多格微距卡或全新生活场景，拉开屏间视觉节奏反差；禁止把整屏雾化成上一段的米黄/木桌底色或出现硬截断异物拉丝。",
		lr, lg, lb, cr, cg, cb, rr, rg, rb, tone)
}
