// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once
#include <cstdint>

namespace svnc {
// Physical pixels relative to the top-left of the shared framebuffer.
struct Monitor {
    uint32_t id;
    int x, y, width, height;

    bool operator==(const Monitor &other) const {
        return id == other.id && x == other.x && y == other.y &&
               width == other.width && height == other.height;
    }
};
}
