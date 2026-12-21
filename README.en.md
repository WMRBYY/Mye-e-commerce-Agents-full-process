<div align="center">

# Mye E-Commerce AI Studio (V11.2)

**End-to-end open-source AI studio for e-commerce: clone winning product videos, generate full commercial detail pages, reuse 120+ canvas workflows, and distribute across 9 platforms.**

[简体中文](README.md) | English

[![Version](https://img.shields.io/badge/Version-V11.2-7C6CFF?style=flat-square)](CHANGELOG.md)
[![License: MIT](https://img.shields.io/badge/License-MIT-10B981?style=flat-square)](LICENSE)
[![Docker Ready](https://img.shields.io/badge/Docker-Compose%20Ready-2496ED?style=flat-square)](#quick-start-self-hosted)
[![Live Cloud](https://img.shields.io/badge/Live%20Cloud-meiyeai.cn-0EA5E9?style=flat-square)](https://meiyeai.cn/)

[Try Live Cloud](https://meiyeai.cn/) · [Why Mye](#why-mye) · [Screenshots](#product-showcase) · [Self-Host with Docker](#quick-start-self-hosted) · [Changelog](CHANGELOG.md)

<br/>

![Mye E-Commerce AI Studio V11.2 Demo](docs/screenshots/demo-hero.gif)

</div>

> [!TIP]
> **Don't want to manage servers, FFmpeg, databases, or 10+ model API keys?**
> Try the hosted studio directly at **[meiyeai.cn](https://meiyeai.cn/)**.
> For **managed private deployment, custom vertical workflows, agency white-label (OEM), or commercial partnerships**, email [449282092@qq.com](mailto:449282092@qq.com).

---

## Why Mye

Generic AI generators make pretty clips — then warp your product, scramble label text, and leave you juggling five separate tools to publish. Mye is engineered specifically for **TikTok Shop, Amazon, Shopify, and cross-border sellers** who care about product fidelity and shipping creatives every day.

| Pillar | What Most Tools Miss | How Mye V11.2 Solves It |
| :--- | :--- | :--- |
| **1. Winning Video Product Swap** | Pure text-to-video warps shapes, scrambles logos, and drifts angles | Category-aware spatial & physical consistency checks; **lossless canvas padding** for extreme aspect ratios (e.g., 3:1 product sheets); separates physical product from packaging box; frame-pair audit & side-by-side comparison export |
| **2. Full Detail Pages & 120 Workflows** | Rebuilding a whole listing for every new SKU is slow | Web-researched multi-screen listing planning with single-screen regen and 1600px JPEG/ZIP export; **120 reusable canvas workflows** — swap one product photo on the left to regenerate the whole matched set |
| **3. 33 Script Skills & Ready-to-Post Packaging** | Raw clips still need hooks, captions, music, and AI disclosures | Built-in UGC, pain-point proof, unboxing, and short-drama script skills; automated subtitles, hook callouts, BGM, and AI disclosure bars |
| **4. 9-Platform Publishing Hub** | Creating assets is only half the work | Built-in `/marketing` hub & browser extension covering **TikTok, YouTube, Instagram, X, Douyin, Xiaohongshu, Kuaishou, WeChat Channels, and Bilibili** with copy adaptation, cover studio, and calendar scheduling |

---

## Product Showcase

### Workspace, Detail Pages & Image Tools

| E-Commerce Home | Image Comparison Studio |
| :---: | :---: |
| ![Workspace](docs/screenshots/01-workspace.png) | ![Comparison](docs/screenshots/04-image-comparison.png) |

![Product Detail Page Workbench](docs/screenshots/05-product-detail.png)

### Video Replication & Script Studio

| Product Video Replication | Script & Storyboard Studio |
| :---: | :---: |
| ![Video Replication](docs/screenshots/06-video-replication.png) | ![Script Studio](docs/screenshots/07-script-studio.png) |

### 120 Reusable Canvas Workflows

![120 Workflows](docs/screenshots/11-workflows.png)

<details>
<summary>View duplicated skincare workflow canvas</summary>

![Canvas Editor](docs/screenshots/11-canvas.png)

</details>

### Marketing Agent Studio (New in V11.2)

![Marketing Agent Studio](docs/screenshots/12-marketing-workbench.png)

---

## Built-In Monetization & Operations Ready

For agencies and SaaS operators self-hosting Mye, the backend includes:
- **Multi-provider model routing**: pluggable packages for Seedance, Seedream, Kling, Wan, Veo, Imagen, Runway, Vidu, Gemini, Claude, Qwen, and OpenAI-compatible gateways.
- **Billing & teams**: membership cards (`week` / `month` / `quarter` / `year`), credit pools, redemption codes, referral commissions, team wallets, and CNY/USD support.
- **Storage & scale**: SQLite default for quick local startup, PostgreSQL + Redis + S3/TOS-compatible object storage for production.

---

## Quick Start (Self-Hosted)

Requires Git, Docker, and Docker Compose:

```sh
git clone https://github.com/WMRBYY/Mye-e-commerce-Agents-full-process.git
cd Mye-e-commerce-Agents-full-process
docker compose up -d --build
```

1. Visit `http://localhost:3000/register` to create your admin account.
2. Add your LLM, image, and video provider keys in `/admin/channels`.
3. Assign stage models in `/admin/ecommerce/agent` and `/admin/video-agent/overview`.
4. Open `/shop` to start creating, or `/marketing` to manage multi-platform publishing.

Optional environment keys (see `.env.example`): `VOLC_WEB_SEARCH_API_KEY` (web research for detail pages), `SANDBASE_API_KEY` (viral video ranking collection), `BRAVE_SEARCH_API_KEY` (search).

---

## Contributing & Contact

- **Issues & PRs**: [Open an issue](https://github.com/WMRBYY/Mye-e-commerce-Agents-full-process/issues/new) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md)
- **Maintainer**: [WMRBYY](https://github.com/WMRBYY) — [449282092@qq.com](mailto:449282092@qq.com)

## License

Built on top of [Open AI Canvas](https://github.com/ddcat-ai/open-ai-canvas) under the **MIT License**. See [LICENSE](LICENSE) and [NOTICE](NOTICE) for full copyright attribution.
