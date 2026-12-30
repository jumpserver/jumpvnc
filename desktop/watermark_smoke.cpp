// SPDX-License-Identifier: GPL-2.0-or-later
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <winsock2.h>
#endif
#include "watermark.h"
#include <algorithm>
#include <cstdio>
#include <vector>

#define CHECK(expr) do { if (!(expr)) { std::fprintf(stderr, "%d: %s\n", __LINE__, #expr); return 1; } } while (false)

int main() {
    static rfbClientRec alice{}, bob{};
    rfbScreenInfo screen{};
    screen.width = 960;
    screen.height = 540;
    screen.bitsPerPixel = 32;
    screen.paddedWidthInBytes = screen.width * 4 + 16;
    std::vector<char> pixels(screen.height * screen.paddedWidthInBytes, 90);
    const auto clean = pixels;
    screen.frameBuffer = pixels.data();
    alice.screen = bob.screen = alice.scaledScreen = bob.scaledScreen = &screen;
    CHECK(!svncWatermarkEnabled(&alice));
    CHECK(!svncWatermarkSet(&alice, "A", "1\n2\n3\n4\n5\n6\n7\n8\n9", 20, "tile"));
    CHECK(!svncWatermarkSet(&alice, "A", "bad", 20, "center"));
    CHECK(!svncWatermarkSet(&alice, "A", "bad", 101, "tile"));
    CHECK(!svncWatermarkSet(&alice, "A", "bad\xff", 20, "tile"));
    CHECK(!svncWatermarkSet(&alice, "A", "   ", 30, "tile"));
    const auto label = u8"\u738b\u745e\u4e1c (alice)\nJV-WIN-10-R \u00b7 2026-12-29 16:00";
    CHECK(svncWatermarkSet(&alice, "A", label, 25, "tile"));
    CHECK(svncWatermarkEnabled(&alice) && !svncWatermarkEnabled(&bob));
    CHECK(svncWatermarkSet(&bob, "B", "bob", 35, "bottom-right"));
    CHECK(svncWatermarkPaint(&alice, 0, 0, screen.width, screen.height));
    const auto full = pixels;
    CHECK(full != clean);
    svncWatermarkRestore();
    CHECK(pixels == clean);
    // A compressed dirty rect must match the same portion of a full update.
    alice.preferredEncoding = rfbEncodingTight;
    CHECK(svncWatermarkPaint(&alice, 81, 39, 407, 220));
    CHECK(pixels != clean && pixels != full);
    for (int y = 0; y < screen.height; ++y) {
        for (int x = 0; x < screen.paddedWidthInBytes; ++x) {
            const int i = y * screen.paddedWidthInBytes + x;
            const bool dirty = x / 4 >= 81 && x / 4 < 488 && y >= 39 && y < 259;
            CHECK(pixels[i] == (dirty ? full[i] : clean[i]));
            if (x % 4 == 3 || x >= screen.width * 4) CHECK(full[i] == clean[i]);
        }
    }
    svncWatermarkRestore();
    CHECK(pixels == clean);
    // A video keyframe can include pixels outside the triggering dirty rect.
    alice.preferredEncoding = 50;
    CHECK(svncWatermarkPaint(&alice, 0, 0, 1, 1));
    CHECK(pixels == full);
    svncWatermarkRestore();
    CHECK(pixels == clean);
    CHECK(svncWatermarkPaint(&bob, 0, 0, screen.width, screen.height));
    CHECK(pixels != clean && pixels != full);
    for (int i = 0; i < int(pixels.size()); ++i)
        if (pixels[i] != clean[i])
            CHECK(i / screen.paddedWidthInBytes > 400 && i % screen.paddedWidthInBytes / 4 > 800);
    svncWatermarkRestore();
    CHECK(pixels == clean);

    rfbScreenInfo scaled{};
    scaled.width = 321;
    scaled.height = 201;
    scaled.bitsPerPixel = 32;
    scaled.paddedWidthInBytes = scaled.width * 4;
    std::vector<char> smaller(scaled.height * scaled.paddedWidthInBytes, 0);
    const auto blank = smaller;
    scaled.frameBuffer = smaller.data();
    alice.scaledScreen = &scaled;
    alice.preferredEncoding = rfbEncodingZRLE;
    CHECK(svncWatermarkPaint(&alice, 0, 0, scaled.width, scaled.height));
    CHECK(smaller != blank && pixels == clean);
    svncWatermarkRestore();
    CHECK(smaller == blank);
    scaled.bitsPerPixel = 16;
    CHECK(!svncWatermarkPaint(&alice, 0, 0, scaled.width, scaled.height));
    svncWatermarkRestore();
    CHECK(smaller == blank && pixels == clean);
    alice.scaledScreen = &screen;
    CHECK(svncWatermarkClient("A") == &alice && !svncWatermarkClient("unknown"));
    CHECK(!svncWatermarkSet(&alice, "A", "invalid", 0, "tile"));
    CHECK(svncWatermarkPaint(&alice, 0, 0, screen.width, screen.height));
    CHECK(pixels == full);
    svncWatermarkRestore();
    CHECK(svncWatermarkSet(&alice, "A", "", 0, ""));
    CHECK(!svncWatermarkEnabled(&alice) && svncWatermarkClient("A") == &alice);
    CHECK(svncWatermarkSet(&alice, "A", "updated", 80, "bottom-left"));
    CHECK(svncWatermarkPaint(&alice, 0, 0, screen.width, screen.height));
    CHECK(pixels != full && pixels != clean);
    svncWatermarkRestore();
    CHECK(svncWatermarkEnabled(&bob));

    // Check the same client's color-only and size-only edits, including a
    // light outline on a dark blue fill and a return to the original default.
    CHECK(svncWatermarkSet(&alice, "A", label, 25, "tile", {255, 255, 255, 16}));
    CHECK(svncWatermarkPaint(&alice, 0, 0, screen.width, screen.height));
    CHECK(pixels == full);
    svncWatermarkRestore();
    int previousRight = 0;
    for (int size : {0, 48}) {
        CHECK(svncWatermarkSet(&alice, "A", "Alice", 100, "top-left", {0, 0, 255, size}));
        CHECK(svncWatermarkPaint(&alice, 0, 0, screen.width, screen.height));
        bool blue = false, outline = false;
        int right = 0;
        for (int i = 0; i < int(pixels.size()); i += 4) {
            if (pixels[i] == clean[i] && pixels[i+2] == clean[i+2]) continue;
            const auto b = uint8_t(pixels[i]), r = uint8_t(pixels[i+2]);
            CHECK(b >= r && pixels[i+1] == pixels[i+2]);
            blue |= b > r;
            outline |= b == r && r > 90;
            right = std::max(right, i % screen.paddedWidthInBytes / 4);
        }
        CHECK(blue && outline && right > previousRight);
        previousRight = right;
        svncWatermarkRestore();
        CHECK(pixels == clean);
    }
    CHECK(!svncWatermarkSet(&alice, "A", "bad", 100, "tile", {0, 0, 0, 101}));
    CHECK(svncWatermarkSet(&alice, "A", "A", 1, "tile", {0, 0, 0, 1}));
    CHECK(svncWatermarkSet(&alice, "A", std::string(128, 'W'), 50, "tile", {1, 2, 3, 100}));
    const std::string fields = u8"\u6d4b\u8bd5\u684c\u9762\n\u738b (alice)\n"
        "2001:0db8:1234:5678:9abc:def0:1234:5678\n2001:0db8:8765:4321:fedc:ba98:7654:3210\n"
        "JV-WIN-10-R\nABCDEFGHIJ\n2026-12-29 16:00\n2026-12-29 16:";
    CHECK(svncWatermarkSet(&alice, "A", fields + "01", 50, "tile", {1, 2, 3, 100}));
    CHECK(svncWatermarkPaint(&alice, 0, 0, screen.width, screen.height));
    const auto previousMinute = pixels;
    svncWatermarkRestore();
    CHECK(svncWatermarkSet(&alice, "A", fields + "02", 50, "tile", {1, 2, 3, 100}));
    CHECK(svncWatermarkPaint(&alice, 0, 0, screen.width, screen.height));
    CHECK(pixels != previousMinute && pixels != clean);
    svncWatermarkRestore();
    CHECK(svncWatermarkSet(&alice, "A", label, 25, "tile"));
    CHECK(svncWatermarkPaint(&alice, 0, 0, screen.width, screen.height));
    CHECK(pixels == full);
    svncWatermarkRestore();

    WatermarkStyle style{255, 0, 0, 20, 240, 180, 0};
    CHECK(!svncWatermarkSet(&alice, "A", "invalid", 50, "core"));
    CHECK(!svncWatermarkSet(&alice, "A", "1\n2\n3\n4\n5\n6\n7\n8\n9", 50, "core", style));
    CHECK(!svncWatermarkSet(&alice, "A", std::string(2049, 'x'), 50, "core", style));
    CHECK(svncWatermarkSet(&alice, "A", "Alice\nAsset\nTeam", 50, "core", style));
    CHECK(svncWatermarkPaint(&alice, 0, 0, screen.width, screen.height));
    int colored = 0;
    for (int y = 0; y < screen.height; ++y) for (int x = 0; x < screen.width; ++x) {
        const int i = y * screen.paddedWidthInBytes + x * 4;
        const int first = (y % style.cellHeight) * screen.paddedWidthInBytes + x % style.cellWidth * 4;
        for (int k = 0; k < 4; ++k) CHECK(pixels[i + k] == pixels[first + k]);
        CHECK(pixels[i] == pixels[i + 1] && pixels[i] <= 90 && pixels[i] >= 45);
        CHECK(pixels[i + 3] == 90);
        if ((unsigned char)pixels[i + 2] > 90) {
            ++colored;
            CHECK((unsigned char)pixels[i + 2] <= 173);
        }
    }
    CHECK(colored > 0);
    svncWatermarkRestore();
    CHECK(pixels == clean);
    for (int angle : {45, 90, 135, 180, 225, 270, 315, 359}) {
        style.angle = angle;
        CHECK(svncWatermarkSet(&alice, "A", "1\n2\n3\n4\n5\n6\n7\n8", 80, "core", style));
        CHECK(svncWatermarkPaint(&alice, 0, 0, screen.width, screen.height));
        CHECK(pixels != clean);
        svncWatermarkRestore();
        CHECK(pixels == clean);
    }
    style.angle = 360;
    CHECK(!svncWatermarkSet(&alice, "A", "bad", 50, "core", style));
    style = {0, 255, 64, 1, 200, 200, 0};
    CHECK(svncWatermarkSet(&alice, "A", "A", 1, "core", style));
    CHECK(svncWatermarkSet(&alice, "A", std::string(2048, 'W'), 80, "core", style));
    style = {0, 255, 64, 100, 1, 1, 315};
    CHECK(svncWatermarkSet(&alice, "A", "Tiny", 80, "core", style));
    CHECK(svncWatermarkPaint(&alice, 0, 0, screen.width, screen.height));
    CHECK(pixels != clean);
    svncWatermarkRestore();
    CHECK(pixels == clean);
    svncWatermarkDetach(&alice);
    CHECK(!svncWatermarkClient("A"));
    svncWatermarkDetach(&bob);
    CHECK(!svncWatermarkEnabled(&alice) && !svncWatermarkEnabled(&bob));
    // A missing character in a display name still leaves the username readable.
    CHECK(svncWatermarkSet(&bob, "B", u8"\u0378 (bob)", 20, "top-left"));
    CHECK(svncWatermarkPaint(&bob, 0, 0, screen.width, screen.height));
    CHECK(pixels != clean);
    svncWatermarkRestore();
    svncWatermarkDetach(&bob);
    return 0;
}
