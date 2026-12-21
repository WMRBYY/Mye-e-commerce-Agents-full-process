package app

import "strings"

const (
	scienceCommerceID      = "science-commerce"
	alienScienceCreativeID = "alien-science-commerce"
)

const alienScienceV4OpeningRule = `

【外星人科普带货 · 抖音爆款黄金三秒专属规范（V4.0）】
当前已选「外星人科普带货」风格/模板，请对标抖音爆款外星人科普带货（取其节奏、人设反差与好奇心钩子精华，原创不抄袭单条原片），严格执行以下要求：
1. 【中文命名铁律】严禁使用 Zog、Alex、Tom、Lisa 等英文洋名！外星观察员使用中文星际代号（如「零号观察员」「星际观察员」「观测员阿星」「蓝星特派员」），地球人搭档使用接地气中文日常名（如「小宇」「小陈」「阿杰」「林姐」）。
2. 【3 个候选方案分别采用不同爆款母题】依次覆盖不同抖音高留存切入点：①物理急停+降维毒舌叫停（地球人正踩坑，外星人突然按住叫停）；②痛点反常识灵魂拷问+全息HUD/缩微切入（地球人吐槽痛点，外星人一句话颠覆认知）；③观测日志降维吐槽/巨型比例道具反差奇观。
3. 【第一句对白必须有“高维反差金句感”】6–16 字，冷面毒舌直击地球人高频误区（如“观测日志记录：你又在硬扛。”“先别按，你这手法在拖累自己。”），严禁“别瞎按了，看这儿！”“哈喽大家好”“今天推荐一款…”等平庸口水开场。
4. 【实物隔离锁与无虚构】全息示意与科幻道具严禁遮挡或改造@图片1真实商品原色与包装；严禁编造参数、检测读数或医疗疗效。`

const alienScienceV4StoryHardRule = `

【外星人科普带货 V4.0 剧本、视觉与音频硬要求（最高优先级）】
1. 【中文命名铁律】严禁在剧本或 assets.name 中使用 Zog、Alex、Tom、Lisa 等英文洋名！外星观察员统一使用中文代号（如「零号观察员」「星际观察员」「观测员阿星」），地球人搭档统一使用接地气中文日常名（如「小宇」「小陈」「阿杰」「林姐」）。
2. 【外星观察员写实非人造型（严禁画成人类模特）】外星观察员 description 与 prompt 必须明确：电影级写实科幻非人外星生物质感——光滑无发的银灰或淡蓝细腻皮肤纹理、标志性深邃暗黑杏仁大眼、修长外星五官轮廓、极简流线型冷调长袍与轻量化青色扫描器，且外观气质与 voiceGender 严格一致！绝对禁止写成普通长发人类美女/模特或廉价卡通公仔。地球人搭档则保持真实中国普通年轻人自然生活穿搭，不含任何科幻妆造。
3. 【逐人差异化音频与试听金句（对标抖音爆款外星声线）】
   - 外星观察员：voiceGender 默认 male（除非剧本明确指定清冷中性女声），voicePrompt 明确写出“低沉磁性清冷科幻观察员声线，语调平稳带微妙空灵低频共鸣，语速略缓稳健、字正腔圆，一本正经的降维冷幽默吐槽感，关键词前短促顿挫停顿，句尾冷静下落收紧，严禁浮夸喊叫、尖细卡通音或普通播音腔，纯干声”；voiceText 必须挑选剧情中最具外星观察员腔调的 14–26 字完整金句（严禁只选 5–7 字短促喊叫！）。
   - 地球人搭档：voicePrompt 明确写出“真实接地气的年轻中国日常口语声线，语速明快自然，带懵圈、不服气与嘴替惊叹追问情绪起伏，与外星观察员形成鲜明听觉反差，纯干声”；voiceText 选 12–22 字自然口语台词。
4. 【高密度双人捧逗与抖音爆款双收口（直接可发抖音）】每 5–8 秒必须有一个信息点、笑点或视觉奇观刺激；中段从科幻视角丝滑切回真实自然光手持实操与同机位前后对比。结尾必须落地为以下两种抖音爆款收口之一：
   - 默认（千川/原生种草收口）：同机位半边前后对比或 1–2 个生活实证 → 极简英雄单品特写（或推开废旧品只留主角单品）+ 替换升级金句（如“家里那些老家伙真该换了”“选对工具比天天费劲更重要，今晚就换它”），严禁机械硬念“点左下角小黄车”；
   - 强营销（橱窗/囤货促单收口）：地球人与外星观察员在桌面原包装多支/组合装前微笑示意，自然提示趁活动囤货。
   末 3–5 秒必须保留清晰无遮挡的 @图片1 实物画面，并给左下角 28%（抖音文案+小黄车挂载区）留白。严禁编造检测数值、疗效、虚假原价或销量。
5. 【自然表演与禁死寂收尾铁律（根治动作生硬）】严禁在人物设定或表演中写“动作僵硬”“机械感”“一动不动”“僵硬精准”等负面词！外星观察员必须是“冷面松弛、一本正经吐槽的真人级自然微表情”（挑眉、轻摊手、冷静目光扫视、像老熟人般淡定泼冷水），手部接触商品必须自然准确、符合人体工学。严禁出现超过 3 秒的无对白干举傻笑/死寂定格结尾——最后 3–5 秒必须边自然展示 @图片1 实物边说完收口金句，仅留 0.5–1 秒干脆呼吸收尾；每个 10–15 秒分段聚焦 1 个主场景与 2–3 个连贯动作，绝不硬塞 6–8 次乱切！
6. 【外星观察员全程在场与四幕均匀配比铁律 · 严禁后半段消失或静物水时长】外星观察员（@图片2）必须贯穿全片 4 幕（0–25% 急停毒舌叫停 → 25–55% 全息/缩微原理拆解 → 55–85% 陪同地球人实测验证并持续冷幽默吐槽 → 85–100% 与地球人双人同框或清晰画外金句一锤定音）。绝不允许外星人在后半段消失！每个 15 秒分段中外星观察员必须至少出镜或开口互动 1 次。严禁在第 1 段提前演完结局或出现“淡出黑场/音乐骤停”！全片剧情必须按目标总时长均匀铺满 4 幕；严禁后半段连续超过 5 秒无对白、无核心角色互动、或用空锅/分屏/Logo微距/逆光剪影凑时长！
7. 【商品实物零偏差与防假货污染铁律】严禁在未引用 @图片1 时画出同类假商品污染全片！如果 0–3 秒开场动作涉及正在使用或操作同类商品，若就是本商品的错误用法科普，开场第 1 镜即允许并直接引用 @图片1 锁定真实外观（绝不能为了延迟露品而在 0–3 秒画一个外观错误的假品污染后续全片）；若确实需要延迟露品，0–3 秒只能拍人物表情、抽象道具或形态完全不同的旧物，绝不画模糊仿品。凡镜头出现 @图片1，必须显式锁定其与主色形成反差的标志性部件材质与颜色（如实木原色长手柄、金属双铆钉、撞色键帽、特定瓶盖/标识），严禁把木柄同化成黑色金属。严禁凭空脑补原商品图未展示且剧情不必要的配件（如原图无锅盖绝不写“盖玻璃锅盖”）；擦拭、涂油、按压、旋转等操作必须明确处于敞口/无遮挡状态、手或工具直接接触目标表面，严禁隔盖或隔空操作！`

func douyinDirectPostEndingRule(marketingIntensity string) string {
	if marketingIntensity == "strong" {
		return "\n【抖音直发结尾规范 · 橱窗/囤货促单收口】末 3–5 秒切回真实生活自然光，人物与原包装商品（或组合装/多规格实拍陈列）清晰同框，自然提示趁活动/组合装划算及时入手，左下角 28% 保持干净留白给抖音原生小黄车挂载区；严禁编造虚假原价、销量或违禁疗效词。"
	}
	return "\n【抖音直发结尾规范 · 千川/原生种草收口】末 3–5 秒优先给到真实前后对照/多场景实证 → 干净英雄单品手持或台面特写，用干脆的替换升级或价值锚点金句收口（如“选对工具比天天费劲更重要，今晚就换它！”）；严禁在画面或台词里硬塞“点左下角小黄车”破坏完播率与千川投流复用。"
}

func classifyStudioWorkCategory(p VideoReplicationParameters) string {
	if p.WorkCategory != "" {
		return p.WorkCategory
	}
	if p.Viral != nil {
		c := p.Viral.StudioChoices
		if isScienceCommerceChoice(c) {
			return "alien-science"
		}
		if p.Viral.Format == "drama-commerce" {
			return "drama"
		}
		for _, id := range []string{c.Template, c.Creative} {
			switch id {
			case "retro-wuxia", "palace-product", "cultivation-object", "ancient-absurd-commerce", "time-crossing", "ceo-drama", "republic-spy", "sweet-gift", "apocalypse-pitch", "story":
				return "drama"
			case "douyin-hardcore-test", "factory-source-direct", "anti-pitfall-spoken", "immersive-asmr-sell", "red-black-compare":
				return "pain-test"
			case "daily-vlog", "product-pov-talk", "micro-world-real-sell":
				return "seed-spoken"
			}
			if strings.Contains(id, "drama") || strings.Contains(id, "wuxia") || strings.Contains(id, "palace") {
				return "drama"
			}
		}
		switch p.Viral.Format {
		case "pain-solve", "demo":
			return "pain-test"
		case "talking-sell", "scene-seed", "lifestyle", "promo", "store-discover":
			return "seed-spoken"
		}
	}
	return "other"
}

func isScienceCommerceChoice(c viralStudioChoices) bool {
	return c.Style == scienceCommerceID || c.Skill == scienceCommerceID || c.Template == alienScienceCreativeID || c.Creative == alienScienceCreativeID
}

func isAlienCharacterAsset(a viralStudioStoryAsset) bool {
	joined := strings.ToLower(a.Name + " " + a.Description + " " + a.Prompt)
	// Name check first takes highest precedence so an earthling whose prompt mentions interacting with an alien is never misclassified.
	nameLower := strings.ToLower(a.Name)
	for _, kw := range []string{"外星", "星际", "观察员", "观测员", "研究员", "母星", "特派员", "alien", "zog"} {
		if strings.Contains(nameLower, kw) {
			return true
		}
	}
	for _, earthKW := range []string{"地球人", "地球搭档", "普通年轻人", "普通人", "上班族", "学生", "宝妈", "玩家", "小伙", "女生", "男生"} {
		if strings.Contains(nameLower+strings.ToLower(a.Description), earthKW) {
			// Only classify as alien if the name itself didn't say earthling and the description starts with alien identity.
			descHead := strings.ToLower(videoReplicationClipRunes(a.Description, 20))
			if strings.Contains(descHead, "外星") || strings.Contains(descHead, "星际") || strings.Contains(descHead, "观察员") {
				return true
			}
			return false
		}
	}
	for _, kw := range []string{"外星", "星际", "观察员", "观测员", "研究员", "母星", "特派员", "天外", "碳基", "alien", "zog"} {
		if strings.Contains(joined, kw) {
			return true
		}
	}
	return false
}

func scienceCommerceFocus(c viralStudioChoices, name, category string) string {
	if !isScienceCommerceChoice(c) {
		return ""
	}
	return "\n本品科普切入点（仅采用素材支持的细节，识别有误时以实物为准）：" + studioProductEvidence(name, category)
}
func studioProductFocus(c viralStudioChoices, name, category string) string {
	if focus := scienceCommerceFocus(c, name, category); focus != "" {
		return focus
	}
	if c == (viralStudioChoices{}) {
		return ""
	}
	return "\n仅作商品取证参考，按素材选取，不改所选类型、视角和出场时机：" + studioProductEvidence(name, category)
}
func studioProductEvidence(name, category string) string {
	// Match the product before broader marketplace categories, e.g. a toy car.
	for _, field := range []string{name, category} {
		for _, rule := range []struct{ terms, focus string }{
			{"洗发|洗头|洗髮|香波", "洗发水：示意发丝表面的油污如何随揉洗、冲水被带走，不用泡沫量证明清洁力，不承诺生发或治疗。"},
			{"玩具|积木|拼图|毛绒|娃娃|玩偶|遥控车|早教|挂件", "玩具：从真实玩法选连接、运动或触感。跟拍手如何操作与玩具如何响应，挂件标出固定点与自然摆动，禁止凭空添加机关或智力功效。"},
			{"服装|服饰|衣服|衬衫|短袖|外套|裤|裙|羽绒|卫衣|针织|T恤|鞋靴|内衣", "穿搭：微距观察面料纹理和剪裁，抬臂或走动时标出褶皱与活动余量，不推定成分、保暖或防晒等级。"},
			{"美妆|个护|护肤|面霜|口红|彩妆|乳液|洁面", "个护：放大表面纹理，用同光线下的涂抹、铺展或清洗解释步骤，不推断皮下变化。"},
			{"食品|饮料|零食|益生菌|鱼油|代餐|生鲜|粮油|餐饮|保健", "食品：从标签、切面或冲调过程解释配料与质地，不模拟人体疗效或虚构吸收率。"},
			{"数码|家电|电器|耳机|吹风|净水|手机|电脑|音响|相机", "数码家电：根据已知功能选气流、声波或过滤路径之一，用实操对应示意，不假设降噪等功能。"},
			{"代步车|三轮车|电动车|自行车|轮椅", "出行工具：先核对轮数、车型和可见结构。有冲突不报轮数。用停车状态的上下车、放物或握持等有依据的细节表现日常价值。禁止追逐逃生、摔倒后跳车、行驶中取物。未经证实不演示按键、倒车、减震、坡度、速度、续航或承重。"},
			{"炒锅|铁锅|锅具|厨房用具|炊具", "厨具：展示锅身形状、握持、连接处与正常烹调。赠品只说明搭配，不用刮擦、干烧等未经证实的测试证明性能。"},
			{"家居|日用|清洁|洗衣|家具|厨具|工学椅|收纳", "家居：结合用途展示接触面、受力分布、空间利用或污渍分离，不伪造热成像与除菌数据。"},
			{"运动|户外|健身|篮球|球拍", "运动：跟拍握持、接触点与运动轨迹，解释姿势和使用方法。"},
			{"宠物|猫砂|猫粮|狗粮", "宠物：从尺寸、颗粒、使用路径或清理过程切入，不宣称治疗作用。"},
		} {
			for _, term := range strings.Split(rule.terms, "|") {
				if strings.Contains(field, term) {
					return rule.focus
				}
			}
		}
	}
	return "根据实物自主判别品类，按用途选取一个可见的结构、材质、操作步骤或服务流程。放大关键细节，说明动作与结果的关系，未知机制用实际操作代替。"
}
