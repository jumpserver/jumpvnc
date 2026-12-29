// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once
#include <algorithm>
#include <bitset>
#include <cstddef>
#include <cstdint>
#include <cstring>

// Shared between the capture process and the RFB host. Keep the backing image
// complete even when several captures arrive before the host consumes a frame.
struct CaptureTiles {
    static constexpr int edge = 64;
    static constexpr int limit = 16384;
    static constexpr int columns = limit / edge;
    std::bitset<columns * columns> bits;

    bool add(int width, int height, int left, int top, int right, int bottom) {
        if (left < 0 || top < 0 || right <= left || bottom <= top || right > width || bottom > height ||
            width > limit || height > limit)
            return false;
        for (int y = top / edge; y <= (bottom - 1) / edge; ++y)
            for (int x = left / edge; x <= (right - 1) / edge; ++x)
                bits[y * columns + x] = true;
        return true;
    }

    // Read both ends from the current texture. Never move pixels in place across overlapping rectangles.
    bool move(int width, int height, int x, int y, int left, int top, int right, int bottom) {
        if (!add(width, height, left, top, right, bottom) ||
            x < 0 || y < 0 || x > width - (right - left) || y > height - (bottom - top)) return false;
        return add(width, height, x, y, x + (right - left), y + (bottom - top));
    }

    // Use the same clipped runs for GPU copies and framebuffer updates.
    template<class Emit>
    void runs(int width, int height, Emit emit) const {
        for (int y = 0; y < height; y += edge) {
            int start = -1;
            for (int x = 0; x < width; x += edge) {
                if (bits[(y / edge) * columns + x / edge]) {
                    if (start < 0) start = x;
                } else if (start >= 0) {
                    emit(start, y, x, std::min(y + edge, height));
                    start = -1;
                }
            }
            if (start >= 0) emit(start, y, width, std::min(y + edge, height));
        }
    }

    bool sparse(int width, int height) const {
        const auto tiles = ((width + edge - 1) / edge) * ((height + edge - 1) / edge);
        if (bits.none() || bits.count() * 2 >= size_t(tiles)) return false;
        unsigned count = 0;
        runs(width, height, [&](int, int, int, int) { ++count; });
        return count <= 64;
    }

    // The producer can have a padded pitch. The shared image and RFB buffer are packed BGRA.
    void copy(char *dst, const char *src, size_t pitch, int width, int height) const {
        runs(width, height, [&](int left, int top, int right, int bottom) {
            for (int row = top; row < bottom; ++row)
                std::memcpy(dst + (size_t(row) * width + left) * 4,
                            src + row * pitch + left * 4, (right - left) * 4);
        });
    }

    // A partial DXGI readback only contains valid pixels in the selected tiles.
    bool update(char *dst, const char *src, size_t pitch, int width, int height,
                const CaptureTiles *selected, bool first) {
        if (first) {
            bits.set();
            for (int y = 0; y < height; ++y)
                std::memcpy(dst + size_t(y) * width * 4, src + y * pitch, width * 4);
            return true;
        }
        bool changed = false;
        for (int y = 0; y < height; y += edge) {
            const int bottom = std::min(y + edge, height);
            for (int x = 0; x < width; x += edge) {
                const int index = (y / edge) * columns + x / edge;
                if (selected && !selected->bits[index]) continue;
                const auto bytes = std::min(edge, width - x) * 4;
                for (int row = y; row < bottom; ++row) {
                    auto target = dst + (size_t(row) * width + x) * 4;
                    auto source = src + row * pitch + x * 4;
                    if (!std::memcmp(target, source, bytes)) continue;
                    bits[index] = true;
                    changed = true;
                    for (; row < bottom; ++row)
                        std::memcpy(dst + (size_t(row) * width + x) * 4, src + row * pitch + x * 4, bytes);
                    break;
                }
            }
        }
        return changed;
    }
};

struct CapturePace {
    uint64_t started = 0, active = 0;
    uint32_t lastInput = 0;

    bool begin(uint64_t now, bool gdi, uint32_t input) {
        if (input != lastInput || !started) {
            lastInput = input;
            active = now;
        }
        const uint64_t idle = now - active;
        const unsigned interval = !gdi ? 16 : idle < 1000 ? 33 : idle < 3000 ? 100 : 200;
        if (started && now - started < interval) return false;
        started = now;
        return true;
    }
};
