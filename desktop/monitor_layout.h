// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once
#include "monitor.h"
#include <rfb/rfb.h>
#include <vector>

namespace svnc {
// Call before rfbNewFramebuffer. ServerInit precedes SetEncodings, so only
// classify a client as unable to resize after its first framebuffer request.
inline void prepareFramebufferResize(rfbScreenInfoPtr screen) {
    auto it = rfbGetClientIterator(screen);
    while (auto cl = rfbClientIteratorNext(it)) {
        if (cl->state != rfbClientRec::RFB_NORMAL || cl->useNewFBSize) continue;
        if (rfbStatGetMessageCountRcvd(cl, rfbFramebufferUpdateRequest)) {
            rfbCloseClient(cl);
            continue;
        }
        cl->newFBSizePending = TRUE;
        cl->clientFramebufferUpdateRequestHook = [](rfbClientPtr client, rfbFramebufferUpdateRequestMsg *) {
            client->clientFramebufferUpdateRequestHook = nullptr;
            if (!client->useNewFBSize) rfbCloseClient(client);
        };
    }
    rfbReleaseClientIterator(it);
}

// Each backend process owns one framebuffer, updated on its RFB event thread.
// Screen 0 in the list is the primary. ID zero denotes an unknown layout.
inline void setMonitorLayout(rfbScreenInfoPtr screen, const std::vector<Monitor> &monitors) {
    static std::vector<Monitor> layout;
    bool valid = !monitors.empty() && monitors.size() <= 32;
    for (size_t i = 0; valid && i < monitors.size(); ++i) {
        const auto &m = monitors[i];
        valid = m.id && m.x >= 0 && m.y >= 0 && m.width > 0 && m.height > 0 &&
                m.x <= screen->width - m.width && m.y <= screen->height - m.height;
        for (size_t j = 0; j < i; ++j)
            if (monitors[j].id == m.id) valid = false;
    }
    // SetScale clients receive a scaled framebuffer, not the physical monitor coordinates.
    auto count = [](rfbClientPtr cl) -> int {
        return layout.empty() || cl->scaledScreen != cl->screen ? 1 : static_cast<int>(layout.size());
    };
    if (screen->numberOfExtDesktopScreensHook == count &&
        (valid ? monitors == layout : layout.empty())) return;
    if (valid) layout = monitors;
    else layout.clear();
    screen->numberOfExtDesktopScreensHook = count;
    screen->getExtDesktopScreenHook = [](int i, rfbExtDesktopScreen *out, rfbClientPtr cl) -> rfbBool {
        if (layout.empty() || cl->scaledScreen != cl->screen) {
            if (i != 0) return FALSE;
            *out = {0, 0, 0, uint16_t(cl->scaledScreen->width), uint16_t(cl->scaledScreen->height), 0};
            return TRUE;
        }
        if (i < 0 || static_cast<size_t>(i) >= layout.size()) return FALSE;
        const auto &m = layout[i];
        *out = {m.id, uint16_t(m.x), uint16_t(m.y), uint16_t(m.width), uint16_t(m.height), 0};
        return TRUE;
    };
    // A plug/unplug or a rearrangement can leave the framebuffer size unchanged.
    auto it = rfbGetClientIterator(screen);
    while (auto cl = rfbClientIteratorNext(it))
        if (cl->useExtDesktopSize) cl->newFBSizePending = TRUE;
    rfbReleaseClientIterator(it);
}
}
