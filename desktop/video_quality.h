// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once

/* SetEncodings: offer JQ + Mbps + fps before encoding 50. */
static inline int svncValidVideoQuality(unsigned encoding) {
    unsigned mbps = (encoding >> 8) & 255;
    unsigned fps = encoding & 255;
    return (encoding >> 16) == 0x4a51 &&
           (mbps == 3 || mbps == 6 || mbps == 8 || mbps == 14) &&
           (fps == 15 || fps == 30 || fps == 60);
}
