// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once
#include <algorithm>
#include <cstddef>
#include <cstdint>

struct VideoRect {
    int left, top, right, bottom;
    int width() const { return right - left; }
    int height() const { return bottom - top; }
    int area() const { return width() * height(); }
    const uint8_t* pixels(const uint8_t* base, size_t pitch) const {
        return base + size_t(top) * pitch + left * 4;
    }
    bool contains(VideoRect r) const {
        return left <= r.left && top <= r.top && right >= r.right && bottom >= r.bottom;
    }
    void include(VideoRect r) {
        left = std::min(left, r.left);
        top = std::min(top, r.top);
        right = std::max(right, r.right);
        bottom = std::max(bottom, r.bottom);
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
        // While the damage bounds are growing, a tighter crop would soon need another IDR.
        if (!recent_.contains(dirty)) nextReview_ = std::max(nextReview_, now + 200);
        recent_.include(dirty);
        if (!active_.contains(dirty)) {
            // A moving window can return to the previous crop before the next review.
            recent_.include(active_);
            active_ = screen_;
        }
        if (now >= nextReview_) {
            // Snap to capture tiles and avoid new keyframes for small changes of bounds.
            VideoRect r{recent_.left / 64 * 64, recent_.top / 64 * 64,
                        std::min(width, (recent_.right + 63) / 64 * 64),
                        std::min(height, (recent_.bottom + 63) / 64 * 64)};
            r.left = std::min(r.left, std::max(0, width - 64));
            r.top = std::min(r.top, std::max(0, height - 64));
            // Rebuilding an already cropped stream costs an IDR. Keep it for modest savings.
            const int threshold = active_.area() == screen_.area() ? 3 : 2;
            if (active_.contains(r) && r.area() * 4 <= active_.area() * threshold) active_ = r;
            recent_ = dirty;
            nextReview_ = now + 1000;
        }
        return active_;
    }
};
