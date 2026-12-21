import { Check, Globe, ScanLine, Sparkles } from "lucide-react";
import { useReducedMotion } from "motion/react";
import { useEffect, useState } from "react";

export type RecognitionLiveState = {
    status?: string;
    progress?: number;
    stage?: string;
    startedAt?: number;
};

export interface ShopRecognitionStageProps {
    longReference: boolean;
    webSearchEnabled: boolean;
    platformCount: number;
    productCount: number;
    referenceCount: number;
    live?: RecognitionLiveState;
}

type RecognitionStep = {
    key: "product" | "screens" | "search" | "layout" | "claims" | "archive" | "outline";
    label: string;
    detail: string;
    thresholdSec: number;
};

function formatElapsedClock(seconds: number) {
    const safe = Math.max(0, Math.floor(seconds));
    const mins = Math.floor(safe / 60);
    const secs = safe % 60;
    return `${String(mins).padStart(2, "0")}:${String(secs).padStart(2, "0")}`;
}

export function buildRecognitionSteps({
    longReference,
    webSearchEnabled,
    platformCount,
}: Pick<ShopRecognitionStageProps, "longReference" | "webSearchEnabled" | "platformCount">): RecognitionStep[] {
    if (longReference) {
        return [
            {
                key: "product",
                label: "识别商品特征",
                detail: "正在提取主体外形、材质纹理与可见印字",
                thresholdSec: 0,
            },
            {
                key: "screens",
                label: "解析参考分屏",
                detail: "正在逐段读取参考图，确认每屏布局与比例",
                thresholdSec: 4,
            },
            webSearchEnabled
                ? {
                      key: "search",
                      label: "电商联网检索",
                      detail: `正在检索 ${Math.max(1, platformCount)} 个平台同类卖点与高转化表达`,
                      thresholdSec: 11,
                  }
                : {
                      key: "layout",
                      label: "匹配视觉节奏",
                      detail: "正在核对各屏构图关系与上下衔接方式",
                      thresholdSec: 11,
                  },
            {
                key: "archive",
                label: "生成商品档案",
                detail: "正在汇总商品名、品类、核心卖点与逐屏提纲",
                thresholdSec: 18,
            },
        ];
    }

    return [
        {
            key: "product",
            label: "解析商品图像",
            detail: "正在识别商品主体结构、材质细节与标识",
            thresholdSec: 0,
        },
        webSearchEnabled
            ? {
                  key: "search",
                  label: "联网参考同类",
                  detail: `正在检索 ${Math.max(1, platformCount)} 个平台同类卖点与设计参考`,
                  thresholdSec: 5,
              }
            : {
                  key: "claims",
                  label: "提炼核心卖点",
                  detail: "正在整理品类定位、适用人群与场景卖点",
                  thresholdSec: 5,
              },
        {
            key: "outline",
            label: "拟定逐张提纲",
            detail: "Agent 正在读取图片并拟定逐张内容",
            thresholdSec: 11,
        },
    ];
}

export function ShopThumbScanOverlay() {
    return (
        <span className="sdx-thumb-scan" aria-hidden="true">
            <span className="sdx-thumb-scan-beam" />
            <span className="sdx-thumb-scan-corners" />
        </span>
    );
}

export function ShopRecognitionStage({
    longReference,
    webSearchEnabled,
    platformCount,
    productCount,
    referenceCount,
    live,
}: ShopRecognitionStageProps) {
    const reduced = useReducedMotion();
    const [fallbackStart] = useState(() => Date.now());
    const startedAt = typeof live?.startedAt === "number" && Number.isFinite(live.startedAt) && live.startedAt > 0 ? live.startedAt : fallbackStart;
    const [now, setNow] = useState(() => Date.now());

    useEffect(() => {
        setNow(Date.now());
        const timer = window.setInterval(() => setNow(Date.now()), 1000);
        return () => window.clearInterval(timer);
    }, [startedAt]);

    const elapsedSec = Math.max(0, Math.floor((now - startedAt) / 1000));
    const steps = buildRecognitionSteps({ longReference, webSearchEnabled, platformCount });

    const liveProgress = typeof live?.progress === "number" && Number.isFinite(live.progress) && live.progress > 0 && live.progress < 100 ? live.progress : undefined;
    const progressPercent =
        liveProgress !== undefined
            ? Math.round(liveProgress)
            : Math.min(93, Math.round(14 + 79 * (1 - Math.exp(-elapsedSec / 14))));

    let activeIndex = 0;
    if (liveProgress !== undefined) {
        activeIndex = Math.min(steps.length - 1, Math.floor((liveProgress / 100) * steps.length));
    } else {
        for (let i = 0; i < steps.length; i += 1) {
            if (elapsedSec >= steps[i].thresholdSec) activeIndex = i;
        }
    }

    const activeStep = steps[activeIndex] || steps[0];
    const customStage = typeof live?.stage === "string" ? live.stage.trim() : "";
    const detailText = customStage || activeStep.detail;
    const hasImageCount = productCount > 0 || referenceCount > 0;
    const headingText = longReference ? "AI 智能解析分屏与商品" : "AI 智能识别商品信息";

    const OrbIcon = activeStep.key === "search" ? Globe : activeIndex === steps.length - 1 ? Sparkles : ScanLine;

    return (
        <div className="sdx-analyze-hud" data-long={longReference || undefined} data-reduced={reduced || undefined}>
            <div className="sdx-analyze-head">
                <span className="sdx-analyze-orb" aria-hidden="true">
                    <span className="sdx-analyze-orb-outer" />
                    <span className="sdx-analyze-orb-inner" />
                    <OrbIcon className="size-3.5" />
                </span>
                <div className="sdx-analyze-meta">
                    <strong title={hasImageCount ? `商品图 ${productCount} 张${referenceCount ? ` · 参考图 ${referenceCount} 张` : ""}` : undefined}>{headingText}</strong>
                    <span className="sdx-analyze-status" role="status" aria-live="polite">
                        <i className="sdx-analyze-dot" aria-hidden="true" />
                        <span>{detailText}</span>
                    </span>
                </div>
                <span className="sdx-analyze-timer" aria-label={`已分析 ${elapsedSec} 秒`}>
                    {formatElapsedClock(elapsedSec)}
                </span>
            </div>

            <div
                className="sdx-analyze-progress"
                role="progressbar"
                aria-label="分析进度"
                aria-valuemin={0}
                aria-valuemax={100}
                aria-valuenow={progressPercent}
            >
                <span className="sdx-analyze-progress-fill" style={{ width: `${progressPercent}%` }}>
                    <i className="sdx-analyze-progress-sheen" aria-hidden="true" />
                </span>
            </div>

            <ol className="sdx-analyze-steps" aria-label="分析阶段">
                {steps.map((step, index) => {
                    const state = index < activeIndex ? "done" : index === activeIndex ? "active" : "pending";
                    return (
                        <li key={step.key} className="sdx-analyze-step" data-state={state}>
                            <i className="sdx-analyze-step-mark" aria-hidden="true">
                                {state === "done" ? <Check className="size-2.5" strokeWidth={2.8} /> : null}
                            </i>
                            <span>{step.label}</span>
                        </li>
                    );
                })}
            </ol>
        </div>
    );
}
