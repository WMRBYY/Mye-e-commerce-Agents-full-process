"""Private SAM 2.1 video segmentation worker. No geometric or color-key fallback."""
from contextlib import asynccontextmanager
import json
import math
import os
from pathlib import Path
import secrets
import subprocess
import tempfile
import threading
import time
import zipfile

import cv2
import numpy as np
import torch
from fastapi import FastAPI, File, Form, Header, HTTPException, UploadFile
from fastapi.responses import FileResponse
from starlette.background import BackgroundTask

try:
    from person_model import build_person_detector
except ImportError:
    build_person_detector = None


class PersonSelectionError(ValueError):
    pass


class TrackingCancelledError(RuntimeError):
    pass


@asynccontextmanager
async def lifespan(_app: FastAPI):
    try:
        get_models()
    except Exception:
        pass
    yield


app = FastAPI(lifespan=lifespan)
lock = threading.Lock()
predictor = None
image_predictor = None
coco_detector = None
progress_lock = threading.Lock()
progress_state = {}
cancelled_ids = set()

NUM_THREADS = max(1, int(os.getenv("TARGET_THREADS", "3")))
torch.set_num_threads(NUM_THREADS)


def authorize(value: str):
    secret = os.getenv("CANVAS_TARGET_TRACKING_TOKEN", "")
    if not secret or not secrets.compare_digest(value or "", "Bearer " + secret):
        raise HTTPException(401, "unauthorized")


def check_cancelled(tracking_id: str):
    if tracking_id and tracking_id in cancelled_ids:
        raise TrackingCancelledError("tracking cancelled by newer request")


class LazyFrames:
    """Decode one frame at a time instead of holding full-video tensors in RAM."""
    def __init__(self, folder, size, device, offload):
        self.paths = sorted(Path(folder).glob("*.jpg"))
        self.size, self.device, self.offload = size, device, offload
        first = cv2.imread(str(self.paths[0]))
        if first is None:
            raise ValueError("unreadable first video frame")
        height, width = first.shape[:2]
        self.source_width, self.source_height = width, height

    def __len__(self):
        return len(self.paths)

    def __getitem__(self, index):
        image = cv2.imread(str(self.paths[index]))
        if image is None:
            raise ValueError("unreadable video frame")
        # SAM 2 normalizes prompts in source coordinates and expects a square encoder input.
        image = cv2.resize(image, (self.size, self.size), interpolation=cv2.INTER_LINEAR)
        image = cv2.cvtColor(image, cv2.COLOR_BGR2RGB)
        value = torch.from_numpy(image.copy()).permute(2, 0, 1).float() / 255.0
        value = (value - torch.tensor([0.485, 0.456, 0.406])[:, None, None]) / torch.tensor([0.229, 0.224, 0.225])[:, None, None]
        return value if self.offload else value.to(self.device)


def load_lazy(video_path, image_size, offload_video_to_cpu, compute_device=torch.device("cpu"), **kwargs):
    frames = LazyFrames(video_path, image_size, compute_device, offload_video_to_cpu)
    return frames, frames.source_height, frames.source_width


def get_models():
    global predictor, image_predictor
    if predictor is None:
        import sam2.sam2_video_predictor as module
        from sam2.sam2_video_predictor import SAM2VideoPredictor
        from sam2.sam2_image_predictor import SAM2ImagePredictor

        module.load_video_frames = load_lazy
        image_size = int(os.getenv("TARGET_IMAGE_SIZE", "384"))
        if image_size not in (384, 512, 768, 1024):
            image_size = 384
        device = os.getenv("TARGET_DEVICE", "cpu")
        predictor = SAM2VideoPredictor.from_pretrained(
            "facebook/sam2.1-hiera-tiny",
            device=device,
            apply_postprocessing=False,
            hydra_overrides_extra=[f"++model.image_size={image_size}"],
        )
        # Use native 1024px SAM 2.1 resolution for seed-frame prompt segmentation (~1.8s once per job, +155MB RAM)
        # so single-point clicks and boxes get full-resolution hierarchical object boundaries.
        seed_model = SAM2VideoPredictor.from_pretrained(
            "facebook/sam2.1-hiera-tiny",
            device=device,
            apply_postprocessing=False,
        )
        image_predictor = SAM2ImagePredictor(seed_model)
    return predictor, image_predictor


def get_coco_detector():
    global coco_detector
    if coco_detector is not None:
        return coco_detector
    if build_person_detector is None:
        return None
    checkpoint = Path(os.getenv("TARGET_PERSON_CHECKPOINT", "/opt/target-models/person.pth"))
    if not checkpoint.is_file():
        return None
    coco_detector = build_person_detector(checkpoint).to(os.getenv("TARGET_DEVICE", "cpu"))
    return coco_detector


def parse_rate(raw: str) -> float:
    raw = (raw or "").strip()
    if not raw or raw == "0/0":
        return 0.0
    if "/" in raw:
        n_s, d_s = raw.split("/", 1)
        try:
            n, d = float(n_s), float(d_s)
        except ValueError:
            return 0.0
        if d == 0 or not math.isfinite(n / d):
            return 0.0
        return round(n / d, 2)
    try:
        val = float(raw)
        return round(val, 2) if math.isfinite(val) else 0.0
    except ValueError:
        return 0.0


def probe_source_video(source: Path, requested_fps=None):
    import re
    fps = 0.0
    video_dur_ms = 0.0
    fmt_dur_ms = 0.0

    try:
        proc = subprocess.run(
            [
                "ffprobe", "-v", "error",
                "-show_entries", "stream=codec_type,width,height,avg_frame_rate,r_frame_rate,duration:format=duration",
                "-of", "json", str(source),
            ],
            capture_output=True, text=True, check=True, timeout=30,
        )
        doc = json.loads(proc.stdout)
        for stream in doc.get("streams", []):
            if stream.get("codec_type") != "video":
                continue
            fps = parse_rate(stream.get("avg_frame_rate", ""))
            if fps <= 0:
                fps = parse_rate(stream.get("r_frame_rate", ""))
            try:
                sd = float(stream.get("duration") or 0)
                if math.isfinite(sd) and sd > 0:
                    video_dur_ms = sd * 1000.0
            except (TypeError, ValueError):
                pass
            break
        try:
            fd = float((doc.get("format") or {}).get("duration") or 0)
            if math.isfinite(fd) and fd > 0:
                fmt_dur_ms = fd * 1000.0
        except (TypeError, ValueError):
            pass
    except (FileNotFoundError, subprocess.SubprocessError, ValueError):
        pass

    if fps <= 0 or fmt_dur_ms <= 0:
        try:
            info = subprocess.run(
                ["ffmpeg", "-hide_banner", "-nostdin", "-i", str(source)],
                capture_output=True, text=True, timeout=20,
            ).stderr
            m_dur = re.search(r"Duration:\s*(\d+):(\d+):(\d+(?:\.\d+)?)", info)
            if m_dur:
                h_d, m_d, s_d = int(m_dur.group(1)), int(m_dur.group(2)), float(m_dur.group(3))
                fmt_dur_ms = max(fmt_dur_ms, (h_d * 3600 + m_d * 60 + s_d) * 1000.0)
            if fps <= 0:
                m_fps = re.search(r"Stream\s+#\d+:\d+.*?Video:.*?(?:,\s*|\s)(\d+(?:\.\d+)?)\s*fps\b", info)
                if m_fps:
                    val = float(m_fps.group(1))
                    if 0 < val <= 120:
                        fps = round(val, 2)
        except (FileNotFoundError, subprocess.SubprocessError, ValueError):
            pass

    cap = cv2.VideoCapture(str(source))
    cv_fps = cap.get(cv2.CAP_PROP_FPS)
    cv_cnt = cap.get(cv2.CAP_PROP_FRAME_COUNT)
    cap.release()
    if fps <= 0 and cv_fps and math.isfinite(cv_fps) and 0 < cv_fps <= 120:
        fps = round(float(cv_fps), 2)
    if cv_fps and math.isfinite(cv_fps) and cv_fps > 0 and cv_cnt and math.isfinite(cv_cnt) and cv_cnt > 0:
        video_dur_ms = max(video_dur_ms, float(cv_cnt) / float(cv_fps) * 1000.0)

    if requested_fps is not None:
        try:
            rf = float(requested_fps)
            if 0 < rf <= 120 and (fps <= 0 or abs(rf - fps) <= 0.6):
                fps = rf
        except (TypeError, ValueError):
            pass

    max_dur_ms = max(video_dur_ms, fmt_dur_ms)
    return fps, max_dur_ms


def detect_coco_guidance(rgb_image: np.ndarray, kind: str, px: float, py: float):
    """Use local COCO Faster R-CNN weights when available to disambiguate overlapping people or common products."""
    detector = get_coco_detector()
    if detector is None:
        return None, []
    h, w = rgb_image.shape[:2]
    diag = math.hypot(w, h) + 1e-6
    tensor = torch.from_numpy(rgb_image.copy()).permute(2, 0, 1).float() / 255.0
    out = detector([tensor.to(os.getenv("TARGET_DEVICE", "cpu"))])[0]
    boxes = out["boxes"].cpu().tolist()
    scores = out["scores"].cpu().tolist()
    labels = out["labels"].cpu().tolist()

    pad_x, pad_y = w * 0.015, h * 0.015
    if kind == "person":
        hits = []
        others = []
        for box, score, label in zip(boxes, scores, labels):
            x1, y1, x2, y2 = [float(v) for v in box]
            if not all(math.isfinite(v) for v in (x1, y1, x2, y2, float(score))):
                continue
            if int(label) != 1 or float(score) < 0.42 or x2 <= x1 + 4 or y2 <= y1 + 4:
                continue
            b = [max(0.0, x1), max(0.0, y1), min(float(w), x2), min(float(h), y2)]
            if b[0] - pad_x <= px <= b[2] + pad_x and b[1] - pad_y <= py <= b[3] + pad_y:
                area = (b[2] - b[0]) * (b[3] - b[1])
                cx, cy = 0.5 * (b[0] + b[2]), 0.5 * (b[1] + b[3])
                dist = math.hypot(px - cx, py - cy) / diag
                rank = area * (1.0 + 1.5 * dist) / max(0.35, float(score))
                hits.append((rank, b))
            else:
                others.append(b)
        if not hits:
            return None, []
        hits.sort(key=lambda item: item[0])
        chosen = hits[0][1]
        neg_points = []
        for _, other in hits[1:]:
            ocx, ocy = 0.5 * (other[0] + other[2]), 0.5 * (other[1] + other[3])
            if not (chosen[0] <= ocx <= chosen[2] and chosen[1] <= ocy <= chosen[3]):
                neg_points.append([ocx, ocy])
        return np.array(chosen, dtype=np.float32), neg_points[:3]

    # Product click: only use a non-person COCO object box if confidence is high and click is clearly inside.
    frame_area = float(w * h)
    product_hits = []
    for box, score, label in zip(boxes, scores, labels):
        x1, y1, x2, y2 = [float(v) for v in box]
        if not all(math.isfinite(v) for v in (x1, y1, x2, y2, float(score))):
            continue
        # Exclude person (1) and dining table (67) so clicking an item on a table never selects the whole table.
        if int(label) in (1, 67) or float(score) < 0.74 or x2 <= x1 + 6 or y2 <= y1 + 6:
            continue
        b = [max(0.0, x1), max(0.0, y1), min(float(w), x2), min(float(h), y2)]
        area_ratio = ((b[2] - b[0]) * (b[3] - b[1])) / frame_area
        if not (0.003 <= area_ratio <= 0.68):
            continue
        if b[0] <= px <= b[2] and b[1] <= py <= b[3]:
            cx, cy = 0.5 * (b[0] + b[2]), 0.5 * (b[1] + b[3])
            dist = math.hypot(px - cx, py - cy) / diag
            product_hits.append((area_ratio * (1.0 + dist) / float(score), b))
    if len(product_hits) == 1:
        return np.array(product_hits[0][1], dtype=np.float32), []
    return None, []


def clean_binary_mask(mask_u8: np.ndarray, anchor_xy=None, confine_box=None) -> np.ndarray:
    """Seal hairline cracks, remove disconnected background specks, and fill interior holes."""
    h, w = mask_u8.shape[:2]
    binary = (mask_u8 > 127).astype(np.uint8) * 255
    if confine_box is not None:
        x1, y1, x2, y2 = confine_box
        pad_w = max(4, int(round((x2 - x1) * 0.04)))
        pad_h = max(4, int(round((y2 - y1) * 0.04)))
        cx1, cy1 = max(0, int(math.floor(x1)) - pad_w), max(0, int(math.floor(y1)) - pad_h)
        cx2, cy2 = min(w, int(math.ceil(x2)) + pad_w), min(h, int(math.ceil(y2)) + pad_h)
        gate = np.zeros_like(binary)
        gate[cy1:cy2, cx1:cx2] = 255
        binary = cv2.bitwise_and(binary, gate)

    if cv2.countNonZero(binary) == 0:
        return binary

    k_close = cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (5, 5))
    binary = cv2.morphologyEx(binary, cv2.MORPH_CLOSE, k_close)

    num_labels, labels, stats, centroids = cv2.connectedComponentsWithStats(binary, connectivity=8)
    if num_labels <= 1:
        return np.zeros_like(binary)

    areas = stats[1:, cv2.CC_STAT_AREA]
    max_area = int(areas.max())
    if max_area < 8:
        return np.zeros_like(binary)

    anchor_label = -1
    if anchor_xy is not None:
        ax = min(w - 1, max(0, int(round(anchor_xy[0]))))
        ay = min(h - 1, max(0, int(round(anchor_xy[1]))))
        if labels[ay, ax] > 0:
            anchor_label = int(labels[ay, ax])

    keep = np.zeros_like(binary)
    primary_idx = (anchor_label - 1) if anchor_label > 0 else int(np.argmax(areas))
    px1 = stats[primary_idx + 1, cv2.CC_STAT_LEFT]
    py1 = stats[primary_idx + 1, cv2.CC_STAT_TOP]
    px2 = px1 + stats[primary_idx + 1, cv2.CC_STAT_WIDTH]
    py2 = py1 + stats[primary_idx + 1, cv2.CC_STAT_HEIGHT]
    margin = max(12, int(round(min(w, h) * 0.06)))

    for comp_id in range(1, num_labels):
        area = int(stats[comp_id, cv2.CC_STAT_AREA])
        if comp_id == primary_idx + 1:
            keep[labels == comp_id] = 255
            continue
        if area < max(16, int(max_area * 0.035)):
            continue
        cx, cy = centroids[comp_id]
        near_primary = (px1 - margin <= cx <= px2 + margin) and (py1 - margin <= cy <= py2 + margin)
        if near_primary or area >= int(max_area * 0.22):
            keep[labels == comp_id] = 255

    # Fill enclosed interior holes (logos, text, screen icons, specular spots) up to 30% of target area.
    target_area = cv2.countNonZero(keep)
    if target_area > 0:
        padded = np.zeros((h + 2, w + 2), dtype=np.uint8)
        padded[1:h + 1, 1:w + 1] = keep
        inv = cv2.bitwise_not(padded)
        ff_mask = np.zeros((h + 4, w + 4), dtype=np.uint8)
        cv2.floodFill(inv, ff_mask, (0, 0), 0)
        holes = inv[1:h + 1, 1:w + 1]
        if cv2.countNonZero(holes) > 0:
            h_num, h_labels, h_stats, _ = cv2.connectedComponentsWithStats(holes, connectivity=8)
            for hid in range(1, h_num):
                if int(h_stats[hid, cv2.CC_STAT_AREA]) <= max(64, int(target_area * 0.35)):
                    keep[h_labels == hid] = 255

    return keep


def zoom_refine_roi(img_pred, rgb: np.ndarray, chosen_u8: np.ndarray, anchor_xy=None, user_box=None) -> np.ndarray:
    """High-resolution local ROI zoom pass: focuses the 384px SAM 2.1 encoder on the object's local region (~800-1400px effective precision in ~0.35s)."""
    h, w = rgb.shape[:2]
    nz_roi = cv2.findNonZero(chosen_u8)
    if nz_roi is None:
        return chosen_u8
    bx, by, bw, bh = cv2.boundingRect(nz_roi)
    if not (8 <= bw < w * 0.62 and 8 <= bh < h * 0.62):
        return chosen_u8
    pad_x = max(16, int(round(bw * 0.45)))
    pad_y = max(16, int(round(bh * 0.45)))
    rx1, ry1 = max(0, bx - pad_x), max(0, by - pad_y)
    rx2, ry2 = min(w, bx + bw + pad_x), min(h, by + bh + pad_y)
    if rx2 - rx1 < 32 or ry2 - ry1 < 32:
        return chosen_u8
    roi_rgb = rgb[ry1:ry2, rx1:rx2]
    img_pred.set_image(roi_rgb)
    if user_box is not None:
        roi_box = np.array([
            max(0.0, user_box[0] - rx1),
            max(0.0, user_box[1] - ry1),
            min(float(rx2 - rx1), user_box[2] - rx1),
            min(float(ry2 - ry1), user_box[3] - ry1),
        ], dtype=np.float32)
    else:
        roi_box = np.array([bx - rx1, by - ry1, bx + bw - rx1, by + bh - ry1], dtype=np.float32)
    roi_pts = None
    roi_lbl = None
    if anchor_xy is not None:
        roi_pts = np.array([[anchor_xy[0] - rx1, anchor_xy[1] - ry1]], dtype=np.float32)
        roi_lbl = np.array([1], dtype=np.int32)
    roi_masks, roi_ious, _ = img_pred.predict(
        point_coords=roi_pts,
        point_labels=roi_lbl,
        box=roi_box,
        multimask_output=True,
    )
    roi_best = int(np.argmax(roi_ious))
    full_roi = np.zeros((h, w), dtype=np.uint8)
    full_roi[ry1:ry2, rx1:rx2] = (roi_masks[roi_best] > 0).astype(np.uint8) * 255
    gate_box = user_box if user_box is not None else [bx - 6, by - 6, bx + bw + 6, by + bh + 6]
    roi_clean = clean_binary_mask(full_roi, anchor_xy=anchor_xy, confine_box=gate_box)
    orig_cnt = max(1, cv2.countNonZero(chosen_u8))
    new_cnt = cv2.countNonZero(roi_clean)
    if 0.45 * orig_cnt <= new_cnt <= 1.85 * orig_cnt:
        return roi_clean
    return chosen_u8


def segment_seed_frame(img_pred, image_path: Path, prompt: dict, kind: str) -> np.ndarray:
    """Produce a complete, hole-free object mask on a prompted frame using hierarchical multimask + iterative refinement."""
    bgr = cv2.imread(str(image_path))
    if bgr is None:
        raise ValueError("unreadable seed frame")
    rgb = cv2.cvtColor(bgr, cv2.COLOR_BGR2RGB)
    h, w = rgb.shape[:2]
    frame_area = float(h * w)
    img_pred.set_image(rgb)

    if "box" in prompt and prompt["box"]:
        b = prompt["box"]
        box = np.array([b["x"] * w, b["y"] * h, (b["x"] + b["w"]) * w, (b["y"] + b["h"]) * h], dtype=np.float32)
        masks, ious, low_res = img_pred.predict(box=box, multimask_output=True)
        best = int(np.argmax(ious))
        # Second-pass refinement using low-res mask logits + user box
        refined, _, _ = img_pred.predict(
            box=box,
            mask_input=low_res[best][None, :, :],
            multimask_output=False,
        )
        raw_u8 = (refined[0] > 0).astype(np.uint8) * 255
        cleaned = clean_binary_mask(raw_u8, confine_box=box)
        if cv2.countNonZero(cleaned) < 12:
            cleaned = clean_binary_mask((masks[best] > 0).astype(np.uint8) * 255, confine_box=box)
        return cleaned

    p = prompt["point"]
    px, py = float(p["x"]) * w, float(p["y"]) * h
    coco_box, neg_pts = detect_coco_guidance(rgb, kind, px, py)

    pts = [[px, py]] + neg_pts
    lbls = [1] + [0] * len(neg_pts)
    point_coords = np.array(pts, dtype=np.float32)
    point_labels = np.array(lbls, dtype=np.int32)

    masks, ious, low_res = img_pred.predict(
        point_coords=point_coords,
        point_labels=point_labels,
        box=coco_box,
        multimask_output=True,
    )

    ix, iy = min(w - 1, max(0, int(round(px)))), min(h - 1, max(0, int(round(py))))
    valid = []
    for idx in range(len(masks)):
        m = masks[idx] > 0
        area_ratio = float(m.sum()) / frame_area
        if not (0.0003 <= area_ratio <= 0.84):
            continue
        patch = m[max(0, iy - 4):min(h, iy + 5), max(0, ix - 4):min(w, ix + 5)]
        covers_click = bool(patch.any())
        valid.append((idx, float(ious[idx]), area_ratio, covers_click))

    if not valid:
        best = int(np.argmax(ious))
    else:
        covering = [v for v in valid if v[3]] or valid
        covering.sort(key=lambda item: item[1], reverse=True)
        best, best_iou, best_area, _ = covering[0]
        # Whole-object promotion: when a click lands on a small print, logo, icon, or button (<4% area),
        # promote a coherent whole-garment / whole-product mask that cleanly contains the clicked detail.
        if best_area < 0.040 and coco_box is None:
            best_m = masks[best] > 0
            best_pixels = max(1, int(best_m.sum()))
            for cand_idx, cand_iou, cand_area, _ in sorted(covering[1:], key=lambda item: item[2], reverse=True):
                if not (0.022 <= cand_area <= 0.58 and cand_area >= best_area * 1.25):
                    continue
                if cand_iou < max(0.28, best_iou - 0.22):
                    continue
                cand_m = masks[cand_idx] > 0
                containment = float((best_m & cand_m).sum()) / best_pixels
                if containment >= 0.75:
                    best, best_iou, best_area = cand_idx, cand_iou, cand_area
                    break

    chosen_u8 = clean_binary_mask((masks[best] > 0).astype(np.uint8) * 255, anchor_xy=(px, py), confine_box=coco_box)
    nz = cv2.findNonZero(chosen_u8)
    if nz is not None:
        bx, by, bw, bh = cv2.boundingRect(nz)
        pad_x, pad_y = max(3.0, bw * 0.03), max(3.0, bh * 0.03)
        ref_box = np.array([max(0.0, bx - pad_x), max(0.0, by - pad_y), min(float(w), bx + bw + pad_x), min(float(h), by + bh + pad_y)], dtype=np.float32)
        refined, _, _ = img_pred.predict(
            point_coords=point_coords,
            point_labels=point_labels,
            box=ref_box,
            mask_input=low_res[best][None, :, :],
            multimask_output=False,
        )
        ref_clean = clean_binary_mask((refined[0] > 0).astype(np.uint8) * 255, anchor_xy=(px, py), confine_box=ref_box)
        if cv2.countNonZero(ref_clean) >= 12:
            chosen_u8 = ref_clean

    return chosen_u8


def build_adaptive_keyframes(paths, prompt_indices):
    """Detect shot boundaries and select motion-adaptive keyframes so SAM 2.1 runs at 512px in ~25s without ever optical-flowing across cuts."""
    n = len(paths)
    if n <= 36:
        return list(range(n))

    thumbs = []
    for p in paths:
        im = cv2.imread(str(p), cv2.IMREAD_GRAYSCALE)
        thumbs.append(cv2.resize(im, (64, 64), interpolation=cv2.INTER_AREA).astype(np.float32))
    diffs = [0.0]
    for i in range(1, n):
        diffs.append(float(np.mean(np.abs(thumbs[i] - thumbs[i - 1]))))

    med = float(np.median(diffs[1:])) if n > 2 else 4.0
    cut_thresh = max(24.0, min(48.0, med * 3.4))

    shots = []
    s_start = 0
    for i in range(1, n):
        if diffs[i] >= cut_thresh:
            shots.append((s_start, i - 1))
            s_start = i
    shots.append((s_start, n - 1))

    mandatory = {0, n - 1, *prompt_indices}
    for a, b in shots:
        mandatory.add(a)
        mandatory.add(b)

    target_total = min(n, max(16, min(44, int(round(10 + n / 24.0)))))
    budget = max(0, target_total - len(mandatory))
    if budget > 0:
        weights = []
        for a, b in shots:
            span = max(0, b - a)
            motion = sum(diffs[a + 1:b + 1]) + span * 1.5
            weights.append(motion if span > 1 else 0.0)
        total_w = sum(weights) + 1e-6
        for (a, b), w_s in zip(shots, weights):
            span = b - a
            if span <= 1 or w_s <= 0:
                continue
            k_shot = max(int(span // 14), int(round(budget * w_s / total_w)))
            if k_shot <= 0:
                continue
            # Sample uniformly in cumulative motion + base drift across [a, b]
            cum = [0.0]
            for idx in range(a + 1, b + 1):
                cum.append(cum[-1] + diffs[idx] + 2.0)
            total_c = cum[-1]
            if total_c <= 0:
                continue
            for step in range(1, k_shot + 1):
                goal = total_c * step / (k_shot + 1)
                pos = int(np.searchsorted(cum, goal))
                mandatory.add(min(b, max(a, a + pos)))

    # Enforce maximum gap of 18 frames within any shot
    keys = sorted(mandatory)
    cut_starts = {a for a, _ in shots}
    filled = [keys[0]]
    for nxt in keys[1:]:
        prev = filled[-1]
        if nxt - prev > 18 and nxt not in cut_starts:
            parts = math.ceil((nxt - prev) / 16)
            for s in range(1, parts):
                filled.append(prev + round((nxt - prev) * s / parts))
        filled.append(nxt)
    return sorted(set(filled))


def warp_probability(prob: np.ndarray, flow: np.ndarray, grid_x: np.ndarray, grid_y: np.ndarray) -> np.ndarray:
    map_x = (grid_x + flow[:, :, 0]).astype(np.float32)
    map_y = (grid_y + flow[:, :, 1]).astype(np.float32)
    return cv2.remap(prob, map_x, map_y, interpolation=cv2.INTER_LINEAR, borderMode=cv2.BORDER_CONSTANT, borderValue=0.0)


def prune_state(state, index):
    for outputs in [state.get("output_dict", {}), *state.get("output_dict_per_obj", {}).values()]:
        bucket = outputs.get("non_cond_frame_outputs", {})
        for key in list(bucket):
            if abs(key - index) > 12:
                del bucket[key]


def contours(mask):
    shapes, _ = cv2.findContours(mask, cv2.RETR_EXTERNAL, cv2.CHAIN_APPROX_SIMPLE)
    h, w = mask.shape
    polygons = []
    for shape in sorted(shapes, key=cv2.contourArea, reverse=True)[:32]:
        if cv2.contourArea(shape) < 8:
            continue
        shape = cv2.approxPolyDP(shape, 0.8, True).reshape(-1, 2)
        if len(shape) > 512:
            shape = shape[::math.ceil(len(shape) / 512)]
        if len(shape) >= 3:
            polygons.append([[round(float(x) / w, 5), round(float(y) / h, 5)] for x, y in shape])
    points = cv2.findNonZero(mask)
    box = None
    if points is not None and polygons:
        x, y, bw, bh = cv2.boundingRect(points)
        box = dict(x=x / w, y=y / h, w=bw / w, h=bh / h)
    return polygons, box


def render_preview(image_path: Path, mask: np.ndarray, out_path: Path):
    image = cv2.imread(str(image_path))
    if image is None:
        return False
    tint = image.copy()
    tint[mask > 0] = [74, 163, 22]
    blended = cv2.addWeighted(image, 0.62, tint, 0.38, 0)
    edges, _ = cv2.findContours(mask, cv2.RETR_EXTERNAL, cv2.CHAIN_APPROX_SIMPLE)
    cv2.drawContours(blended, edges, -1, (94, 224, 38), 2, lineType=cv2.LINE_AA)
    cv2.imwrite(str(out_path), blended, [int(cv2.IMWRITE_JPEG_QUALITY), 92])
    return True


def process(source: Path, request: dict, root: Path, report=lambda **values: None, tracking_id: str = ""):
    started = time.monotonic()
    start, end = int(request["startMs"]), int(request["endMs"])
    fps, max_dur_ms = probe_source_video(source, request.get("fps"))
    if not (0 < fps <= 120) or not (0 < end - start <= 120500) or start < 0 or end > max_dur_ms + 600:
        raise ValueError(f"invalid source duration or frame rate (fps={fps}, end={end}, max={max_dur_ms:.1f})")

    check_cancelled(tracking_id)
    report(phase="extracting", progress=5)
    frames = root / "frames"
    frames.mkdir()
    masks = root / "masks"
    masks.mkdir()

    clip_sec = (end - start) / 1000.0
    vf = f"tpad=stop_mode=clone:stop_duration=0.6,fps={fps},scale=768:768:force_original_aspect_ratio=decrease"
    subprocess.run(
        [
            "ffmpeg", "-v", "error", "-threads", "2",
            "-ss", f"{start / 1000.0:.4f}", "-i", str(source),
            "-vf", vf, "-t", f"{clip_sec:.4f}",
            "-q:v", "2", "-start_number", "0", str(frames / "%06d.jpg"),
        ],
        check=True, timeout=120,
    )
    paths = sorted(frames.glob("*.jpg"))
    # Trim any excess padded tail frame so every frame timestamp strictly satisfies Go's validateTargetFrames bounds.
    max_frame_ms = end + int(1000.0 / fps)
    while len(paths) > 1 and (
        round(start + (len(paths) - 1) * 1000.0 / fps) >= max_frame_ms
        or (len(paths) * 1000.0 / fps - (end - start)) > 1000.0 / fps
    ):
        paths[-1].unlink(missing_ok=True)
        paths.pop()

    if not paths or len(paths) > 14401:
        raise ValueError("invalid frame count")

    first_img = cv2.imread(str(paths[0]))
    if first_img is None:
        raise ValueError("unreadable extracted video frame")
    h, w = first_img.shape[:2]

    report(phase="loading", progress=8, totalFrames=len(paths), processedFrames=0)
    engine, img_pred = get_models()
    prompts = request["prompts"]
    kind = request.get("kind", "product")

    prompt_indices = []
    prompt_by_idx = {}
    for prompt in prompts:
        idx = max(0, min(len(paths) - 1, round((prompt["frameMs"] - start) * fps / 1000.0)))
        prompt_indices.append(idx)
        prompt_by_idx[idx] = prompt

    keyframes = build_adaptive_keyframes(paths, prompt_indices)
    orig_to_k = {orig_idx: k_pos for k_pos, orig_idx in enumerate(keyframes)}
    kf_dir = root / "keyframes"
    kf_dir.mkdir()
    for k_pos, orig_idx in enumerate(keyframes):
        dst = kf_dir / f"{k_pos:06d}.jpg"
        try:
            os.link(paths[orig_idx], dst)
        except OSError:
            dst.write_bytes(paths[orig_idx].read_bytes())

    key_probs = {}
    seed_masks = {}
    primary_seed_idx = prompt_indices[-1]

    with torch.inference_mode():
        check_cancelled(tracking_id)
        report(phase="segmenting", progress=10)
        for orig_idx, prompt in prompt_by_idx.items():
            check_cancelled(tracking_id)
            seed_u8 = segment_seed_frame(img_pred, paths[orig_idx], prompt, kind)
            seed_polygons, seed_box = contours(seed_u8)
            if not seed_box:
                raise PersonSelectionError("target_not_found")
            seed_masks[orig_idx] = seed_u8
            report(
                phase="segmenting",
                progress=12,
                frame=dict(frameMs=round(start + orig_idx * 1000.0 / fps), polygons=seed_polygons, box=seed_box),
            )

        state = engine.init_state(str(kf_dir), offload_video_to_cpu=True, offload_state_to_cpu=True)
        for orig_idx, seed_u8 in seed_masks.items():
            engine.add_new_mask(inference_state=state, frame_idx=orig_to_k[orig_idx], obj_id=1, mask=(seed_u8 > 127))

        first_seed_k = min(orig_to_k[idx] for idx in seed_masks)
        done_k = 0
        for reverse in (False, True):
            if reverse and first_seed_k == 0:
                continue
            for k_pos, _, logits in engine.propagate_in_video(state, start_frame_idx=first_seed_k, reverse=reverse):
                check_cancelled(tracking_id)
                if time.monotonic() - started > 1100:
                    raise TimeoutError("tracking exceeded time budget")
                orig_idx = keyframes[k_pos]
                if orig_idx in key_probs and reverse:
                    prune_state(state, k_pos)
                    continue
                prob_small = torch.sigmoid(logits[0, 0]).cpu().numpy().astype(np.float32)
                prob = cv2.resize(prob_small, (w, h), interpolation=cv2.INTER_LINEAR)
                if orig_idx in seed_masks:
                    prob = 0.75 * (seed_masks[orig_idx].astype(np.float32) / 255.0) + 0.25 * prob
                key_probs[orig_idx] = prob
                done_k += 1
                approx_done = min(len(paths), int(round(done_k * len(paths) / max(1, len(keyframes)))))
                mask_u8 = clean_binary_mask((prob >= 0.5).astype(np.uint8) * 255)
                kp_poly, kp_box = contours(mask_u8)
                kp_rec = dict(frameMs=round(start + orig_idx * 1000.0 / fps), polygons=kp_poly)
                if kp_box:
                    kp_rec["box"] = kp_box
                report(
                    phase="tracking",
                    progress=12 + int(66 * done_k / max(1, len(keyframes))),
                    processedFrames=min(approx_done, len(paths) - 1),
                    frame=kp_rec,
                )
                prune_state(state, k_pos)
        del state

    # Dense bidirectional DIS optical-flow probability warping within each same-shot keyframe span
    dis = cv2.DISOpticalFlow_create(cv2.DISOPTICAL_FLOW_PRESET_FAST)
    grid_x, grid_y = np.meshgrid(np.arange(w, dtype=np.float32), np.arange(h, dtype=np.float32))
    results = {}
    preview_done = False

    def finalize_frame(idx: int, prob_map: np.ndarray):
        nonlocal preview_done
        if idx in seed_masks:
            mask_u8 = seed_masks[idx]
        else:
            mask_u8 = clean_binary_mask((prob_map >= 0.5).astype(np.uint8) * 255)
        cv2.imwrite(str(masks / f"{idx:06d}.png"), mask_u8)
        polygons, box = contours(mask_u8)
        rec = dict(frameMs=round(start + idx * 1000.0 / fps), polygons=polygons)
        if box:
            rec["box"] = box
            if idx == primary_seed_idx or (not preview_done and idx in seed_masks):
                if render_preview(paths[idx], mask_u8, root / "preview.jpg"):
                    preview_done = True
        results[idx] = rec

    for seg_i, i0 in enumerate(keyframes):
        check_cancelled(tracking_id)
        finalize_frame(i0, key_probs[i0])
        if seg_i + 1 >= len(keyframes):
            break
        i1 = keyframes[seg_i + 1]
        gap = i1 - i0
        if gap <= 1:
            continue
        p0, p1 = key_probs[i0], key_probs[i1]
        if float(p0.max()) < 0.18 and float(p1.max()) < 0.18:
            empty = np.zeros((h, w), dtype=np.float32)
            for t in range(i0 + 1, i1):
                finalize_frame(t, empty)
            continue

        span_grays = [cv2.imread(str(paths[t]), cv2.IMREAD_GRAYSCALE) for t in range(i0, i1 + 1)]
        fwd = [None] * (gap + 1)
        bwd = [None] * (gap + 1)
        fwd[0] = p0
        bwd[gap] = p1
        for step in range(1, gap):
            flow_f = dis.calc(span_grays[step], span_grays[step - 1], None)
            fwd[step] = warp_probability(fwd[step - 1], flow_f, grid_x, grid_y)
        for step in range(gap - 1, 0, -1):
            flow_b = dis.calc(span_grays[step], span_grays[step + 1], None)
            bwd[step] = warp_probability(bwd[step + 1], flow_b, grid_x, grid_y)

        for step in range(1, gap):
            alpha = step / float(gap)
            w_b = 0.5 - 0.5 * math.cos(math.pi * alpha)
            blended = (1.0 - w_b) * fwd[step] + w_b * bwd[step]
            finalize_frame(i0 + step, blended)

        report(
            phase="tracking",
            progress=78 + int(16 * len(results) / len(paths)),
            processedFrames=len(results),
        )

    if not preview_done:
        for idx in sorted(results):
            if results[idx].get("box"):
                m_u8 = cv2.imread(str(masks / f"{idx:06d}.png"), cv2.IMREAD_GRAYSCALE)
                if m_u8 is not None and render_preview(paths[idx], m_u8, root / "preview.jpg"):
                    preview_done = True
                    break

    if len(results) != len(paths) or not preview_done:
        raise ValueError("target not found or incomplete propagation")

    report(phase="saving", progress=95, processedFrames=len(paths))
    subprocess.run(
        [
            "ffmpeg", "-v", "error", "-framerate", str(fps),
            "-i", str(masks / "%06d.png"),
            "-vf", "pad=ceil(iw/2)*2:ceil(ih/2)*2",
            "-c:v", "libx264", "-threads", "2", "-preset", "fast",
            "-crf", "0", "-pix_fmt", "yuv420p", "-movflags", "+faststart",
            str(root / "mask.mp4"),
        ],
        check=True, timeout=120,
    )
    (root / "result.json").write_text(
        json.dumps(dict(fps=fps, frames=[results[i] for i in sorted(results)])),
        encoding="utf-8",
    )
    output = root / "result.zip"
    with zipfile.ZipFile(output, "w", zipfile.ZIP_DEFLATED) as archive:
        for name in ("result.json", "mask.mp4", "preview.jpg"):
            archive.write(root / name, name)
    return output


@app.get("/progress/{tracking_id}")
def progress(tracking_id: str, authorization: str = Header(default="")):
    authorize(authorization)
    with progress_lock:
        value = progress_state.get(tracking_id)
        if value is None:
            raise HTTPException(404, "tracking not active")
        snapshot = dict(value)
        snapshot["frames"] = [value["frames"][key] for key in sorted(value["frames"])]
        return snapshot


@app.post("/cancel/{tracking_id}")
def cancel(tracking_id: str, authorization: str = Header(default="")):
    authorize(authorization)
    if tracking_id and len(tracking_id) <= 80:
        cancelled_ids.add(tracking_id)
    return {"cancelled": True}


@app.get("/health")
def health(authorization: str = Header(default="")):
    authorize(authorization)
    return {"ready": predictor is not None, "device": os.getenv("TARGET_DEVICE", "cpu")}


@app.post("/track")
def track(
    video: UploadFile = File(...),
    input: str = Form(...),
    authorization: str = Header(default=""),
    x_tracking_id: str = Header(default=""),
):
    authorize(authorization)
    tracking_id = x_tracking_id.strip() if x_tracking_id else ("anon-" + secrets.token_hex(8))
    if len(tracking_id) > 80 or not all(c.isalnum() or c in "-_" for c in tracking_id):
        raise HTTPException(400, "invalid tracking id")
    if not lock.acquire(timeout=15.0):
        raise HTTPException(429, "worker busy")
    directory = None

    def report(**values):
        with progress_lock:
            state = progress_state.get(tracking_id)
            if state is None:
                return
            frame = values.pop("frame", None)
            if frame is not None:
                state["frames"][frame["frameMs"]] = frame
            preview_frame = values.pop("previewFrame", None)
            if preview_frame is not None:
                state["frames"][preview_frame["frameMs"]] = preview_frame
            state.update(values)

    cancelled_ids.discard(tracking_id)
    with progress_lock:
        progress_state.clear()
        progress_state[tracking_id] = dict(phase="preparing", progress=5, processedFrames=0, totalFrames=0, frames={})
    try:
        directory = tempfile.TemporaryDirectory(prefix="target-")
        root = Path(directory.name)
        request = json.loads(input)
        if len(request.get("prompts", [])) not in range(1, 9):
            raise ValueError("invalid prompts")
        source = root / "source.mp4"
        total = 0
        with source.open("wb") as out:
            while chunk := video.file.read(1024 * 1024):
                total += len(chunk)
                if total > 1024 * 1024 * 1024:
                    raise ValueError("source too large")
                out.write(chunk)
        output = process(source, request, root, report, tracking_id)
        return FileResponse(output, media_type="application/zip", background=BackgroundTask(directory.cleanup))
    except TrackingCancelledError as error:
        if directory is not None:
            directory.cleanup()
        raise HTTPException(499, str(error)) from error
    except PersonSelectionError as error:
        if directory is not None:
            directory.cleanup()
        raise HTTPException(422, str(error)) from error
    except Exception:
        if directory is not None:
            directory.cleanup()
        raise
    finally:
        cancelled_ids.discard(tracking_id)
        with progress_lock:
            progress_state.pop(tracking_id, None)
        lock.release()
