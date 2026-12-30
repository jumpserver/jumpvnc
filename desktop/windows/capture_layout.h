// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once
#include "../monitor.h"
#include <algorithm>
#include <iterator>

// Sent with the first frame of each capture generation. No Win32 handles cross sessions.
struct CaptureLayout {
    int left = 0, top = 0, width = 0, height = 0;
    unsigned count = 0;
    svnc::Monitor screens[32]{};

    bool add(svnc::Monitor m, bool primary) {
        if (!m.id || count == std::size(screens) || m.width <= 0 || m.height <= 0 ||
            m.x < left || m.y < top || int64_t(m.x) - left + m.width > width ||
            int64_t(m.y) - top + m.height > height) return false;
        m.x -= left;
        m.y -= top;
        for (unsigned i = 0; i < count; ++i)
            if (screens[i].id == m.id) return false;
        screens[count] = m;
        if (primary) std::swap(screens[0], screens[count]);
        ++count;
        return true;
    }

    bool operator==(const CaptureLayout &other) const {
        return left == other.left && top == other.top && width == other.width &&
               height == other.height && count == other.count &&
               std::equal(screens, screens + count, other.screens);
    }
};

// SendInput maps 65536 units to the virtual desktop. Aim at the centre of each pixel.
inline int absolutePointer(int local, int origin, int virtualOrigin, int extent) {
    const auto offset = int64_t(local) + origin - virtualOrigin;
    if (offset < 0 || offset >= extent) return -1;
    return int((offset * 65536 + 32768) / extent);
}
