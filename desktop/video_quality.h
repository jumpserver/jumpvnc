// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once

/* Advertise the 1 Mbps tier only in negotiated JumpVNC frame flags. */
#define SVNC_VIDEO_LOW_BITRATE 0x1000u

/* SetEncodings: offer JQ + Mbps + fps before encoding 50. */
static inline int svncValidVideoQuality(unsigned encoding) {
    unsigned mbps = (encoding >> 8) & 255;
    unsigned fps = encoding & 255;
    return (encoding >> 16) == 0x4a51 &&
           (mbps == 1 || mbps == 3 || mbps == 6 || mbps == 8 || mbps == 14) &&
           (fps == 15 || fps == 30 || fps == 60);
}
