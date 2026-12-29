// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once
#include "../video_region.h"

// NV12 shares chroma across 2x2 pixels. Unknown bounds require a full refresh.
// The encoder always owns an even-sized image and submits the entire buffer.
inline void updateNV12(uint8_t* nv12, const uint8_t* bgra, size_t pitch,
                       int width, int height, VideoRect dirty) {
    const VideoRect full{0, 0, width, height};
    if (!full.contains(dirty) || dirty.left >= dirty.right || dirty.top >= dirty.bottom) dirty = full;
    dirty.left &= ~1;
    dirty.top &= ~1;
    dirty.right = (dirty.right + 1) & ~1;
    dirty.bottom = (dirty.bottom + 1) & ~1;
    auto clip = [](int value) { return static_cast<uint8_t>(std::clamp(value, 0, 255)); };
    // BT.601 limited-range NV12. Chroma averages all four source pixels.
    for (int y = dirty.top; y < dirty.bottom; y += 2) {
        for (int x = dirty.left; x < dirty.right; x += 2) {
            int r = 0, g = 0, b = 0;
            for (unsigned dy = 0; dy < 2; ++dy) {
                const uint8_t* p = bgra + (y + dy) * pitch + x * 4;
                for (unsigned dx = 0; dx < 2; ++dx, p += 4) {
                    nv12[static_cast<size_t>(y + dy) * width + x + dx] =
                        clip(((66 * p[2] + 129 * p[1] + 25 * p[0] + 128) >> 8) + 16);
                    r += p[2]; g += p[1]; b += p[0];
                }
            }
            size_t uv = static_cast<size_t>(width) * height + (y / 2) * width + x;
            nv12[uv] = clip(((-38 * r - 74 * g + 112 * b + 512) >> 10) + 128);
            nv12[uv + 1] = clip(((112 * r - 94 * g - 18 * b + 512) >> 10) + 128);
        }
    }
}
