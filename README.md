<div align="center">

# Mye E-Commerce Agent (V11.2)

**从找爆款、爆款视频 1:1 换品复刻、整套商业详情页到 9 平台营销分发，一套工作台打通电商内容全流程。**

简体中文 | [English](README.en.md)

[![Version](https://img.shields.io/badge/Version-V11.2-7C6CFF?style=flat-square)](CHANGELOG.md)
[![License: MIT](https://img.shields.io/badge/License-MIT-10B981?style=flat-square)](LICENSE)
[![Docker Ready](https://img.shields.io/badge/Docker-Compose%20Ready-2496ED?style=flat-square)](#本地部署)
[![Online Demo](https://img.shields.io/badge/Online%20Cloud-meiyeai.cn-0EA5E9?style=flat-square)](https://meiyeai.cn/)

[在线免部署体验](https://meiyeai.cn/) · [核心差异](#为什么选择-mye) · [功能实拍](#功能实拍) · [本地部署](#本地部署) · [更新日志](CHANGELOG.md)

<br/>

![Mye E-Commerce Agent V11.2 核心流程演示](docs/screenshots/demo-hero.gif)

</div>

> [!TIP]
> **不想折腾服务器、PostgreSQL、FFmpeg 和十几个大模型 API？**
> 直接打开官方在线工作台 **[meiyeai.cn](https://meiyeai.cn/)** 即可网页开箱即用。
> 需要 **企业私有化托管部署 / 专属行业工作流定制 / 培训机构 OEM 贴牌合作**，请通过 [邮箱](mailto:449282092@qq.com) 或底部微信二维码联系维护者。

---

## 为什么选择 Mye

市面上大多是“单点文生图 / 文生视频工具”，出完素材还要自己找对标、修商品变形、加合规字幕、切多个后台发布。Mye 面向真实电商卖家、跨境运营和代运营团队，把**生产 → 合规包装 → 多平台分发**做成了一条工业化闭环：

| 核心差异 | 解决的真实痛点 | Mye V11.2 能力 |
| :--- | :--- | :--- |
| **1. 爆款视频 1:1 换品复刻** | 纯文生视频商品易变形、包装文字乱码、手部穿帮 | 全品类空间方位与物理一致性约束；3:1 三视图/长详情图**无损补白适配**；区分实物与彩盒包装；配对抽帧复核与原片/成片并排对比导出 |
| **2. 商业级详情页 + 120 种工作流** | 换个 SKU 就得重做整套图，通用画布上手门槛高 | 电商联网调研多平台竞品卖点，一键规划整页与单屏重绘，导出 ZIP/1600px JPEG 长图；**120 种现成商品/服饰画布工作流**，换左侧一张图整套出图 |
| **3. 33 项带货剧本 + 抖音直发包装** | 生成完还要剪辑、配字幕、找 BGM、担心 AI 合规限流 | 内置黄金前 3 秒、科普带货、痛点实测、短剧带货等 33 项技能包与 16 类导演方法；**一键自动字幕、花字、BGM 与 AI 合规声明条** |
| **4. 9 平台营销发布工作台** | 内容散落在各后台，国内外多账号排期效率低 | 新增 `/marketing` 工作台与配套浏览器扩展，覆盖 **抖音 / 小红书 / 快手 / 视频号 / B站 / TikTok / YouTube / Instagram / X**，支持文案适配、封面制作、发布日历与设备配对 |

---

## 功能实拍

### 工作台与生图

**图 1 · 电商首页** — 从参考图或一段描述出发，切换图片和视频，直接进入灵犀中枢、深度复刻或常用图像工具。

![图 1　电商工作台首页](docs/screenshots/01-workspace.png)

| 图 2 · 生图工具 | 图 3 · 生成记录 |
| --- | --- |
| ![图 2　对话生图和换装等工具面板](docs/screenshots/02-image-tools.png) | ![图 3　按日期和功能归档的生成记录](docs/screenshots/03-generation-history.png) |
| 对话生图、模特三视图、精细化换装、换背景和印花提取集中在同一个入口。 | 按功能、日期和布局回看产出，选中已有结果可以继续编辑。 |

**图 4 · 图像对照台** — 放大查看细节，对照原图和结果，继续裁剪、放大、重绘或下载。

![图 4　图像对照台和素材列表](docs/screenshots/04-image-comparison.png)

### 页面设计与视频制作

**图 5 · 商品主图与详情图** — 支持主图、详情图和自动套餐。按平台、屏数、画幅和语言规划整页，也可以单独修改其中一屏。

**[V11.2 详情页升级](CHANGELOG.md)** · 开启「电商联网」后可多选平台，参考同类商品的卖点与分屏结构。生成和改图时优先保留原商品的比例、包装与文字。支持买家分享拼图、跨屏背景过渡，以及 ZIP 和 JPEG 长图导出。

![图 5　商品详情图工作台](docs/screenshots/05-product-detail.png)

| 图 6 · 商品视频复刻 | 图 7 · 电商剧本创作 |
| --- | --- |
| ![图 6　视频复刻与精准商品工作区](docs/screenshots/06-video-replication.png) | ![图 7　电商剧本与分段视频工作区](docs/screenshots/07-script-studio.png) |
| 以参考视频为起点，选择精准商品、精准人物或组合替换，配置画幅、分辨率和音频处理。 | 按短剧带货、口播、促销等用途制作脚本，组织商品图、模特图和音视频参考，并管理各段产出。 |

**图 8 · 电商作品库** — 将图片和视频集中在一处，按功能筛选、收藏、下载或批量管理。

![图 8　电商作品库](docs/screenshots/08-works.png)

### 电商画布与 120 种图片工作流

在 **120 种图片工作流** 中挑选构图，查看制作链路，再复制为自己的画布。以护肤品为例，同一张商品图可以连接到白底主图和同风格细节图，两个节点的提示词都能单独调整。

![电商画布中的商品与服饰图片工作流](docs/screenshots/11-workflows.png)

<details>
<summary>展开查看复制后的护肤品画布</summary>

![一个商品输入连接白底主图和同风格细节图两个节点](docs/screenshots/11-canvas.png)

左侧放入商品图，右侧分别设置构图和细节要求。复制项目会保留节点与连线，示例图不会作为你的生成结果。
</details>

### 营销 Agent 创意工作台（V11.2 新增）

**图 9 · 营销 Agent 工作台** — 输入商品与卖点即可自动补全广告创意、剧情反转、生活短剧、痛点解决演示与跨境商品演示；配套 `/marketing` 多平台发布工作台与浏览器扩展（`meiye-marketing-assistant.zip`）。

![图 9　营销 Agent 创意工作台](docs/screenshots/12-marketing-workbench.png)

图片展示的是已有作品的工作界面。新部署实例从空作品库开始，页面状态随模型与素材配置变化。

---

## 本地部署

安装 Git、Docker 和 Docker Compose 后执行：

```sh
git clone https://github.com/WMRBYY/Mye-e-commerce-Agents-full-process.git
cd Mye-e-commerce-Agents-full-process
docker compose up -d --build
```

1. 打开 [本地注册页](http://localhost:3000/register) 创建首个管理员。登录后从 `/shop` 进入电商首页，顶部的「生图 / 视频」是电商工作台内的功能切换。
2. 在 [渠道与模型](http://localhost:3000/admin/channels) 添加自己的服务地址和密钥，按需启用文本、图片和视频模型。
3. 在 [电商 Agent 配置](http://localhost:3000/admin/ecommerce/agent) 与 [电商视频 Agent](http://localhost:3000/admin/video-agent/overview) 选择各阶段的模型，随后打开 [电商工作台](http://localhost:3000/shop)。
4. 需要调整功能范围时，可以在 [电商功能管理](http://localhost:3000/admin/ecommerce/features) 和 [功能开放](http://localhost:3000/admin/settings/features) 保存本实例的设置。

可选的「电商联网」使用火山引擎 Web 搜索。在项目根目录的本地 `.env` 中填写自己的 `VOLC_WEB_SEARCH_API_KEY`，执行 `docker compose up -d backend` 让配置生效。留空时可继续使用本地商品资料策划详情页。

榜单采集需在服务端配置 `SANDBASE_API_KEY`，再到「电商 Agent → 爆款视频采集」设置采集计划。联网搜索可选配 `BRAVE_SEARCH_API_KEY`。第三方服务可能收费，请勿提交本地 `.env`。

首次启动使用独立 SQLite 数据卷。可按需要接入 PostgreSQL、Redis、对象存储与支付插件。模型服务、素材许可和商户资料由部署者自行配置。配置项见 [环境变量示例](.env.example)。

<details>
<summary>查看全新自部署实例的实拍</summary>

![自部署电商首页实拍，早期版本界面](docs/screenshots/self-hosted-workspace.png)

</details>

<details>
<summary>常用入口与源码目录</summary>

| 入口或目录 | 职责 |
| --- | --- |
| `/shop/image`、`/shop/detail` | 生图记录、主图、详情图及自动套餐 |
| `/shop/canvas` | 电商画布与可复用工作流 |
| `/shop/hot`、`/admin/ecommerce/douyin` | 抖音爆款视频中心与榜单采集设置 |
| `/shop/video`、`/shop/script`、`/shop/works` | 复刻、编写剧本、查看产出 |
| `/marketing`、`/admin/marketing-workbench` | 多平台营销发布工作台与运营配置 |
| `/admin` | 模型、渠道、价格、用户、权限、任务和运营 |
| `web/src/pages/shop`、`web/src/pages/ecommerce` | 电商页面与交互 |
| `backend/internal/app`、`backend/internal/handler` | 业务服务、任务与 API |
| `plugin-packages`、`backend/internal/provider` | 模型协议、供应商集成和支付适配 |

</details>

---

## 商业合作与参与贡献

- **反馈与贡献**：欢迎提交 Issue / PR，遇到问题请附上部署版本、复现步骤与脱敏日志。[反馈 Bug 或建议](https://github.com/WMRBYY/Mye-e-commerce-Agents-full-process/issues/new) · [贡献指南](CONTRIBUTING.md) · [安全报告](SECURITY.md)
- **商业合作**：如果你需要**企业私有化部署调优、定制垂类工作流/模型接入、电商团队培训或 OEM 贴牌授权**，欢迎联系维护者。

### 维护者与交流

项目由 [WMRBYY](https://github.com/WMRBYY) 维护。联系邮箱：[449282092@qq.com](mailto:449282092@qq.com)

<details>
<summary>微信交流二维码（备注：GitHub / 电商 / 合作）</summary>

<img src="docs/community/wechat.png" alt="Mye 维护者微信二维码" width="200">

</details>

---

## 许可证

本项目基于 Open AI Canvas 二次开发，采用 MIT 协议。项目特有代码的版权归 **Mye 贡献者**所有。上游版权声明随附保留，第三方组件按各自附带的许可证和版权声明使用。[MIT 许可证](LICENSE) · [版权及第三方声明](NOTICE) · [Open AI Canvas](https://github.com/ddcat-ai/open-ai-canvas)
