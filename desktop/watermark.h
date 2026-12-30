// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once
#include <rfb/rfb.h>

#ifdef __cplusplus
#include <string>
struct WatermarkStyle {
    uint8_t red = 255, green = 255, blue = 255;
    int fontSize = 0, cellWidth = 0, cellHeight = 0, angle = 0;
};
rfbClientPtr svncWatermarkClient(const std::string& key);
bool svncWatermarkSet(rfbClientPtr cl, const std::string& key, const std::string& text,
                      unsigned opacity, const std::string& position, const WatermarkStyle& style = {});
void svncWatermarkDetach(rfbClientPtr cl);
extern "C" {
#endif
rfbBool svncWatermarkEnabled(rfbClientPtr cl);
rfbBool svncWatermarkPaint(rfbClientPtr cl, int x, int y, int w, int h);
void svncWatermarkRestore(void);
#ifdef __cplusplus
}
#endif
