// SPDX-License-Identifier: GPL-2.0-or-later
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <winsock2.h>
#include <windows.h>
#else
#include <pango/pangocairo.h>
#endif
#include "watermark.h"
#include <algorithm>
#include <cmath>
#include <cstring>
#include <map>
#include <new>
#include <vector>

namespace {
struct Mask {
    int width = 0, height = 0;
    std::vector<uint8_t> alpha;

    bool oversized = false;

    bool init(int w, int h) {
        oversized = w > 32768 || h > 4096 || int64_t(w + 3) * h > 8 * 1024 * 1024;
        if (w <= 0 || h <= 0 || oversized) return false;
        width = (w + 3) & ~3; // Cairo A8 scanlines are 4-byte aligned.
        height = h;
        try {
            alpha.resize(size_t(width) * height);
        } catch (const std::bad_alloc&) {
            return false;
        }
        return true;
    }
};

// Rasterize once per size into an off-screen mask, never the visible desktop.
bool render(const std::string& text, int size, bool core, Mask& mask) {
#ifdef _WIN32
    std::wstring wide(text.size(), 0);
    const int count = MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, text.data(),
                                           int(text.size()), wide.data(), int(wide.size()));
    if (!count) return false;
    HDC dc = CreateCompatibleDC(nullptr);
    if (!dc) return false;
    HFONT font = CreateFontW(-size, 0, 0, 0, core ? FW_NORMAL : FW_SEMIBOLD, FALSE, FALSE, FALSE, DEFAULT_CHARSET,
                             OUT_DEFAULT_PRECIS, CLIP_DEFAULT_PRECIS, ANTIALIASED_QUALITY,
                             DEFAULT_PITCH, L"Segoe UI");
    HBITMAP bitmap = nullptr;
    RECT box{};
    bool ok = false;
    if (font && SelectObject(dc, font) && DrawTextW(dc, wide.data(), count, &box, DT_NOPREFIX | DT_CALCRECT) &&
        mask.init(box.right - box.left + 4, box.bottom - box.top + 4)) {
        BITMAPINFO info{};
        info.bmiHeader.biSize = sizeof(BITMAPINFOHEADER);
        info.bmiHeader.biWidth = mask.width;
        info.bmiHeader.biHeight = -mask.height;
        info.bmiHeader.biPlanes = 1;
        info.bmiHeader.biBitCount = 32;
        void *pixels = nullptr;
        bitmap = CreateDIBSection(dc, &info, DIB_RGB_COLORS, &pixels, nullptr, 0);
        if (bitmap && SelectObject(dc, bitmap)) {
            std::memset(pixels, 0, mask.alpha.size() * 4);
            SetBkMode(dc, TRANSPARENT);
            SetTextColor(dc, RGB(255, 255, 255));
            box = {2, 2, mask.width - 2, mask.height - 2};
            ok = DrawTextW(dc, wide.data(), count, &box, DT_NOPREFIX | DT_CENTER) && GdiFlush();
            for (size_t i = 0; i < mask.alpha.size(); ++i)
                mask.alpha[i] = static_cast<uint8_t*>(pixels)[i * 4 + 1];
        }
    }
    DeleteDC(dc);
    if (bitmap) DeleteObject(bitmap);
    if (font) DeleteObject(font);
    return ok;
#else
    if (!g_utf8_validate(text.data(), text.size(), nullptr)) return false;
    auto *context = pango_font_map_create_context(pango_cairo_font_map_get_default());
    auto *layout = pango_layout_new(context);
    g_object_unref(context);
    auto *font = pango_font_description_from_string(core ? "Sans" : "Sans Semi-Bold");
    pango_font_description_set_absolute_size(font, size * PANGO_SCALE);
    pango_layout_set_font_description(layout, font);
    pango_font_description_free(font);
    pango_layout_set_alignment(layout, PANGO_ALIGN_CENTER);
    pango_layout_set_text(layout, text.data(), int(text.size()));
    PangoRectangle ink;
    pango_layout_get_pixel_extents(layout, &ink, nullptr);
    // Keep the readable account and asset when a display name has an uncommon
    // glyph. Pango uses the system fallback fonts, then a hex box for that glyph.
    bool ok = pango_layout_get_unknown_glyphs_count(layout) < pango_layout_get_character_count(layout) &&
              mask.init(ink.width + 4, ink.height + 4);
    if (ok) {
        auto *surface = cairo_image_surface_create_for_data(mask.alpha.data(), CAIRO_FORMAT_A8,
                                                            mask.width, mask.height, mask.width);
        auto *cr = cairo_create(surface);
        cairo_move_to(cr, 2 - ink.x, 2 - ink.y);
        pango_cairo_show_layout(cr, layout);
        cairo_surface_flush(surface);
        ok = cairo_status(cr) == CAIRO_STATUS_SUCCESS && cairo_surface_status(surface) == CAIRO_STATUS_SUCCESS;
        cairo_destroy(cr);
        cairo_surface_destroy(surface);
    }
    g_object_unref(layout);
    return ok;
#endif
}

struct Ink {
    uint16_t x, y;
    uint8_t keep, bgr[3];
};

struct Watermark {
    std::string key, text, position;
    unsigned opacity;
    WatermarkStyle style;
    int width = 0, height = 0;
    int badgeWidth = 0, badgeHeight = 0;
    std::vector<Ink> ink;
    std::vector<std::pair<int,int>> badges;

    bool layout(int w, int h) {
        if (w < 3 || h < 3 || w > 65535 || h > 65535) return false;
        if (width == w && height == h && !ink.empty()) return true;
        const bool tile = position == "tile", core = position == "core";
        const int size = style.fontSize ? style.fontSize : std::clamp(std::min(w, h) / 62, 16, 32);
        // Sample at 2x, reducing only the intermediate bitmap for very long templates.
        Mask mask;
        int sample = std::max(8, size * 2);
        while (!render(text, sample, core, mask)) {
            if (!mask.oversized || sample <= 1) return false;
            sample /= 2;
        }
        const double angle = core ? style.angle * (std::acos(-1.0) / 180.0) : tile ? 0.38 : 0.0;
        const double c = std::cos(angle), s = std::sin(angle);
        const double bw = mask.width * std::abs(c) + mask.height * std::abs(s);
        const double bh = mask.height * std::abs(c) + mask.width * std::abs(s);
        const double minX = std::min(0., mask.width * c) + std::min(0., mask.height * s);
        const double minY = std::min(0., -mask.width * s) + std::min(0., mask.height * c);
        const int margin = core ? 0 : std::min({size, w/12, h/12});
        int stepX = core ? std::min(w, std::max(32, style.cellWidth)) : w - 2 * margin;
        int stepY = core ? std::min(h, std::max(32, style.cellHeight)) : h - 2 * margin;
        double scale = std::min({double(size)/sample, (stepX-2)/bw, (stepY-2)/bh});
        // Limit a single rotated Core mask to roughly one megapixel.
        scale = std::min(scale, core ? std::sqrt(1048576.0 / (bw * bh)) : 1280.0 / bw);
        if (scale <= 0) return false;
        badgeWidth = std::min(stepX, int(std::ceil(bw * scale)) + 2);
        badgeHeight = std::min(stepY, int(std::ceil(bh * scale)) + 2);
        std::vector<uint8_t> fill(badgeWidth * badgeHeight);
        if (scale * sample < 2) {
            // A long line can be thinner than the sampling grid. Project its
            // ink forward so a valid, very small template never vanishes.
            for (int y = 0; y < mask.height; ++y) for (int x = 0; x < mask.width; ++x) {
                const auto alpha = mask.alpha[y * mask.width + x];
                if (!alpha) continue;
                const int u = std::clamp(1 + int(((x+.5)*c + (y+.5)*s - minX) * scale), 1, badgeWidth - 2);
                const int v = std::clamp(1 + int(((y+.5)*c - (x+.5)*s - minY) * scale), 1, badgeHeight - 2);
                auto &dest = fill[v * badgeWidth + u];
                dest = std::max(dest, alpha);
            }
        } else {
            for (int y = 1; y < badgeHeight-1; ++y) for (int x = 1; x < badgeWidth-1; ++x) {
                unsigned sum = 0;
                for (double dy : {0.25, 0.75}) for (double dx : {0.25, 0.75}) {
                    const double u = (x + dx - 1) / scale + minX, v = (y + dy - 1) / scale + minY;
                    const int sx = int(u*c - v*s), sy = int(u*s + v*c);
                    if (sx >= 0 && sx < mask.width && sy >= 0 && sy < mask.height)
                        sum += mask.alpha[sy * mask.width + sx];
                }
                fill[y * badgeWidth + x] = (sum + 2) / 4;
            }
        }
        ink.clear();
        // Use a light outline for dark local colors. Core specifies the fill only.
        const bool lightEdge = 299*style.red + 587*style.green + 114*style.blue < 128000;
        for (int y = 0; y < badgeHeight; ++y) for (int x = 0; x < badgeWidth; ++x) {
            const int i = y * badgeWidth + x;
            unsigned fillAlpha = (fill[i] * opacity + 50) / 100;
            if (core && fill[i]) fillAlpha = std::max(1u, fillAlpha);
            unsigned alpha = fillAlpha;
            if (!core) {
                uint8_t edge = 0;
                for (int v = std::max(0, y-1); v <= std::min(y+1, badgeHeight-1); ++v)
                    for (int u = std::max(0, x-1); u <= std::min(x+1, badgeWidth-1); ++u)
                        edge = std::max(edge, fill[v * badgeWidth + u]);
                alpha = (edge * opacity + 50) / 100;
            }
            if (!alpha) continue;
            const unsigned outline = lightEdge ? alpha - fillAlpha : 0;
            auto mix = [=](uint8_t value) { return uint8_t(outline + (value * fillAlpha + 127) / 255); };
            ink.push_back({uint16_t(x), uint16_t(y), uint8_t(255 - alpha),
                           {mix(style.blue), mix(style.green), mix(style.red)}});
        }
        if (ink.empty()) return false;
        badges.clear();
        if (core) {
            // Bound per-frame work and the reversible pixel backup for extreme settings.
            for (;;) {
                const size_t count = size_t((w + stepX - 1) / stepX) * ((h + stepY - 1) / stepY);
                if (count <= 4096 && count * ink.size() <= 4 * 1024 * 1024) break;
                if (count == 1) return false;
                stepX = std::min(w, stepX * 2);
                stepY = std::min(h, stepY * 2);
            }
            for (int y = (stepY - badgeHeight)/2; y < h; y += stepY)
                for (int x = (stepX - badgeWidth)/2; x < w; x += stepX)
                    badges.emplace_back(x, y);
        } else if (tile) {
            // Small custom fonts must not multiply the number of tiles per frame.
            const int spacing = std::max(16, size);
            const int cols = std::max(1, w / std::max(spacing * 22, badgeWidth + 3 * spacing));
            const int rows = std::max(1, h / std::max(spacing * 12, badgeHeight + 3 * spacing));
            for (int j = 0; j < rows; ++j) for (int i = 0; i < cols; ++i)
                badges.emplace_back(((2*i+1)*w/cols - badgeWidth)/2, ((2*j+1)*h/rows - badgeHeight)/2);
        } else {
            badges.emplace_back(position.find("left") != std::string::npos ? margin : w - margin - badgeWidth,
                                position.find("top") == 0 ? margin : h - margin - badgeHeight);
        }
        width = w;
        height = h;
        return true;
    }
};

// Both backends run the capture and all client encoders on one event loop.
std::map<rfbClientPtr, Watermark> clients;
struct Backup { uint32_t offset, pixel; };
std::vector<Backup> backup;
uint8_t *buffer;
}

rfbClientPtr svncWatermarkClient(const std::string& key) {
    for (const auto &[cl, mark] : clients)
        if (mark.key == key) return cl;
    return nullptr;
}

bool svncWatermarkSet(rfbClientPtr cl, const std::string& key, const std::string& text,
                      unsigned opacity, const std::string& position, const WatermarkStyle& style) try {
    if (!cl || !cl->screen || key.empty()) return false;
    Watermark mark{};
    mark.key = key;
    if (!opacity && text.empty() && position.empty()) {
        // Keep the session binding even when an administrator disables the overlay.
        clients.insert_or_assign(cl, std::move(mark));
        return true;
    }
    const bool core = position == "core";
    if (text.empty() || text.size() > 2048 || text.find('\0') != std::string::npos ||
        std::count(text.begin(), text.end(), '\n') >= 8 || opacity < 1 || opacity > 100)
        return false;
    if (style.fontSize < (core ? 1 : 0) || style.fontSize > 100) return false;
    if (core) {
        if (style.cellWidth < 1 || style.cellWidth > 8192 ||
            style.cellHeight < 1 || style.cellHeight > 8192 || style.angle < 0 || style.angle >= 360)
            return false;
    } else if (position != "tile" && position != "top-left" && position != "top-right" &&
               position != "bottom-left" && position != "bottom-right") return false;
    mark.style = style;
    mark.text = text;
    mark.position = position;
    mark.opacity = opacity;
    // Render off to the side first. A bad edit must leave the old mask intact.
    const auto screen = cl->scaledScreen ? cl->scaledScreen : cl->screen;
    if (!mark.layout(screen->width, screen->height)) return false;
    clients.insert_or_assign(cl, std::move(mark));
    return true;
} catch (const std::bad_alloc&) {
    return false;
}

void svncWatermarkDetach(rfbClientPtr cl) { clients.erase(cl); }

extern "C" rfbBool svncWatermarkEnabled(rfbClientPtr cl) {
    const auto it = clients.find(cl);
    return it != clients.end() && it->second.opacity != 0;
}

extern "C" rfbBool svncWatermarkPaint(rfbClientPtr cl, int x, int y, int w, int h) try {
    auto it = clients.find(cl);
    if (it == clients.end() || !it->second.opacity || !backup.empty()) return FALSE;
    auto &mark = it->second;
    const auto screen = cl->scaledScreen;
    if (!screen || !screen->frameBuffer || screen->bitsPerPixel != 32 ||
        screen->paddedWidthInBytes < int64_t(screen->width) * 4 ||
        uint64_t(screen->height) * screen->paddedWidthInBytes > UINT32_MAX ||
        !mark.layout(screen->width, screen->height)) return FALSE;
    // H.264 may encode a larger crop or the whole screen (including on a keyframe).
    if (cl->preferredEncoding == 50) {
        x = y = 0;
        w = screen->width;
        h = screen->height;
    }
    // Finish all allocations before touching a single framebuffer pixel.
    backup.reserve(mark.badges.size() * mark.ink.size());
    buffer = reinterpret_cast<uint8_t*>(screen->frameBuffer);
    for (const auto &[left, top] : mark.badges) {
        if (left >= x+w || top >= y+h || left + mark.badgeWidth <= x || top + mark.badgeHeight <= y) continue;
        for (const auto &p : mark.ink) {
            const int u = left + p.x, v = top + p.y;
            if (u < x || u >= x+w || u >= screen->width || v < y || v >= y+h || v >= screen->height) continue;
            const uint32_t offset = uint32_t(v) * screen->paddedWidthInBytes + 4 * u;
            auto *pixel = buffer + offset;
            uint32_t old;
            std::memcpy(&old, pixel, 4);
            backup.push_back({offset, old});
            for (int k = 0; k < 3; ++k)
                pixel[k] = (pixel[k] * p.keep + 127) / 255 + p.bgr[k];
        }
    }
    return TRUE;
} catch (const std::bad_alloc&) {
    return FALSE;
}

extern "C" void svncWatermarkRestore() {
    for (const auto &p : backup) std::memcpy(buffer + p.offset, &p.pixel, 4);
    backup.clear();
}
