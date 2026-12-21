import type { ShopWorkflow } from "./shop-canvas-workflows";

const SKINCARE_CONSTRAINTS = "保留瓶身比例、泵头、瓶盖、标签与液体颜色，避免虚构功效文字";
const STONE_DIRECTION = "浅米色石灰岩展台，侧面大柔光，细腻石材表面，商品完整，留白克制的高端静物摄影";
const STONE_SAMPLE = "/commerce-workflows/images/skincare-stone.webp";

export const IMAGE_WORKFLOW_LIBRARY: ShopWorkflow[] = [
    {
        id: "image-skincare-stone",
        name: "护肤品 · 石台质感",
        category: "商品",
        cover: STONE_SAMPLE,
        coverThumbnail: "/commerce-workflows/images/skincare-stone-thumb.webp",
        description: "替换一张护肤品图片，一键生成高端石台静物主图与同风格材质特写。",
        requirements: ["一张清晰的商品原图"],
        limitation: "示例仅展示构图与光影风格；替换商品图后再生成，结果以实际素材为准。",
        nodes: [
            {
                id: "product",
                type: "draft",
                draftKind: "upload-card",
                text: "替换护肤品商品图",
                sampleUrl: "/commerce-workflows/images/skincare-white.webp",
                x: 80,
                y: 100,
                materialCategory: "product_image",
            },
            {
                id: "hero",
                type: "draft",
                draftKind: "chat",
                text: "石台质感",
                sampleUrl: STONE_SAMPLE,
                x: 500,
                y: 100,
                inputs: ["product"],
                prompt: `以连接的商品图为唯一商品依据，制作护肤品电商石台质感。${STONE_DIRECTION}。${SKINCARE_CONSTRAINTS}。保持商品身份、数量、颜色和可见结构一致；不要复制示例商品，不添加水印，不生成拼图。输出一张清晰的商业摄影图片。`,
            },
            {
                id: "detail",
                type: "draft",
                draftKind: "chat",
                text: "同风格细节图",
                sampleUrl: STONE_SAMPLE,
                x: 500,
                y: 480,
                inputs: ["product"],
                prompt: `以连接的商品原图为依据，制作护肤品单张材质特写。延续以下光线与背景：${STONE_DIRECTION}。只选择原图清楚可见的局部，保留真实纹理；${SKINCARE_CONSTRAINTS}。不臆造不可见结构、不添加功能说明、文字、水印或拼图。`,
            },
        ],
    },
];
