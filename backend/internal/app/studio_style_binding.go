package app

import "strings"

const studioRenderPrefix = "【创作方向】"

type studioStyleBinding struct {
	Visual, Character, Scene, Voice, Sound, Hook, HookCategory string
	Science                                                    bool
	AlienCharacter, EarthCharacter, AlienVoice, EarthVoice     string
}

func (s *Service) studioStyle(p VideoReplicationParameters) studioStyleBinding {
	if !viralStudioFlow(p) || p.Viral.StudioChoices == (viralStudioChoices{}) {
		return studioStyleBinding{}
	}
	catalog, err := s.StudioCatalog()
	if err != nil {
		return studioStyleBinding{}
	}
	return catalog.binding(p)
}

// The gallery supplies each event. Category cues describe how to film it.
var studioGenreCues = map[string][2]string{
	"剧情广告":   {"用动作和反应反打交代因果", "按冲突轻重留停顿"},
	"抖音爆款":   {"用近景变化推进并回扣开头", "关键变化落节拍"},
	"跨境电商":   {"按目标市场实景展示操作", "按目标地区自然断句"},
	"达人口播":   {"视线对镜，手部实操接特写", "如当面分享，短句停连"},
	"开箱体验":   {"按实际顺序跟拍取出与试用", "保留开合触碰原声"},
	"品牌TVC":  {"以轮廓光和标志构图收束", "主题音型随亮相回归"},
	"AI炫酷视觉": {"特效跟随实物轨迹，回到实拍", "转场音效跟随运动"},
	"质感大片":   {"掠射光慢移呈现表面细节", "低动态环境底声"},
	"穿搭试用":   {"全身步态接面料细节", "步点和衣料摩擦同步"},
	"生活种草":   {"跟随日常动线捕捉使用前后", "生活环境声自然衔接"},
	"社媒创意":   {"用构图呼应串联视觉变化", "按动作切点换节奏"},
	"口播种草":   {"实操特写对应具体体验", "如朋友交谈，重读体验词"},
	"效果实证":   {"同条件同机位记录操作和结果", "保留操作原声，语气克制"},
}
var studioArtSound = map[string]string{"自然生活": "轻声自然，保留空间底声", "东方美学": "留白停顿，疏落器乐", "高级质感": "克制收声，突出材质拟音", "年轻潮流": "明快咬字，切分节拍", "科技未来": "精准断句，简洁电子音色", "科普带货": "分步讲清，扫描提示音轻短"}

// Convert planning-only skills to a visible result without requesting a report in frame.
var studioSkillRender = map[string]string{
	"localize": "按目标地区生活场景调整细节", "batch": "只拍入选变体，保持同一卖点", "trends": "只借鉴已选热点的表现手法", "growth": "聚焦一个购买顾虑和对应证据", "hook-lab": "沿用入选开场及其后续兑现", "schedule-plan": "对应已选发布时段的使用场景",
	"edit-plan": "按修订点衔接前后动作", "remix-plan": "保留参考节奏，换成实物演示", "storyboard": "按分镜顺序接续动作", "product-card": "突出实物轮廓与比例", "layout-pack": "沿用主次关系与留白", "shot-list": "补足关键操作细节", "sales-script": "用实操回应购买疑问", "local-voice": "保留规格，用当地自然表达", "listing": "用商品近景对应已知规格", "ugc-brief": "以创作者视角还原真实体验", "ab": "只表现入选变量，其他条件一致", "retarget": "围绕已选顾虑补充证据", "campaign": "聚焦本阶段的核心信息", "comment": "仅回应有依据的使用疑问", "competitors": "仅按已核实的同条件差别呈现",
}

func studioPick(entries []StudioEntry, id string) StudioEntry {
	for _, e := range entries {
		if id != "" && e.ID == id && !e.Disabled {
			return e
		}
	}
	return StudioEntry{}
}

func (cat *StudioCatalog) binding(p VideoReplicationParameters) studioStyleBinding {
	c := p.Viral.StudioChoices
	var b studioStyleBinding
	var assetLooks, sounds, voices []string
	var crossing, wuxia bool
	science := isScienceCommerceChoice(c)
	for i, id := range []string{c.Template, c.Creative} {
		if i == 1 && id == c.Template {
			continue
		}
		e := studioPick(cat.Creatives, id)
		if e.ID == "" {
			continue
		}
		action := strings.TrimSuffix(strings.TrimPrefix(e.Guidance, "用「"+e.Label+"」组织广告内容。"), "从用户提供的卖点与素材中取证，保持商品外观、规格和演示结果一致。")
		cue := studioGenreCues[e.Category]
		switch id {
		case "time-crossing":
			crossing = true
			action = "两时代用同一只手、同方向同位置匹配接切，商品形色结构不变。"
			cue = [2]string{"两侧陈设明确区分", "同一动作声桥接两时代"}
		case "retro-wuxia":
			wuxia = true
			action = "商品实操推动江湖冲突。"
			cue = [2]string{"香港复古棚拍，朱红青绿、硬光勾边、胶片颗粒，定格亮相与急推反打", "原创锣鼓随亮相落拍，衣袂拟音同步"}
		case "ancient-absurd-commerce":
			action = "古街小贩叫卖，路人反应传开，权贵荒唐交换，小贩回到真实卖点。"
			cue = [2]string{"古装市井群像，反应递进", "一本正经，骤停留笑点"}
		case "douyin-hardcore-test":
			action = "0-3秒同框展示普通翻车状态或严苛测试起点，同机位不切镜完成真实性能实测，结尾3-5秒手持定格。"
			cue = [2]string{"清晰实测台面，前后/左右直观对比", "短促挑战口播，保留真实物理测试原声"}
		case "factory-source-direct":
			action = "源头车间或仓库手持直拍，先拆常见避坑痛点再近景核验材质工艺，结尾提示核对规格发货。"
			cue = [2]string{"真实车间货架与工业顶灯，拒绝浮夸棚拍", "接地气老板/质检员直白短句"}
		case "product-pov-talk":
			action = "商品拟人第一视角委屈吐槽错误用法，幽默反转展示正确操作，回到真实手持定格。"
			cue = [2]string{"拟人情绪仅限配音与旁侧气泡，实物外形印字不变", "反差逗趣拌嘴语气，卡点停顿"}
		case "immersive-asmr-sell":
			action = "极近微距开封、扣合、按压三个连续解压触感镜头，最后清晰全貌定格。"
			cue = [2]string{"低环境底噪微距实拍，动作舒缓利落", "高保真原生材质触发音，口播轻短克制"}
		case "anti-pitfall-spoken":
			action = "直视镜头先反向劝退破除防备，每条标准立刻近景核验实物，结尾交代适合与不适合人群。"
			cue = [2]string{"原生生活近景直拍，视线真诚对镜", "朋友交谈式重读避坑关键细节"}
		case "micro-world-real-sell":
			action = "微缩角色/奇观布景与按真实比例屹立的商品形成强尺度反差，转场切回正常比例手部实操与3-5秒实拍定格。"
			cue = [2]string{"微缩场景精致但仅作环境层，实物保持原比例实拍", "奇观转场轻盈，切回实拍后音色干净"}
		}
		b.Visual += e.Label + "：" + action + cue[0] + "。"
		assetLooks = append(assetLooks, e.Label)
		sounds = append(sounds, cue[1])
		voices = append(voices, e.Label)
	}
	if c.Template != "" && c.Creative != "" && c.Creative != c.Template {
		b.Visual += "【主模板优先】以主模板为核心世界观，叠加创意仅作中段表现手法，不得覆盖主模板时代与品类。"
	}
	if e := studioPick(cat.Styles, c.Style); e.ID != "" {
		look := e.Label + "：" + e.Guidance
		b.Visual += look
		if e.ID == scienceCommerceID {
			// Avoid leaking alien-observer skin/robe descriptions into the earthling partner's asset prompt.
			assetLooks = append(assetLooks, e.Label)
		} else {
			assetLooks = append(assetLooks, look)
		}
		sounds = append(sounds, studioArtSound[e.Category])
		voices = append(voices, e.Label)
	}
	if e := studioPick(cat.Skills, c.Skill); e.ID != "" {
		if e.Mode == "video" {
			b.Visual += "技能" + e.Label + "：" + e.Seed
		} else {
			b.Visual += e.Label + "：" + studioSkillRender[e.ID] + "，不展示工作清单。"
		}
	}
	if e := studioPick(cat.Hooks, c.Hook); e.ID != "" {
		b.HookCategory = e.Category
		b.Hook = "仅开场前三秒·" + e.Label + "：" + e.Guidance
		if !p.GenerateAudio || p.Viral.DisplayOnly {
			b.Hook += "口播改用动作和反应表达。"
		}
		if !p.GenerateAudio {
			b.Hook += "音效改用可见节拍，全程静音。"
		}
	}
	if b.Visual != "" {
		b.Visual += "仅执行本段事件，按真实商品和指定时长、出场点调整示例。"
		if !p.GenerateAudio {
			b.Visual += "全程静音，声音要求改为动作。"
		} else if p.Viral.DisplayOnly {
			b.Visual += "无口播对白。"
		}
	}
	if len(assetLooks) == 0 {
		return b
	}
	assetTheme := strings.Join(assetLooks, "；")
	b.Character = "服化道适配" + assetTheme + "。保留角色身份与面貌。"
	b.Scene = "空间陈设与布光适配" + assetTheme + "。"
	b.Voice = "按" + strings.Join(voices, "、") + "的节奏表演，遵守指定语言，只录清晰干声。"
	if wuxia {
		b.Character += "邵氏武侠片按身份设计束发、交领衣袍、腰带布靴。"
		b.Scene += "邵氏武侠片摄影棚，木构格窗分层。"
		b.Voice = "复古香港武侠片配音，重音有力，短停收腔。" + b.Voice
	}
	if science {
		b.Science = true
		b.AlienCharacter = "服化道适配" + assetTheme + "。电影级写实科幻非人外星观察员造型：光滑无发银灰或淡蓝细腻外星皮肤纹理、标志性深邃暗黑大眼、修长外星五官轮廓、极简冷调流线长袍与轻量化青色扫描器，与真实环境光自然融合（严禁画成普通长发人类模特或廉价卡通）。保留角色身份与面貌。"
		b.EarthCharacter = "服化道适配" + assetTheme + "。真实中国普通地球人日常自然生活穿搭与写实五官比例，面貌跨镜固定，不含任何科幻妆造或外星特征。"
		b.AlienVoice = "按" + strings.Join(voices, "、") + "的节奏表演，遵守指定语言，只录清晰干声。低沉磁性清冷科幻观察员声线，语调平稳带微妙空灵低频共鸣，语速略缓稳健、字正腔圆，一本正经的降维冷幽默吐槽感，关键停顿精准克制，句尾冷静下落收紧，严禁浮夸喊叫、尖细卡通音或普通播音腔。"
		b.EarthVoice = "按" + strings.Join(voices, "、") + "的节奏表演，遵守指定语言，只录清晰干声。真实接地气的年轻中国日常口语声线，语速明快自然，带懵圈、好奇惊叹与嘴替反问情绪起伏，与外星观察员形成鲜明反差。"
		b.Character += "外星观察员采用光滑无发银灰或淡蓝写实科幻妆造与极简冷调长袍（拒绝普通长发人类模特与廉价卡通）；地球人搭档自然生活穿搭，双人面貌跨镜固定。"
		b.Scene += "真实地球日常空间自然承接青色全息HUD、缩微微观或巨型比例具象道具，商品演示段回到真实自然光实拍。"
		b.Visual += "【外星科普实物绝对隔离锁】青色全息投影、扫描光束与科幻道具必须独立悬浮于商品旁侧，严禁遮挡、穿透或把@图片1真实商品改造成发光科幻塑料，商品原色、比例与包装印字100%锁定；末尾预留3-5秒清晰手持实物定格。"
		b.Voice += "外星观察员低沉磁性清冷、一本正经冷幽默吐槽；地球人鲜活接地气自然惊叹反问，声线形成强烈反差，只录清晰干声。"
	} else if studioNeedsProductFidelityLock(c) {
		b.Visual += "【真实商品材质与原色隔离锁】风格化、微缩、纸雕、皮影、动画、毛毡或特效视觉仅限环境、配角与转场层，严禁将@图片1真实商品卡通化、毛毡化、塑料化或改动原色、几何结构与包装印字；演示与收尾段回到清晰真实商品实拍。"
	}
	if crossing {
		scope := "按当前所属时代独立设计，禁止混搭，古装与古建只用于古代。"
		b.Character += scope
		b.Scene += scope
		b.Visual += scope
		b.Voice += "分时代处理语气，同一人保持声线。"
	}
	if p.Ratio == "9:16" || strings.TrimSpace(p.Ratio) == "" {
		b.Visual += "【抖音9:16安全区】核心人物面部、演示动作与@图片1实物严格置于画面中部60%安全区，左下角28%（抖音文案与小黄车挂载区）及右侧18%（互动按钮列）严禁放置商品Logo或关键文字，禁止生成角落水印。"
	}
	if p.GenerateAudio {
		if science {
			b.Sound = "开场急停接极轻短促科幻扫描提示音，全息展开配干净低频微提示音，全程清晰人声对白绝对优先，外星冷冽低沉与地球人鲜活口语形成强烈听觉反差。"
		} else {
			b.Sound = strings.Join(sounds, "，") + "，对白优先。"
		}
	}
	if !p.GenerateAudio || p.Viral.DisplayOnly {
		b.Voice = ""
		b.AlienVoice = ""
		b.EarthVoice = ""
	}
	return b
}

func studioNeedsProductFidelityLock(c viralStudioChoices) bool {
	switch c.Style {
	case "eastern-5", "eastern-6", "eastern-9", "youth-9", "youth-13", "felt-miniature-hybrid":
		return true
	}
	for _, id := range []string{c.Template, c.Creative} {
		switch id {
		case "mini-world", "micro-world-real-sell", "scale-world", "transparent", "fruit-mini", "painting-awakes", "artifact-awakes":
			return true
		}
		if strings.HasPrefix(id, "dy-vfx-") {
			return true
		}
	}
	return false
}

func (b studioStyleBinding) applyScript(script *ViralScript) {
	if b.Visual != "" {
		script.SceneLighting = append([]string{studioRenderPrefix + b.Visual + b.Sound}, script.SceneLighting...)
	}
	if b.Hook != "" && len(script.Shots) > 0 {
		for i := range script.Shots {
			if i > 0 && !(script.Shots[i].Start < 3.0 && script.Shots[0].End < 2.5) {
				break
			}
			switch b.HookCategory {
			case "抓耳音效":
				if script.Shots[i].Sound != "" {
					script.Shots[i].Sound = b.Hook + " " + script.Shots[i].Sound
				} else {
					script.Shots[i].Sound = b.Hook
				}
			case "口播留人", "爆款脚本":
				if script.Shots[i].Performance != "" {
					script.Shots[i].Performance = b.Hook + " " + script.Shots[i].Performance
				} else {
					script.Shots[i].Performance = b.Hook
				}
			default:
				script.Shots[i].Camera = b.Hook + " " + script.Shots[i].Camera
			}
		}
	}
}
func (b studioStyleBinding) direction() string {
	if b.Visual == "" && b.Hook == "" {
		return ""
	}
	return "\n【开场与全片视听要求】" + b.Hook + b.Visual + b.Character + b.Scene + b.Voice + b.Sound + "按具体人物和场地分别落实到描述、图像提示和表演指导。声线样本只含干声。"
}
func (b studioStyleBinding) bind(assets []viralStudioStoryAsset) {
	if b.Visual == "" && b.Hook == "" {
		return
	}
	for i := range assets {
		a := &assets[i]
		look := b.Character
		voiceRule := b.Voice
		if a.Kind == "scene" {
			look = b.Scene
		} else if b.Science && a.Kind == "character" {
			if isAlienCharacterAsset(*a) {
				if b.AlienCharacter != "" {
					look = b.AlienCharacter
				}
				if b.AlienVoice != "" {
					voiceRule = b.AlienVoice
				}
			} else {
				if b.EarthCharacter != "" {
					look = b.EarthCharacter
				}
				if b.EarthVoice != "" {
					voiceRule = b.EarthVoice
				}
			}
		}
		if !a.VoiceOnly && look != "" {
			if !strings.Contains(a.Description, look) {
				base := strings.TrimRight(strings.TrimSpace(videoReplicationClipRunes(a.Description, max(1, 499-len([]rune(look))))), "。；; ")
				if base == "" {
					a.Description = look
				} else {
					a.Description = base + "。" + look
				}
			}
			if !strings.Contains(a.Prompt, look) {
				a.Prompt = look + videoReplicationClipRunes(a.Prompt, max(1, 2000-len([]rune(look))))
			}
		}
		if a.Kind == "character" && a.VoiceText != "" && voiceRule != "" && !strings.Contains(a.VoicePrompt, voiceRule) {
			a.VoicePrompt = voiceRule + videoReplicationClipRunes(a.VoicePrompt, max(1, 400-len([]rune(voiceRule))))
		}
	}
}
