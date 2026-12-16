import { describe, expect, test } from "bun:test";
import { remoteAssetToPickerItem } from "@/components/assets/asset-library-picker-modal";
import type { Asset } from "@/stores/use-asset-store";

const base = { title: "远端素材", coverUrl: "", tags: [], createdAt: "2026-10-01T00:00:00Z", updatedAt: "2026-10-01T00:00:00Z" };
const image: Asset = { ...base, id: "remote-image", kind: "image", data: { dataUrl: "https://example.com/image.png", width: 1280, height: 720, bytes: 1024, mimeType: "image/png" } };

describe("creation remote library", () => {
    test("other callers still reject uncached assets unless they accept remote records", () => {
        expect(remoteAssetToPickerItem(image, undefined, false).disabledReason).toBe("此素材不适用于当前操作");
        const known = { ...remoteAssetToPickerItem(image, undefined, true), disabledReason: "素材不可用" };
        expect(remoteAssetToPickerItem(image, known, true).disabledReason).toBe("素材不可用");
    });

    test("explicit disabled reason is preserved when remote records are accepted", () => {
        expect(remoteAssetToPickerItem(image, undefined, true, "图片创作仅支持参考图").disabledReason).toBe("图片创作仅支持参考图");
        expect(remoteAssetToPickerItem(image, undefined, true).disabledReason).toBeUndefined();
    });
});
