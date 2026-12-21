import type { CSSProperties } from "react";

import type { BannerNoticeType } from "@/lib/announcements/banner-notice";
import "./banner-announcement-effects.css";

const STAR_SPECS = [
    { left: "6%", top: "24%", size: 10, tone: "gold", delay: "-0.4s", dur: "2.8s" },
    { left: "16%", top: "68%", size: 7, tone: "rose", delay: "-1.7s", dur: "3.4s" },
    { left: "26%", top: "30%", size: 9, tone: "ice", delay: "-2.3s", dur: "3.1s" },
    { left: "38%", top: "74%", size: 6, tone: "gold", delay: "-0.9s", dur: "2.6s" },
    { left: "52%", top: "22%", size: 8, tone: "lilac", delay: "-1.2s", dur: "3.6s" },
    { left: "64%", top: "66%", size: 11, tone: "gold", delay: "-2.8s", dur: "3.0s" },
    { left: "75%", top: "28%", size: 7, tone: "rose", delay: "-0.6s", dur: "3.3s" },
    { left: "86%", top: "62%", size: 9, tone: "ice", delay: "-1.9s", dur: "2.9s" },
    { left: "94%", top: "34%", size: 6, tone: "gold", delay: "-2.5s", dur: "3.5s" },
] as const;

const BOKEH_SPECS = [
    { left: "10%", top: "50%", size: 16, tone: "rose", delay: "-0.8s" },
    { left: "31%", top: "36%", size: 12, tone: "gold", delay: "-2.1s" },
    { left: "58%", top: "58%", size: 18, tone: "lilac", delay: "-1.4s" },
    { left: "80%", top: "42%", size: 14, tone: "gold", delay: "-2.7s" },
] as const;

function StardustHalf({ copyKey }: { copyKey: string }) {
    return (
        <span className="fx-stardust-half">
            {BOKEH_SPECS.map((dot, idx) => (
                <i
                    key={`${copyKey}:b:${idx}`}
                    className="fx-bokeh"
                    data-tone={dot.tone}
                    style={{ left: dot.left, top: dot.top, width: `${dot.size}px`, height: `${dot.size}px`, "--fx-delay": dot.delay } as CSSProperties}
                />
            ))}
            {STAR_SPECS.map((star, idx) => (
                <i
                    key={`${copyKey}:s:${idx}`}
                    className="fx-star"
                    data-tone={star.tone}
                    style={
                        {
                            left: star.left,
                            top: star.top,
                            width: `${star.size}px`,
                            height: `${star.size}px`,
                            "--fx-delay": star.delay,
                            "--fx-dur": star.dur,
                        } as CSSProperties
                    }
                />
            ))}
        </span>
    );
}

export function BannerAmbientEffects({ type }: { type: BannerNoticeType }) {
    return (
        <div className={`banner-fx banner-fx-${type}`} aria-hidden="true">
            {type === "notice" ? (
                <>
                    <div className="fx-aurora-ribbon">
                        <span className="fx-aurora-half" />
                        <span className="fx-aurora-half" />
                    </div>
                    <span className="fx-aurora-orb fx-aurora-orb-a" />
                    <span className="fx-aurora-orb fx-aurora-orb-b" />
                    <div className="fx-aurora-edge">
                        <span className="fx-aurora-edge-half" />
                        <span className="fx-aurora-edge-half" />
                    </div>
                </>
            ) : null}

            {type === "activity" ? (
                <>
                    <div className="fx-festive-mesh">
                        <span className="fx-festive-half" />
                        <span className="fx-festive-half" />
                    </div>
                    <div className="fx-festive-sheen">
                        <span className="fx-festive-sheen-half" />
                        <span className="fx-festive-sheen-half" />
                    </div>
                    <div className="fx-stardust-track">
                        <StardustHalf copyKey="a" />
                        <StardustHalf copyKey="b" />
                    </div>
                </>
            ) : null}

            {type === "update" ? (
                <>
                    <div className="fx-cyber-grid" />
                    <div className="fx-cyber-beams">
                        <span className="fx-cyber-beams-half" />
                        <span className="fx-cyber-beams-half" />
                    </div>
                    <div className="fx-cyber-pulse fx-cyber-pulse-top">
                        <span className="fx-cyber-pulse-half" />
                        <span className="fx-cyber-pulse-half" />
                    </div>
                    <div className="fx-cyber-pulse fx-cyber-pulse-bottom">
                        <span className="fx-cyber-pulse-half" />
                        <span className="fx-cyber-pulse-half" />
                    </div>
                </>
            ) : null}

            {type === "warning" ? (
                <>
                    <div className="fx-hazard-rail fx-hazard-top" />
                    <div className="fx-hazard-rail fx-hazard-bottom" />
                    <div className="fx-radar-sweep">
                        <span className="fx-radar-half" />
                        <span className="fx-radar-half" />
                    </div>
                    <div className="fx-sonar-cluster fx-sonar-left">
                        <span className="fx-sonar-ring" />
                        <span className="fx-sonar-ring is-delayed" />
                    </div>
                    <div className="fx-sonar-cluster fx-sonar-right">
                        <span className="fx-sonar-ring" />
                        <span className="fx-sonar-ring is-delayed" />
                    </div>
                </>
            ) : null}
        </div>
    );
}
