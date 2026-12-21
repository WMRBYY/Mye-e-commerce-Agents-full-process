import { modelCapabilityConfigFor } from "@/lib/model-capabilities";
import { modelDisplayName, selectableModelsByCapability } from "@/stores/use-config-store";
import type { EcommerceVideoState } from "./use-ecommerce-video";

export type VoiceBindingModelOption = {
    model: string;
    label: string;
    maxAudios: number;
};

const PREFERRED_VOICE_PATTERNS = [
    /cc-sd2\.5/i,
    /seedance.*2\.5/i,
    /cc-sd2\.6/i,
    /sd-2-c/i,
    /wan.*3/i,
    /seedance.*2\.0/i,
];

/** Picks the best available system video model that accepts character reference audio. */
export function findBestVoiceBindingVideoModel(state: Pick<EcommerceVideoState, "config" | "systemModel">): VoiceBindingModelOption | null {
    const candidates = selectableModelsByCapability(state.config, "video")
        .filter((model) => state.systemModel(model))
        .map((model) => ({
            model,
            label: modelDisplayName(state.config, model) || model,
            maxAudios: Math.max(0, modelCapabilityConfigFor(state.config, model).video?.references.maxAudios || 0),
        }))
        .filter((item) => item.maxAudios > 0);
    if (!candidates.length) return null;

    const rank = (item: VoiceBindingModelOption) => {
        const multiTier = item.maxAudios >= 2 ? 0 : 100;
        const idx = PREFERRED_VOICE_PATTERNS.findIndex((re) => re.test(item.model) || re.test(item.label));
        return multiTier + (idx >= 0 ? idx : 50);
    };
    candidates.sort((a, b) => rank(a) - rank(b) || b.maxAudios - a.maxAudios);
    return candidates[0];
}
