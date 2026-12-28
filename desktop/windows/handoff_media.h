// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once
#include <cstddef>
#include <cstdint>
#include <type_traits>
#include "cursor_pixels.h"

constexpr std::size_t clipboardLimit = 1024 * 1024;

struct DesktopCursor {
    int x, y;
    CursorPresentation presentation;
    bool changed;
    struct {
        unsigned short width, height, xhot, yhot;
        unsigned char pixels[256 * 256 * 4], alpha[256 * 256];
        char mask[256 * 256];
    } shape;

    void transferTo(DesktopCursor &next) {
        next.x = x;
        next.y = y;
        next.presentation = presentation;
        if (changed) {
            next.shape = shape;
            next.changed = true;
            changed = false;
        }
    }
};

struct HandoffMedia {
    DesktopCursor cursor;
    bool audioWanted, audioReady;
    int32_t audioStatus;
    uint32_t audioSize;
    char audio[44100 * 4 / 5]; // Same 200 ms cap as the WASAPI queue.
    bool utf8, clipboardActive, clipboardReady;
    uint64_t writeDeadline;
    uint32_t writeSize, readSize;
    char toDesktop[clipboardLimit];
    wchar_t fromDesktop[clipboardLimit];
};
static_assert(std::is_trivial_v<HandoffMedia> && std::is_standard_layout_v<HandoffMedia>);
