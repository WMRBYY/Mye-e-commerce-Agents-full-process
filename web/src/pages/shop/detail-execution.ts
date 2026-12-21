import { useQuery } from "@tanstack/react-query";

import { imagePromptReferences } from "@/components/ui/reference-prompt-textarea";
import { buildImageResolutionOptions, imageResolutionOption } from "@/lib/image-resolution-tiers";
import { imageQualityForTier, imageResolutionTiers, imageResolutionUsesQuality, imageSizePresets, imageTierAvailable } from "@/lib/image-size-presets";
import { modelCapabilityConfigFor, type ImageCapabilityConfig } from "@/lib/model-capabilities";
import { systemModelQuoteRequest } from "@/lib/model-pricing";
import { getActiveUserScope } from "@/lib/user-scope";
import { imageSizeLabel } from "@/pages/ecommerce/catalog";
import { prepareCommerceReferenceViews } from "@/pages/ecommerce/long-reference-media";
import { activeCommerceReferences } from "@/pages/ecommerce/model-context";
import { commerceInputSignature, plannerPrompt } from "@/pages/ecommerce/planner";
import { assertCommerceImageReferenceCapacity, commerceImageParameters } from "@/pages/ecommerce/workflow";
import type { EcommerceDraft, EcommercePackageProduct, EcommercePackageRecognition, EcommercePackageSlot, EcommerceReference } from "@/services/api/ecommerce";
import { parseBackendGenerationResult, prepareBackendGenerationTask } from "@/services/api/generation-task";
import { quoteModel, type ModelQuoteRequest } from "@/services/api/logical-models";
import { resourceStorageKey } from "@/services/api/resources";
import { createGenerationTask, type GenerationTask } from "@/services/api/task-center";
import { logicalModelIDForConfig, modelOptionName, resolveModelChannel, type AiConfig } from "@/stores/use-config-store";

import { retryStoredDetailRequest, sendDetailRequest } from "./detail-outbox";

const detailMentionPattern = /@(?:商品图|参考图)\d+/g;
export const PACKAGE_PRODUCT_LIMIT = 14;
export const PACKAGE_REFERENCE_LIMIT = 14;
export const PACKAGE_OUTPUT_LIMIT = 20;
export const PACKAGE_RECOGNITION_CREDITS = 0.3;

export function hasDetailLongReference(references: readonly EcommerceReference[]) {
    return references.some(({ width, height }) => Boolean(width && height && height / width > 2.5));
}

export function detailPromptReferences(draft: EcommerceDraft) {
    return [...imagePromptReferences(draft.references, "商品图"), ...imagePromptReferences(draft.layoutReferences || [], "参考图")];
}

export function updateDetailPromptReferences(previous: EcommerceDraft, next: EcommerceDraft) {
    const before = detailPromptReferences(previous);
    const after = detailPromptReferences(next);
    const instruction = next.instruction.replace(detailMentionPattern, (token) => {
        const item = before.find((ref) => `@${ref.label}` === token);
        if (!item) return token;
        const group = item.label.replace(/\d+$/, "");
        const target = after.find((ref) => ref.resourceId === item.resourceId && ref.label.startsWith(group));
        return target ? `@${target.label}` : "";
    });
    return { ...next, instruction };
}

export function packageProduct(draft: EcommerceDraft): EcommercePackageProduct {
    const { productName, category, brand, materials, specifications, packaging, audience, scene, claims, stylePrompt, geometryLock, printedTexts } = draft;
    return { productName, category, brand, materials, specifications, packaging, audience, scene, claims, style: stylePrompt, ...(geometryLock ? { geometryLock } : {}), ...(printedTexts ? { printedTexts } : {}) };
}

export function withPackageProduct(draft: EcommerceDraft, product: EcommercePackageProduct): EcommerceDraft {
    const { style, geometryLock, printedTexts, ...fields } = product;
    return {
        ...draft,
        ...fields,
        stylePrompt: style.trim(),
        geometryLock: (geometryLock || "").trim(),
        printedTexts: (printedTexts || "").trim(),
    };
}

export function packageModelOptions(profile: ImageCapabilityConfig | undefined, selectedResolution: string) {
    if (!profile) return { sizes: ["auto"], defaultSize: "auto", resolutions: [], resolution: "auto" };
    const sizes = profile.size.parameter === "none" ? ["auto"] : profile.size.values.length ? profile.size.values : [profile.size.default || "auto"];
    const pixels = profile.size.parameter === "size" ? Array.from(new Map([...buildImageResolutionOptions(sizes), ...imageSizePresets(profile).filter((preset) => sizes.includes(preset.size))].map((preset) => [preset.size, preset])).values()) : [];
    const byQuality = imageResolutionUsesQuality(profile);
    const explicit = profile.resolution.supported && profile.resolution.values.length > 0;
    const aspectPresets = profile.size.parameter === "aspect_ratio" && !profile.size.allowCustom ? profile.size.presets || [] : [];
    const declaredResolutions = explicit
        ? profile.resolution.values
        : byQuality
          ? imageResolutionTiers(profile).filter((tier) => imageTierAvailable(profile, tier))
          : pixels.length
            ? [...new Set([...(sizes.includes("auto") ? ["auto"] : []), ...pixels.map((preset) => preset.tier)])]
            : [];
    const resolutions = aspectPresets.length ? declaredResolutions.filter((tier) => tier === "auto" || aspectPresets.some((preset) => preset.tier.toLowerCase() === tier.toLowerCase() && sizes.includes(preset.ratio))) : declaredResolutions;
    const matchingTier = (value: string) => resolutions.find((option) => option.toLowerCase() === value.toLowerCase());
    const selected = matchingTier(selectedResolution);
    const defaultPixel = imageResolutionOption(pixels, profile.size.default)?.tier;
    const defaultResolution = explicit ? profile.resolution.default : defaultPixel || "";
    const resolution = selected || matchingTier("2k") || matchingTier(defaultResolution) || resolutions[0] || "auto";
    const workingTier = resolution.toLowerCase();
    const tierSizes = pixels.filter((preset) => preset.tier.toLowerCase() === workingTier).map((preset) => preset.size);
    let available = sizes;
    if (!explicit && pixels.length) {
        available = workingTier === "auto" ? sizes.filter((size) => size === "auto" || !/^\d+x\d+$/i.test(size)) : tierSizes;
    } else if (tierSizes.length && profile.size.presets?.length) {
        available = sizes.filter((size) => tierSizes.includes(size) || size === "auto");
    } else if (aspectPresets.length && workingTier !== "auto") {
        available = sizes.filter((size) => size === "auto" || aspectPresets.some((preset) => preset.tier.toLowerCase() === workingTier && preset.ratio === size));
    }
    const defaultSize = available.includes(profile.size.default) ? profile.size.default : available[0] || "auto";
    return { sizes: available.length ? available : [defaultSize], defaultSize, resolutions, resolution };
}

export function packageSlots(draft: EcommerceDraft, sizes: string[], defaultSize = sizes[0] || "auto"): EcommercePackageSlot[] {
    const saved = draft.autoPackage?.slots || [];
    const main = saved.filter((slot) => slot.kind === "main");
    const detail = saved.filter((slot) => slot.kind === "detail");
    const defaultMain = sizes.find((size) => imageSizeLabel(size) === "1:1") || defaultSize;
    const defaultDetail = sizes.find((size) => imageSizeLabel(size) === "3:4") || sizes.find((size) => imageSizeLabel(size) === "2:3") || defaultMain;
    const create = (kind: EcommercePackageSlot["kind"], count: number, values: EcommercePackageSlot[], fallback: string | ((index: number) => string)) =>
        Array.from({ length: count }, (_, index) => {
            const previous = values[index];
            const ratio = previous && (sizes.includes(previous.ratio) ? previous.ratio : sizes.find((size) => imageSizeLabel(size) === imageSizeLabel(previous.ratio)));
            return { ...previous, kind, ratio: ratio || (typeof fallback === "function" ? fallback(index) : fallback) };
        });

    if (draft.imageType === "main") return create("main", 1, main, defaultMain);
    if (draft.imageType === "detail") {
        const layouts = draft.layoutReferences || [];
        if (draft.detailCreationMode === "free") return create("detail", Math.min(PACKAGE_OUTPUT_LIMIT, Math.max(1, detail.length || draft.count || 10)), detail, defaultDetail);
        return draft.autoPackage?.referenceTaskId && layouts.length ? detail : [];
    }
    return [...create("main", saved.length ? main.length : 5, main, defaultMain), ...create("detail", saved.length ? detail.length : 5, detail, defaultDetail)];
}

export function defaultReferenceOutputRatio(sizes: string[], defaultSize = sizes[0] || "auto") {
    for (const preferred of ["3:4", "2:3", "9:16", "1:1"]) {
        const match = sizes.find((value) => imageSizeLabel(value) === preferred);
        if (match) return match;
    }
    return sizes.includes(defaultSize) ? defaultSize : sizes[0] || defaultSize || "auto";
}

export function resolveReferenceOutputRatio(sizes: string[], defaultSize: string, selectedRatio?: string, allowCustom = false) {
    if (selectedRatio === "original" && allowCustom) return "original";
    if (selectedRatio) {
        if (sizes.includes(selectedRatio)) return selectedRatio;
        const label = imageSizeLabel(selectedRatio);
        const byLabel = sizes.find((value) => imageSizeLabel(value) === label);
        if (byLabel) return byLabel;
    }
    return defaultReferenceOutputRatio(sizes, defaultSize);
}

// Smart aspect-ratio adaptation: maps analyzed reference screens onto the
// user-selected model-supported ratio so preset-ratio models (e.g. GPT-Image-2)
// can always generate seamlessly without hard-blocking on arbitrary crop sizes.
export function referenceOutputSlots(slots: EcommercePackageSlot[], profile: ImageCapabilityConfig | undefined, sizes: string[], resolution: string, selectedRatio?: string) {
    if (!profile) {
        return { slots, error: "" };
    }
    const dimensions = (value: string) => value.split(/[:x]/).map(Number);
    const activeRatio = resolveReferenceOutputRatio(sizes, sizes[0] || "auto", selectedRatio, Boolean(profile.size.allowCustom));
    const mapped = slots.map((slot) => {
        const screen = slot.referenceScreen;
        const width = screen?.width || 0,
            height = screen?.height || 0;
        if (activeRatio === "original" && profile.size.allowCustom && profile.size.parameter !== "none" && width > 0 && height > 0) {
            const ratio = width / height;
            const exact = sizes
                .filter((value) => {
                    const [w, h] = dimensions(value);
                    return w > 0 && h > 0 && Math.abs(w / h / ratio - 1) <= 0.02;
                })
                .sort((a, b) => {
                    const [aw, ah] = dimensions(a),
                        [bw, bh] = dimensions(b);
                    return Math.abs(aw / ah / ratio - 1) - Math.abs(bw / bh / ratio - 1);
                })[0];
            if (exact) return { ...slot, ratio: exact };
            if (profile.size.parameter === "aspect_ratio") {
                const gcd = (a: number, b: number): number => (b === 0 ? a : gcd(b, a % b));
                const d = gcd(Math.round(width), Math.round(height)) || 1;
                return { ...slot, ratio: `${Math.round(width) / d}:${Math.round(height) / d}` };
            }
            const edge = Math.max(0, ...sizes.filter((v) => v.includes("x")).flatMap(dimensions)) || (parseFloat(resolution) || 2) * 1024;
            const scale = edge / Math.max(width, height);
            return { ...slot, ratio: `${Math.max(16, Math.round((width * scale) / 16) * 16)}x${Math.max(16, Math.round((height * scale) / 16) * 16)}` };
        }
        return { ...slot, ratio: activeRatio === "original" ? defaultReferenceOutputRatio(sizes, sizes[0] || "auto") : activeRatio };
    });
    return { slots: mapped, error: "" };
}

export function packageReferenceCapacity(config: AiConfig, textModel: string, count: number) {
    if (!textModel) return "电商 Agent 模型配置不可用";
    const maxImages = modelCapabilityConfigFor(config, textModel).text?.references.maxImages || 0;
    return maxImages < count ? `当前 Agent 模型最多读取 ${maxImages} 张图，请减少图片后重试` : "";
}

function detailReferenceImages(draft: EcommerceDraft) {
    return activeCommerceReferences(draft).map((reference) => ({
        id: reference.resourceId,
        name: reference.name || reference.role,
        type: "image/*" as const,
        dataUrl: "" as const,
        storageKey: resourceStorageKey(reference.resourceId),
    }));
}

function detailMentionContext(draft: EcommerceDraft, resourceIds: string[]) {
    const tokens = new Set(draft.instruction.match(detailMentionPattern) || []);
    const mapping = detailPromptReferences(draft)
        .filter((item) => tokens.has(`@${item.label}`))
        .map((item) => ({ label: `@${item.label}`, imageIndex: resourceIds.indexOf(item.resourceId) + 1 }))
        .filter((item) => item.imageIndex > 0);
    return mapping.length ? `\n补充要求中的素材引用对应本次输入图片序号：${JSON.stringify(mapping)}。按每张图片原有的商品图或版式参考角色使用。` : "";
}

export async function submitPackageRecognition(scope: string, id: string, config: AiConfig, source: EcommerceDraft, model: string) {
    if (source.imageType === "detail" && source.detailCreationMode === "reference") {
        source = { ...source, count: 0, detailScreenCount: 0, referenceMode: "detail", autoPackage: { slots: [], referenceAnalysisVersion: 1 } };
    }
    const refs = detailReferenceImages(source);
    const problem = packageReferenceCapacity(config, model, refs.length);
    if (problem) throw new Error(problem);
    const prepared = await prepareBackendGenerationTask({
        mode: "text",
        prompt:
            "识别商品图中的商品资料，并按当前自动套餐配置拟定逐张提纲。" +
            detailMentionContext(
                source,
                refs.map((ref) => ref.id),
            ),
        config: { ...config, model },
        streamText: false,
        referenceImages: refs,
        metadata: { source: "ecommerce-agent", stage: "package-recognition", ecommerceDraft: source, ecommerceRecognitionPricingVersion: 1 },
    });
    if (getActiveUserScope() !== scope) throw new Error("账号已切换");
    return createGenerationTask({ ...prepared, clientSubmissionId: id });
}

export function readPackageRecognition(task: GenerationTask, source: EcommerceDraft) {
    const result = JSON.parse(parseBackendGenerationResult(task).text || "null") as EcommercePackageRecognition | null;
    const reference = source.imageType === "detail" && source.detailCreationMode !== "free";
    const slots = source.autoPackage?.slots || [];
    if (!result?.product || !Array.isArray(result.outline) || (!reference && result.outline.length !== slots.length) || (reference && (!result.outline.length || result.outline.length > PACKAGE_OUTPUT_LIMIT)))
        throw new Error("商品识别结果不完整，请重新识别");
    const product = Object.fromEntries(
        Object.entries(packageProduct(source)).map(([field]) => {
            const value = result.product[field as keyof EcommercePackageProduct];
            return [field, typeof value === "string" ? value : ""];
        }),
    ) as EcommercePackageProduct;
    if (typeof result.product.geometryLock === "string" && result.product.geometryLock.trim()) product.geometryLock = result.product.geometryLock.trim();
    if (typeof result.product.printedTexts === "string" && result.product.printedTexts.trim()) product.printedTexts = result.product.printedTexts.trim();
    if (!Object.values(product).some((value) => value.trim())) throw new Error("未识别到商品信息，请更换清晰的商品图后重试");
    const outline = (
        reference
            ? result.outline.map((entry): EcommercePackageSlot => {
                  const width = entry.referenceScreen?.width || 0;
                  const height = entry.referenceScreen?.height || 0;
                  const ratio = entry.ratio || (width > 0 && height > 0 ? `${width}:${height}` : "");
                  if (!width || !height || !ratio) throw new Error("参考分屏缺少比例，请重新分析");
                  return { kind: "detail", ratio, referenceScreen: entry.referenceScreen };
              })
            : slots
    ).map((slot, index) => {
        const entry = result.outline[index];
        return {
            ...slot,
            title: typeof entry?.title === "string" ? entry.title : "",
            description: typeof entry?.description === "string" ? entry.description : "",
        };
    });
    return { product, outline, ...(reference ? { referenceTaskId: task.id, referenceSummary: result.referenceSummary } : {}) };
}

export function packageImageParameters(profile: ImageCapabilityConfig, size: string, resolution: string) {
    const parameters = commerceImageParameters(profile, size, resolution);
    if (imageResolutionUsesQuality(profile)) return { ...parameters, quality: imageQualityForTier(profile, resolution.toLowerCase()) || parameters.quality };
    if (!profile.parameters && !profile.resolution.supported && profile.size.parameter === "size" && /^\d+(?:\.\d+)?k$/i.test(resolution)) {
        const tier = profile.quality.values.find((value) => value.toLowerCase() === resolution.toLowerCase());
        if (profile.quality.supported && tier) return { ...parameters, quality: tier };
    }
    return parameters;
}

export function usePackageGenerationQuote(config: AiConfig, draft: EcommerceDraft, enabled: boolean) {
    const profile = modelCapabilityConfigFor(config, draft.imageModel).image;
    const isFree = draft.imageType === "detail" && draft.detailCreationMode === "free";
    const refs =
        draft.detailScreenCount !== undefined
            ? draft.references.length + 1
            : isFree
              ? draft.references.length
              : draft.references.length + Math.min(1, draft.layoutReferences?.length || 0);
    const ratios = new Map<string, number>();
    const slots = draft.autoPackage?.slots || [];
    for (const slot of draft.detailScreenCount === 0 ? slots.slice(0, 1) : slots) ratios.set(slot.ratio, (ratios.get(slot.ratio) || 0) + 1);
    const image = profile
        ? [...ratios].map(([size, count]) => ({
              count,
              request: systemModelQuoteRequest(config, draft.imageModel, "image", {
                  capability: "image",
                  input: { textCount: 1, imageCount: refs, referenceImageCount: refs, videoCount: 0, audioCount: 0, characterCount: 0 },
                  imageSize: size,
                  options: packageImageParameters(profile, size, draft.resolution),
              }),
          }))
        : [];
    return useQuery({
        queryKey: ["shop-package-generation-quote", image],
        queryFn: async ({ signal }) => {
            const quote = (request: ModelQuoteRequest) => quoteModel(request, signal).then((response) => response.quote.amountMicrocredits);
            const amounts = await Promise.all(image.map(({ count, request }) => quote(request!).then((amount) => count * amount)));
            return amounts.reduce((sum, amount) => sum + amount, 0) / 1_000_000;
        },
        enabled: enabled && image.length > 0 && image.every(({ request }) => Boolean(request)),
        staleTime: 30_000,
        retry: false,
    });
}

// The outbox retries with the original request and the same server idempotency key.
export async function submitDetailExecution(scope: string, id: string, config: AiConfig, draft: EcommerceDraft) {
    const pending = await retryStoredDetailRequest(scope, id, true);
    if (pending) return pending;
    const profile = modelCapabilityConfigFor(config, draft.imageModel).image;
    if (!profile) throw new Error("所选图片模型不可用");
    const refs = detailReferenceImages(draft);
    const longDetail = draft.detailScreenCount !== undefined;
    const isFree = draft.imageType === "detail" && draft.detailCreationMode === "free";
    const generationRefs = longDetail || isFree ? refs.slice(0, draft.references.length) : refs.slice(0, draft.references.length + Math.min(1, draft.layoutReferences?.length || 0));
    assertCommerceImageReferenceCapacity(generationRefs.length + Number(longDetail), profile.references.maxImages);
    const problem = packageReferenceCapacity(config, draft.agentModel, refs.length);
    if (problem) throw new Error(problem);
    const logicalModelId = logicalModelIDForConfig({ ...config, model: draft.imageModel });
    if (getActiveUserScope() !== scope) throw new Error("账号已切换，未提交创作");
    const prepared = longDetail && !draft.autoPackage?.referenceTaskId ? await prepareCommerceReferenceViews(draft, Math.min(24, modelCapabilityConfigFor(config, draft.agentModel).text?.references.maxImages || 0)) : { draft, views: [] };
    if (getActiveUserScope() !== scope) throw new Error("账号已切换，未提交创作");
    const readingPrompt = prepared.views.length
        ? `\n原长图的局部阅读窗映射：${JSON.stringify(prepared.views.map(({ sourceResourceId, top, bottom }, index) => ({ inputImageOrder: refs.length + index + 1, sourceResourceId, top, bottom })))}。这些阅读窗用于查阅原图细节，实际分屏边界须根据原图内容判断。`
        : "";
    const readingReferences = prepared.views.map<(typeof refs)[number]>((view) => ({ id: view.resourceId, name: view.name || "长图局部", type: "image/*", dataUrl: "", storageKey: resourceStorageKey(view.resourceId) }));
    return sendDetailRequest(scope, {
        id,
        progressive: true,
        draft: { ...prepared.draft, execution: undefined, planningTaskId: undefined, directionsTaskId: undefined, creativeDirectionId: undefined, creativeRecommendationId: undefined },
        prompt:
            plannerPrompt(prepared.draft) +
            detailMentionContext(
                draft,
                refs.map((ref) => ref.id),
            ) +
            readingPrompt,
        inputSignature: commerceInputSignature(prepared.draft),
        referenceImages: [...refs, ...readingReferences],
        image: {
            kind: "image",
            model: modelOptionName(draft.imageModel),
            ...(logicalModelId ? { logicalModelId } : { channelId: resolveModelChannel(config, draft.imageModel).id }),
            parameters: packageImageParameters(profile, draft.ratio, draft.resolution),
            references: generationRefs.map(({ id: resourceId }) => ({ resourceId, kind: "image", role: "reference" })),
        },
    });
}
