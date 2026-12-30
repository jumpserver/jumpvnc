// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once
#include "watermark.h"
extern "C" {
#include <rfb/rfbregion.h>
}
#include <cstdlib>
#include <string>

// Private preamble from internal/vnc/watermark.go, before any Viewer bytes.
// Control connections use the same Agent check but never enter the RFB session.
static bool admitDesktopClient(rfbClientPtr cl, bool managed, unsigned count) {
    const bool full = count >= 16;
    if (!managed) return !full;
#ifdef __linux__
    char token[26];
    const char *expected = std::getenv("JUMPVNC_WATERMARK_TOKEN");
    if (!expected || rfbReadExactTimeout(cl, token, sizeof(token), 500) <= 0 ||
        std::string(token, sizeof(token)) != expected)
        return false;
#endif
    char header[7 + 26];
    if (rfbReadExactTimeout(cl, header, sizeof(header), 500) <= 0 ||
        header[0] != 'W' || header[1] != 'M')
        return false;
    const unsigned op = header[2] & 0x7f;
    if (op != 1 && op != 2) return false;
    const bool update = op == 2, styled = header[2] & 0x80;
    const unsigned opacity = (unsigned char)header[3], positionSize = (unsigned char)header[4];
    const unsigned textSize = (unsigned char)header[5] * 256u + (unsigned char)header[6];
    if (opacity > 100 || positionSize > 12 || textSize > 2048 ||
        (opacity ? !positionSize || !textSize : positionSize || textSize))
        return false;
    const std::string key(header + 7, 26);
    for (unsigned char c : key) if (c < 33 || c > 126) return false;
    const auto target = svncWatermarkClient(key);
    if (!update && (full || target)) return false;

    std::string position(positionSize, 0), text(textSize, 0);
    if (positionSize && rfbReadExactTimeout(cl, position.data(), positionSize, 500) <= 0)
        return false;
    WatermarkStyle style;
    if (styled && (!opacity || position == "core")) return false;
    if (styled || position == "core") {
        uint8_t raw[10]{};
        if (rfbReadExactTimeout(cl, reinterpret_cast<char*>(raw), styled ? 4 : sizeof(raw), 500) <= 0)
            return false;
        style = {raw[0], raw[1], raw[2], raw[3], raw[4]*256 + raw[5],
                 raw[6]*256 + raw[7], raw[8]*256 + raw[9]};
    }
    if (textSize && rfbReadExactTimeout(cl, text.data(), textSize, 500) <= 0)
        return false;
    if (update && !target) {
        rfbWriteExact(cl, "N", 1);
        return false;
    }
    if (!svncWatermarkSet(update ? target : cl, key, text, opacity, position, style))
        return false;
    if (!update) return true;

    // The event loop owns these regions. Erase old marks even on a static
    // desktop without disturbing another client's pending update or encoder.
    auto all = sraRgnCreateRect(0, 0, target->screen->width, target->screen->height);
    sraRgnOr(target->modifiedRegion, all);
    sraRgnDestroy(all);
    sraRgnMakeEmpty(target->copyRegion);
    svncH264Refresh(target);
    rfbWriteExact(cl, "Y", 1);
    return false;
}
