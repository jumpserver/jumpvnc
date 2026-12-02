// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once
#include <algorithm>
#include <cstdint>

struct VideoRect {
    int left, top, right, bottom;
    int width() const { return right - left; }
    int height() const { return bottom - top; }
    int area() const { return width() * height(); }
    bool contains(VideoRect r) const {
        return left <= r.left && top <= r.top && right >= r.right && bottom >= r.bottom;
    }
};

// Keep one inter-frame stream. Moving windows and full refreshes must include every dirty pixel.
class VideoRegion {
    VideoRect screen_{}, active_{}, recent_{};
    uint64_t nextReview_ = 0;
public:
    VideoRect select(int width, int height, VideoRect dirty, uint64_t now) {
        if (width != screen_.width() || height != screen_.height()) {
            screen_ = active_ = {0, 0, width, height};
            recent_ = dirty;
            nextReview_ = now + 1000;
            return active_;
        }
        recent_ = {std::min(recent_.left, dirty.left), std::min(recent_.top, dirty.top),
                   std::max(recent_.right, dirty.right), std::max(recent_.bottom, dirty.bottom)};
        if (!active_.contains(dirty)) active_ = screen_;
        if (now >= nextReview_) {
            // Snap to capture tiles and avoid new keyframes for small changes of bounds.
            VideoRect r{recent_.left / 64 * 64, recent_.top / 64 * 64,
                        std::min(width, (recent_.right + 63) / 64 * 64),
                        std::min(height, (recent_.bottom + 63) / 64 * 64)};
            r.left = std::min(r.left, std::max(0, width - 64));
            r.top = std::min(r.top, std::max(0, height - 64));
            if (active_.contains(r) && r.area() * 4 <= active_.area() * 3) active_ = r;
            recent_ = dirty;
            nextReview_ = now + 1000;
        }
        return active_;
    }
};
