import { App, Switch } from "antd";
import { Clapperboard, LoaderCircle, Music4, ShieldCheck, Sparkles, Square, Subtitles, Type, Upload, Volume2, X } from "lucide-react";
import { useEffect, useRef, useState, type ChangeEvent } from "react";

import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";
import type { ViralPlan } from "@/pages/ecommerce/video/use-viral-plan";
import { getResourceAccess, resolveResourceAccessURL, resourceStorageKey, uploadResourceFile } from "@/services/api/resources";
import { fetchDouyinBGMPreviewBlob, type ViralBGMMode, type ViralSubtitleStyle } from "@/services/api/viral-plan";
import { ScriptPop } from "./script-spec";

const SUBTITLE_STYLES: ReadonlyArray<{ value: ViralSubtitleStyle; label: string }> = [
    { value: "bold", label: "爆款粗体" },
    { value: "clean", label: "简约白字" },
    { value: "editorial", label: "杂志细体" },
];

type PreviewableBGMStyle = "scifi" | "upbeat" | "drama";

const BGM_MODES: ReadonlyArray<{ value: Exclude<ViralBGMMode, "" | "custom">; label: string; preview?: PreviewableBGMStyle }> = [
    { value: "off", label: "关闭" },
    { value: "auto", label: "智能匹配" },
    { value: "scifi", label: "科幻悬疑", preview: "scifi" },
    { value: "upbeat", label: "轻快种草", preview: "upbeat" },
    { value: "drama", label: "爽剧燃感", preview: "drama" },
];

export function ScriptDouyinPackButton({ p, recommended = false }: { p: ViralPlan; recommended?: boolean }) {
    const { message } = App.useApp();
    const subsOn = Boolean(p.options.subtitles) && !p.options.displayOnly;
    const overlayOn = Boolean(p.options.textOverlays);
    const customResId = p.options.bgmResourceId || "";
    const customName = p.options.bgmFileName || "";
    const rawBgm = p.options.bgmMode || "off";
    const bgmMode: Exclude<ViralBGMMode, ""> = rawBgm === "custom" && !customResId ? "off" : rawBgm || "off";
    const bgmOn = bgmMode !== "off";
    const disclaimerOn = Boolean(p.options.aiDisclaimer);
    const activeCount = (subsOn ? 1 : 0) + (overlayOn ? 1 : 0) + (bgmOn ? 1 : 0) + (disclaimerOn ? 1 : 0);

    const fileInputRef = useRef<HTMLInputElement>(null);
    const audioRef = useRef<HTMLAudioElement | null>(null);
    const objectUrlsRef = useRef<Map<string, string>>(new Map());
    const playReqRef = useRef(0);
    const [uploading, setUploading] = useState(false);
    const [playingKey, setPlayingKey] = useState<string>("");
    const [loadingKey, setLoadingKey] = useState<string>("");

    const stopPlayback = () => {
        playReqRef.current++;
        const audio = audioRef.current;
        if (audio) {
            audio.onended = null;
            audio.onerror = null;
            audio.pause();
            audio.removeAttribute("src");
        }
        setPlayingKey("");
        setLoadingKey("");
    };

    useEffect(() => {
        return () => {
            stopPlayback();
            for (const url of objectUrlsRef.current.values()) {
                URL.revokeObjectURL(url);
            }
            objectUrlsRef.current.clear();
            audioRef.current = null;
        };
    }, []);

    const togglePreview = async (key: string, style?: PreviewableBGMStyle, resourceId?: string) => {
        if (playingKey === key || loadingKey === key) {
            stopPlayback();
            return;
        }
        stopPlayback();
        const reqId = ++playReqRef.current;
        setLoadingKey(key);
        try {
            let src = "";
            if (style) {
                src = objectUrlsRef.current.get(style) || "";
                if (!src) {
                    const blob = await fetchDouyinBGMPreviewBlob(style);
                    if (reqId !== playReqRef.current) return;
                    src = URL.createObjectURL(blob);
                    objectUrlsRef.current.set(style, src);
                }
            } else if (resourceId) {
                const access = await getResourceAccess(resourceStorageKey(resourceId), "display", "playback");
                if (reqId !== playReqRef.current) return;
                src = resolveResourceAccessURL(access.url);
            }
            if (!src) {
                setLoadingKey("");
                return;
            }
            const audio = audioRef.current || (audioRef.current = new Audio());
            audio.src = src;
            audio.volume = 0.65;
            audio.onended = () => {
                if (reqId === playReqRef.current) setPlayingKey("");
            };
            audio.onerror = () => {
                if (reqId === playReqRef.current) {
                    setPlayingKey("");
                    setLoadingKey("");
                    message.error("配乐试听失败，请重试");
                }
            };
            await audio.play();
            if (reqId !== playReqRef.current) {
                audio.pause();
                return;
            }
            setLoadingKey("");
            setPlayingKey(key);
        } catch (err) {
            if (reqId !== playReqRef.current) return;
            setLoadingKey("");
            setPlayingKey("");
            message.error(err instanceof Error ? err.message : "配乐试听失败");
        }
    };

    const handleUploadCustomBGM = async (event: ChangeEvent<HTMLInputElement>) => {
        const file = event.target.files?.[0];
        event.target.value = "";
        if (!file) return;
        if (file.size > 30 * 1024 * 1024) {
            message.error("自定义 BGM 音频不能超过 30MB");
            return;
        }
        setUploading(true);
        try {
            const res = await uploadResourceFile(file, "audio", { fileName: file.name });
            p.patch({
                bgmMode: "custom",
                bgmResourceId: res.id,
                bgmFileName: file.name,
            });
            message.success(`已挂载自定义 BGM：${file.name}`);
        } catch (err) {
            message.error(err instanceof Error ? err.message : "上传自定义 BGM 失败");
        } finally {
            setUploading(false);
        }
    };

    const applyPreset = (mode: "douyin" | "raw") => {
        if (mode === "douyin") {
            p.patch({
                subtitles: true,
                subtitleStyle: p.options.subtitleStyle && p.options.subtitleStyle !== "auto" ? p.options.subtitleStyle : "bold",
                subtitleFont: p.options.subtitleFont || "sans",
                textOverlays: true,
                bgmMode: customResId && p.options.bgmMode === "custom" ? "custom" : "auto",
                aiDisclaimer: true,
            });
        } else {
            stopPlayback();
            p.patch({
                subtitles: false,
                textOverlays: false,
                bgmMode: "off",
                aiDisclaimer: false,
            });
        }
    };

    return (
        <ScriptPop
            placement="bottom"
            align="start"
            className="swb-creative-pop-host"
            trigger={(open, toggle) => (
                <Tooltip title="一键开关抖音直发后期包装：Whisper 对齐字幕、开场花字、节奏 BGM（可试听或上传自己的抖音音频）与 AI 合规声明（免费本地合成，不额外扣积分）">
                    <button
                        type="button"
                        className="swb-tool-trigger"
                        data-open={open || undefined}
                        data-active={open || activeCount > 0 || undefined}
                        data-recommended={recommended && activeCount === 0 ? true : undefined}
                        onClick={() => {
                            if (open) stopPlayback();
                            toggle();
                        }}
                        disabled={p.running}
                    >
                        <Clapperboard className="size-3.5" />
                        <span>抖音包装</span>
                        {activeCount > 0 ? (
                            <span className="swb-btn-count">{activeCount}</span>
                        ) : recommended ? (
                            <span className="swb-pack-rec-dot">推荐</span>
                        ) : null}
                    </button>
                </Tooltip>
            )}
        >
            {() => (
                <div className="swb-douyin-pack-pop swb-scope">
                    <input
                        ref={fileInputRef}
                        type="file"
                        accept="audio/mpeg,audio/mp3,audio/wav,audio/x-wav,audio/mp4,audio/x-m4a,audio/aac,audio/ogg,.mp3,.wav,.m4a,.aac,.ogg"
                        hidden
                        onChange={handleUploadCustomBGM}
                    />
                    <div className="swb-pack-head">
                        <div className="swb-pack-title-wrap">
                            <strong>抖音直发包装</strong>
                            <span>关闭全部则导出纯净原片</span>
                        </div>
                        <div className="swb-pack-presets">
                            <button type="button" className="swb-pack-preset-btn is-primary" onClick={() => applyPreset("douyin")}>
                                <Sparkles className="size-3" />
                                <span>一键抖音直发</span>
                            </button>
                            <button type="button" className="swb-pack-preset-btn" onClick={() => applyPreset("raw")}>
                                纯净原片
                            </button>
                        </div>
                    </div>

                    <div className="swb-pack-row">
                        <div className="swb-pack-row-top">
                            <div className="swb-pack-row-label">
                                <Subtitles className="size-3.5" />
                                <div>
                                    <strong>自动抖音字幕</strong>
                                    <small>Whisper 精确对齐 · 避让 9:16 小黄车与右侧按钮</small>
                                </div>
                            </div>
                            <Switch
                                size="small"
                                checked={subsOn}
                                disabled={Boolean(p.options.displayOnly)}
                                onChange={(checked) =>
                                    p.patch({
                                        subtitles: checked,
                                        subtitleStyle: checked && (!p.options.subtitleStyle || p.options.subtitleStyle === "auto") ? "bold" : p.options.subtitleStyle,
                                    })
                                }
                            />
                        </div>
                        {subsOn ? (
                            <div className="swb-pack-pills">
                                {SUBTITLE_STYLES.map((item) => {
                                    const active = (p.options.subtitleStyle === "auto" ? "bold" : p.options.subtitleStyle || "bold") === item.value;
                                    return (
                                        <button
                                            key={item.value}
                                            type="button"
                                            className="swb-pack-pill"
                                            data-active={active || undefined}
                                            onClick={() => p.patch({ subtitleStyle: item.value })}
                                        >
                                            {item.label}
                                        </button>
                                    );
                                })}
                            </div>
                        ) : null}
                    </div>

                    <div className="swb-pack-row">
                        <div className="swb-pack-row-top">
                            <div className="swb-pack-row-label">
                                <Type className="size-3.5" />
                                <div>
                                    <strong>开场痛点花字</strong>
                                    <small>前 3 秒安全区自动叠加抓眼钩子大字</small>
                                </div>
                            </div>
                            <Switch
                                size="small"
                                checked={overlayOn}
                                onChange={(checked) => p.patch({ textOverlays: checked })}
                            />
                        </div>
                    </div>

                    <div className="swb-pack-row">
                        <div className="swb-pack-row-top">
                            <div className="swb-pack-row-label">
                                <Music4 className="size-3.5" />
                                <div>
                                    <strong>节奏背景音乐 BGM</strong>
                                    <small>点击小喇叭试听；也可上传自定义 BGM 自动压低混在人声下</small>
                                </div>
                            </div>
                        </div>
                        <div className="swb-pack-pills">
                            {BGM_MODES.map((item) => {
                                const active = bgmMode === item.value;
                                const isPlaying = item.preview ? playingKey === item.preview : false;
                                const isLoading = item.preview ? loadingKey === item.preview : false;
                                return (
                                    <span key={item.value} className="swb-pack-bgm-chip" data-active={active || undefined}>
                                        <button
                                            type="button"
                                            className="swb-pack-pill"
                                            data-active={active || undefined}
                                            onClick={() => p.patch({ bgmMode: item.value })}
                                        >
                                            {item.label}
                                        </button>
                                        {item.preview ? (
                                            <Tooltip title={isPlaying ? "停止试听" : `试听「${item.label}」配乐`}>
                                                <button
                                                    type="button"
                                                    className="swb-pack-preview-btn"
                                                    data-playing={isPlaying || undefined}
                                                    aria-label={`试听${item.label}`}
                                                    onClick={(e) => {
                                                        e.stopPropagation();
                                                        void togglePreview(item.preview!, item.preview);
                                                    }}
                                                >
                                                    {isLoading ? (
                                                        <LoaderCircle className="size-3 animate-spin" />
                                                    ) : isPlaying ? (
                                                        <Square className="size-2.5" />
                                                    ) : (
                                                        <Volume2 className="size-3" />
                                                    )}
                                                </button>
                                            </Tooltip>
                                        ) : null}
                                    </span>
                                );
                            })}
                        </div>
                        <div className="swb-pack-custom-bgm">
                            {customResId ? (
                                <div className="swb-pack-custom-chip" data-active={bgmMode === "custom" || undefined}>
                                    <button
                                        type="button"
                                        className="swb-pack-custom-select"
                                        onClick={() => p.patch({ bgmMode: "custom" })}
                                        title={customName || "自定义 BGM"}
                                    >
                                        <Music4 className="size-3" />
                                        <span>{customName || "自定义 BGM"}</span>
                                    </button>
                                    <button
                                        type="button"
                                        className="swb-pack-preview-btn"
                                        data-playing={playingKey === "custom" || undefined}
                                        aria-label="试听自定义 BGM"
                                        onClick={() => void togglePreview("custom", undefined, customResId)}
                                    >
                                        {loadingKey === "custom" ? (
                                            <LoaderCircle className="size-3 animate-spin" />
                                        ) : playingKey === "custom" ? (
                                            <Square className="size-2.5" />
                                        ) : (
                                            <Volume2 className="size-3" />
                                        )}
                                    </button>
                                    <button
                                        type="button"
                                        className="swb-pack-preview-btn"
                                        aria-label="移除自定义 BGM"
                                        onClick={() => {
                                            if (playingKey === "custom") stopPlayback();
                                            p.patch({
                                                bgmMode: bgmMode === "custom" ? "off" : bgmMode,
                                                bgmResourceId: "",
                                                bgmFileName: "",
                                            });
                                        }}
                                    >
                                        <X className="size-3" />
                                    </button>
                                </div>
                            ) : null}
                            <button
                                type="button"
                                className="swb-pack-upload-btn"
                                disabled={uploading}
                                onClick={() => fileInputRef.current?.click()}
                            >
                                {uploading ? <LoaderCircle className="size-3 animate-spin" /> : <Upload className="size-3" />}
                                <span>{customResId ? "更换 BGM" : "上传自定义 BGM"}</span>
                            </button>
                        </div>
                    </div>

                    <div className="swb-pack-row">
                        <div className="swb-pack-row-top">
                            <div className="swb-pack-row-label">
                                <ShieldCheck className="size-3.5" />
                                <div>
                                    <strong>AI 合规声明条</strong>
                                    <small>顶部居中极简小字「本视频含 AI 生成内容，剧情为虚构演绎」</small>
                                </div>
                            </div>
                            <Switch
                                size="small"
                                checked={disclaimerOn}
                                onChange={(checked) => p.patch({ aiDisclaimer: checked })}
                            />
                        </div>
                    </div>

                    <p className="swb-pack-foot">免费本地 FFmpeg 合成，不额外扣模型积分；关闭全部选项时导出干净无字无乐原片，方便进剪映二创。</p>
                </div>
            )}
        </ScriptPop>
    );
}
