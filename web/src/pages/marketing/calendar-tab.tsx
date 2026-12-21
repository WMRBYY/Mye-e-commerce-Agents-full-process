import { Calendar as CalendarIcon, ChevronLeft, ChevronRight, Globe, List, Plus, RefreshCw } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";

import {
    MarketingDropdown,
    MarketingPillButton,
    MarketingPillTabs,
    MarketingStatusChip,
    type MarketingDropdownOption,
} from "@/pages/marketing/marketing-ui";
import { PlatformBadgeIcon } from "@/pages/marketing/platform-icons";
import { getMarketingCalendar, type MarketingCalendarEntry } from "@/services/api/marketing";

const WEEKDAYS = ["周一", "周二", "周三", "周四", "周五", "周六", "周日"];

const TIMEZONES = [
    "Asia/Shanghai",
    "Asia/Tokyo",
    "Asia/Singapore",
    "America/Los_Angeles",
    "America/New_York",
    "Europe/London",
    "UTC",
];

function formatYMD(d: Date): string {
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

function startOfISOWeek(d: Date): Date {
    const copy = new Date(d.getFullYear(), d.getMonth(), d.getDate());
    const day = copy.getDay() || 7;
    copy.setDate(copy.getDate() - (day - 1));
    return copy;
}

function stateTone(state: MarketingCalendarEntry["calendarState"]): "accent" | "warn" | "danger" | "info" {
    switch (state) {
        case "published":
            return "accent";
        case "waiting_confirm":
            return "warn";
        case "platform_scheduled":
            return "info";
        case "failed":
            return "danger";
        default:
            return "info";
    }
}

export function MarketingCalendarTab({
    onCreateForDate,
    onJumpToTask,
}: {
    onCreateForDate: (ymd: string) => void;
    onJumpToTask: (taskId: string) => void;
}) {
    const defaultTz = useMemo(() => Intl.DateTimeFormat().resolvedOptions().timeZone || "Asia/Shanghai", []);
    const [viewMode, setViewMode] = useState<"month" | "week" | "list">("month");
    const [timezone, setTimezone] = useState<string>(defaultTz);
    const [cursorDate, setCursorDate] = useState<Date>(() => new Date());
    const [entries, setEntries] = useState<MarketingCalendarEntry[]>([]);
    const [loading, setLoading] = useState(false);

    const { gridDays, rangeStart, rangeEnd, headerTitle } = useMemo(() => {
        if (viewMode === "week") {
            const ws = startOfISOWeek(cursorDate);
            const days: { date: Date; ymd: string; outside: boolean }[] = [];
            for (let i = 0; i < 7; i += 1) {
                const cur = new Date(ws.getFullYear(), ws.getMonth(), ws.getDate() + i);
                days.push({ date: cur, ymd: formatYMD(cur), outside: false });
            }
            return {
                gridDays: days,
                rangeStart: days[0].ymd,
                rangeEnd: days[6].ymd,
                headerTitle: `${days[0].ymd} ~ ${days[6].ymd}`,
            };
        }
        const firstOfMonth = new Date(cursorDate.getFullYear(), cursorDate.getMonth(), 1);
        const gridStart = startOfISOWeek(firstOfMonth);
        const days: { date: Date; ymd: string; outside: boolean }[] = [];
        for (let i = 0; i < 42; i += 1) {
            const cur = new Date(gridStart.getFullYear(), gridStart.getMonth(), gridStart.getDate() + i);
            days.push({
                date: cur,
                ymd: formatYMD(cur),
                outside: cur.getMonth() !== cursorDate.getMonth(),
            });
        }
        return {
            gridDays: days,
            rangeStart: days[0].ymd,
            rangeEnd: days[days.length - 1].ymd,
            headerTitle: `${cursorDate.getFullYear()} 年 ${cursorDate.getMonth() + 1} 月`,
        };
    }, [cursorDate, viewMode]);

    const loadCalendar = useCallback(async () => {
        setLoading(true);
        try {
            const res = await getMarketingCalendar({ start: rangeStart, end: rangeEnd, timezone });
            setEntries(res.entries || []);
        } finally {
            setLoading(false);
        }
    }, [rangeStart, rangeEnd, timezone]);

    useEffect(() => {
        void loadCalendar();
    }, [loadCalendar]);

    const entriesByDate = useMemo(() => {
        const map = new Map<string, MarketingCalendarEntry[]>();
        for (const entry of entries) {
            const list = map.get(entry.localDate) || [];
            list.push(entry);
            map.set(entry.localDate, list);
        }
        return map;
    }, [entries]);

    const todayYMD = formatYMD(new Date());

    const shiftPeriod = (dir: -1 | 1) => {
        setCursorDate((prev) => {
            if (viewMode === "week") {
                return new Date(prev.getFullYear(), prev.getMonth(), prev.getDate() + dir * 7);
            }
            return new Date(prev.getFullYear(), prev.getMonth() + dir, 1);
        });
    };

    const tzDropdownOptions: MarketingDropdownOption[] = useMemo(() => {
        const list = TIMEZONES.includes(timezone) ? TIMEZONES : [timezone, ...TIMEZONES];
        return list.map((tz) => ({
            value: tz,
            label: tz,
            textLabel: tz,
        }));
    }, [timezone]);

    const upcomingCount = useMemo(
        () => entries.filter((e) => e.calendarState !== "published" && e.calendarState !== "failed").length,
        [entries],
    );

    return (
        <div className="flex flex-col gap-4">
            {/* 麦田 calendar.jpg 同款大标题 + 右侧电商胶囊控件 */}
            <div className="mkt-page-head">
                <div>
                    <h1 className="mkt-page-h1">日历</h1>
                    <p className="mkt-page-lead">
                        多平台电商内容分发安排。
                        {upcomingCount > 0 ? (
                            <>
                                当前视图接下来还有 <b className="text-[var(--mkt-text)]">{upcomingCount}</b> 条排期与待确认计划。
                            </>
                        ) : (
                            "点击任意日期右上角悬浮「+」即可新建当日定时发布计划。"
                        )}
                    </p>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                    <div className="inline-flex items-center gap-1.5">
                        <MarketingPillButton variant="subtle" size="sm" onClick={() => shiftPeriod(-1)} aria-label="上一周期">
                            <ChevronLeft className="size-3.5" />
                        </MarketingPillButton>
                        <strong className="min-w-[126px] text-center text-sm font-semibold">{headerTitle}</strong>
                        <MarketingPillButton variant="subtle" size="sm" onClick={() => shiftPeriod(1)} aria-label="下一周期">
                            <ChevronRight className="size-3.5" />
                        </MarketingPillButton>
                        <MarketingPillButton variant="subtle" size="sm" onClick={() => setCursorDate(new Date())}>
                            今天
                        </MarketingPillButton>
                    </div>

                    <MarketingDropdown
                        compact
                        prefixIcon={<Globe className="size-3.5" />}
                        prefixLabel="时区"
                        value={timezone}
                        options={tzDropdownOptions}
                        onChange={setTimezone}
                        ariaLabel="日历时区"
                    />

                    <MarketingPillTabs
                        id="mkt-cal-view"
                        size="sm"
                        ariaLabel="日历视图切换"
                        value={viewMode}
                        onChange={setViewMode}
                        items={[
                            { key: "month", label: "月视图", icon: <CalendarIcon className="size-3" /> },
                            { key: "week", label: "周视图" },
                            { key: "list", label: "列表", icon: <List className="size-3" /> },
                        ]}
                    />

                    <MarketingPillButton
                        variant="subtle"
                        size="sm"
                        disabled={loading}
                        onClick={() => void loadCalendar()}
                        aria-label="刷新日历"
                    >
                        <RefreshCw className={`size-3.5 ${loading ? "animate-spin" : ""}`} />
                    </MarketingPillButton>
                </div>
            </div>

            {viewMode === "list" ? (
                <div className="mkt-panel">
                    {entries.length === 0 ? (
                        <div className="py-12 text-center text-xs text-[var(--mkt-muted)]">
                            当前时间段暂无排期或发布记录，切换月视图点击任意日期即可新建发布计划。
                        </div>
                    ) : (
                        <div className="flex flex-col">
                            {entries.map((entry) => (
                                <div
                                    key={entry.taskItemId}
                                    className="mkt-prow cursor-pointer justify-between"
                                    onClick={() => onJumpToTask(entry.taskId)}
                                >
                                    <div className="flex min-w-0 items-center gap-3">
                                        <PlatformBadgeIcon platform={entry.platform} size={26} />
                                        <div className="min-w-0">
                                            <div className="flex flex-wrap items-center gap-2">
                                                <strong className="truncate text-sm">{entry.title}</strong>
                                                <MarketingStatusChip
                                                    tone={stateTone(entry.calendarState)}
                                                    label={entry.calendarStateLabel}
                                                />
                                            </div>
                                            <div className="mt-0.5 text-xs text-[var(--mkt-muted)]">
                                                {entry.localDate} {entry.localTime} · {entry.platformName}
                                                {entry.accountNickname ? `（${entry.accountNickname}）` : ""} · {entry.scheduleRequirement}
                                            </div>
                                        </div>
                                    </div>
                                    {entry.requiresDeviceOnline ? <span className="mkt-badge">需助手在线预填</span> : null}
                                </div>
                            ))}
                        </div>
                    )}
                </div>
            ) : (
                /* 麦田 calendar.jpg 同款一体式细线白卡日历 */
                <div className="mkt-cal-panel">
                    <div className="mkt-cal-head">
                        {WEEKDAYS.map((wd) => (
                            <div key={wd}>{wd}</div>
                        ))}
                    </div>

                    <div className="mkt-cal-grid">
                        {gridDays.map((cell, idx) => {
                            const dayEntries = entriesByDate.get(cell.ymd) || [];
                            const isToday = cell.ymd === todayYMD;
                            const showMonthPrefix = cell.date.getDate() === 1 || idx === 0;
                            return (
                                <div
                                    key={cell.ymd}
                                    className="mkt-cal-day"
                                    data-today={isToday || undefined}
                                    data-outside={cell.outside || undefined}
                                    style={{ minHeight: viewMode === "week" ? 236 : 122 }}
                                >
                                    <div className="mkt-cal-num-row">
                                        <span className="mkt-cal-num">
                                            <span>
                                                {showMonthPrefix ? `${cell.date.getMonth() + 1}/` : ""}
                                                {cell.date.getDate()}
                                            </span>
                                            {isToday ? <span className="mkt-cal-today-pill">今天</span> : null}
                                        </span>

                                        {/* 电商模式特色：格子右上角悬停浮现快捷排期圆钮 */}
                                        <button
                                            type="button"
                                            className="mkt-cal-add-float"
                                            title={`在 ${cell.ymd} 新建定时发布计划`}
                                            aria-label={`在 ${cell.ymd} 新建定时发布计划`}
                                            onClick={() => onCreateForDate(cell.ymd)}
                                        >
                                            <Plus className="size-3.5" strokeWidth={2.4} />
                                        </button>
                                    </div>

                                    <div className="flex flex-col gap-1.5">
                                        {dayEntries.slice(0, viewMode === "week" ? 12 : 3).map((entry) => (
                                            <button
                                                key={entry.taskItemId}
                                                type="button"
                                                className="mkt-cal-entry"
                                                title={`${entry.platformName} · ${entry.calendarStateLabel} · ${entry.scheduleRequirement}`}
                                                onClick={() => onJumpToTask(entry.taskId)}
                                            >
                                                <PlatformBadgeIcon platform={entry.platform} size={22} />
                                                <div className="mkt-cal-entry-body">
                                                    <b className="mkt-cal-entry-title">{entry.title}</b>
                                                    <span className="mkt-cal-entry-sub">
                                                        <i className="mkt-cal-dot" data-state={entry.calendarState} />
                                                        <span>
                                                            {entry.localTime} · {entry.calendarStateLabel}
                                                        </span>
                                                    </span>
                                                </div>
                                            </button>
                                        ))}
                                        {viewMode === "month" && dayEntries.length > 3 ? (
                                            <span className="px-1 text-[11px] font-medium text-[var(--mkt-muted)]">
                                                +{dayEntries.length - 3} 条安排
                                            </span>
                                        ) : null}
                                    </div>
                                </div>
                            );
                        })}
                    </div>
                </div>
            )}

            {/* 麦田 calendar.jpg 底部圆点状态图例 */}
            <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="mkt-cal-legend">
                    <span>
                        <i className="mkt-cal-dot" data-state="published" />
                        已发布
                    </span>
                    <span>
                        <i className="mkt-cal-dot" data-state="platform_scheduled" />
                        已定时
                    </span>
                    <span>
                        <i className="mkt-cal-dot" data-state="waiting_confirm" />
                        等你点发布
                    </span>
                    <span>
                        <i className="mkt-cal-dot" data-state="planned" />
                        计划中
                    </span>
                    <span>
                        <i className="mkt-cal-dot" data-state="failed" />
                        异常
                    </span>
                </div>
                <span className="text-xs text-[var(--mkt-muted)]">
                    浏览器辅助定时需助手在线预填并由人工核对确认；无网页定时权限的平台仅做素材准备与提醒
                </span>
            </div>
        </div>
    );
}
