import type { CreationAttachment } from "./creation-assets";

/** A single explicit send from the short-drama composer; consumed before submission. */
export type CreationLaunch = {
    id: string;
    userId: string;
    mode: "image" | "video";
    prompt: string;
    model: string;
    ratio: string;
    resolution: string;
    seconds?: number;
    count?: string;
    quality?: string;
    imageParameters?: string;
    transparentBackground?: string;
    attachments: CreationAttachment[];
};
