// SPDX-License-Identifier: GPL-2.0-or-later
#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <winsock2.h>
#include "h264_bridge.h"
#include "../performance_status.h"
#include "h264_encoder.h"
extern "C" {
#include <rfb/rfbregion.h>
}
#include <cstdio>
#include <algorithm>
#include <map>
#include <memory>

struct VideoClient {
    H264Encoder encoder;
    VideoRegion region;
    int left = 0, top = 0;
    unsigned requestedFps = 0;
    bool reset = true;
    bool refresh = false;
    bool reportEncoder = false;
    bool writeOverBudget = false;
    ULONGLONG lastFrame = 0;
    ULONGLONG reportAt = GetTickCount64();
    uint64_t bytes = 0, frames = 0, encodeUs = 0, convertUs = 0, reinitUs = 0;
    unsigned resets = 0;
    int fallback = rfbEncodingRaw;
    uint64_t generation = 0;
};
// LibVNCServer and these encoders are owned by the backend event-loop thread.
static std::map<rfbClientPtr, std::unique_ptr<VideoClient>> clients;

extern "C" rfbBool svncH264Select(rfbClientPtr cl, unsigned quality) {
    static H264Runtime runtime;
    if (!runtime.ready() || clients.size() >= 2 || cl->screen != cl->scaledScreen || cl->format.bitsPerPixel != 32 ||
        !cl->format.trueColour) return FALSE;
    auto video = std::make_unique<VideoClient>();
    if (quality) {
        video->requestedFps = quality & 255;
        video->encoder.fps = std::min(video->requestedFps, svncMaxVideoFps());
        video->encoder.bitrate = ((quality >> 8) & 255) * 1000000;
    }
    if (!video->encoder.init(cl->screen->width, cl->screen->height)) {
        fprintf(stderr, "h264.unavailable hr=0x%08lx size=%dx%d; retaining RFB fallback\n",
                static_cast<unsigned long>(video->encoder.error()), cl->screen->width, cl->screen->height);
        return FALSE;
    }
    video->generation = video->encoder.generation();
    fprintf(stderr, "h264.ready encoder=%s hardware=%d target_bps=%u max_fps=%u\n",
            video->encoder.name(), static_cast<int>(video->encoder.hardware()), video->encoder.bitrate, video->encoder.fps);
    clients[cl] = std::move(video);
    return TRUE;
}
// Leave the latest dirty region pending without blocking other clients or input.
extern "C" rfbBool svncH264FrameDue(rfbClientPtr cl) {
    const auto found = clients.find(cl);
    return found == clients.end() || GetTickCount64() - found->second->lastFrame >= 1000 / found->second->encoder.fps;
}
extern "C" void svncH264Reset(rfbClientPtr cl) { clients.erase(cl); }
extern "C" void svncH264Refresh(rfbClientPtr cl) {
    auto found = clients.find(cl);
    if (found != clients.end()) found->second->refresh = true;
}
extern "C" void svncH264Offered(rfbClientPtr cl, unsigned encoding) {
    auto found = clients.find(cl);
    if (found != clients.end() && encoding == 0x4a56454d) // JumpVNC encoder metadata ("JVEM")
        found->second->reportEncoder = true;
    if (found != clients.end() && encoding == rfbEncodingTight)
        found->second->fallback = rfbEncodingTight;
}

extern "C" rfbBool svncH264Send(rfbClientPtr cl, int x, int y, int w, int h) {
    auto found = clients.find(cl);
    if (found == clients.end()) return FALSE;
    auto& video = *found->second;
    bool ok = cl->screen == cl->scaledScreen;
    VideoRect rect{0, 0, cl->screen->width, cl->screen->height};
    if (ok && !video.encoder.hardware()) {
        rect = video.region.select(rect.width(), rect.height(), {x, y, x + w, y + h}, GetTickCount64());
    }
    const unsigned fps = video.requestedFps ? std::min(video.requestedFps, svncMaxVideoFps()) : 30;
    if (ok && (video.refresh || fps != video.encoder.fps || video.encoder.width() != static_cast<unsigned>(rect.width()) ||
               video.encoder.height() != static_cast<unsigned>(rect.height()) ||
               video.left != rect.left || video.top != rect.top)) {
        video.encoder.fps = fps;
        const auto started = PerformanceClock::now();
        ok = video.encoder.init(rect.width(), rect.height(), video.encoder.hardware());
        video.reinitUs += performanceMicros(started);
        video.refresh = false;
        video.left = rect.left;
        video.top = rect.top;
        video.reset = true;
    }
    const auto now = GetTickCount64();
    video.lastFrame = now;
    std::vector<uint8_t> bytes;
    const auto pixels = reinterpret_cast<const uint8_t*>(cl->screen->frameBuffer);
    // Use the client's accumulated damage, including any frames skipped for pacing.
    // A partial request or a cursor painted into the framebuffer needs a fresh image.
    VideoRect dirty{};
    if (cl->enableCursorShapeUpdates && sraRgnEmpty(cl->modifiedRegion))
        dirty = {x - rect.left, y - rect.top, x + w - rect.left, y + h - rect.top};
    const auto encodeStarted = PerformanceClock::now();
    ok = ok && video.encoder.encode(rect.pixels(pixels, cl->screen->paddedWidthInBytes),
                                     cl->screen->paddedWidthInBytes, now * 10000, bytes, dirty);
    if (!ok) {
        const int fallback = video.fallback;
        fprintf(stderr, "h264.failed hr=0x%08lx; switching to encoding=%d\n",
                static_cast<unsigned long>(video.encoder.error()), fallback);
        clients.erase(found);
        // This update already announced one rectangle. Raw has
        // exactly one rectangle; Tight can split it, so switch on the next update.
        cl->preferredEncoding = fallback;
        return rfbSendRectEncodingRaw(cl, x, y, w, h);
    }
    const auto encodeMicros = performanceMicros(encodeStarted);
    const auto encodeMs = GetTickCount64() - now;
    video.encodeUs += encodeMicros;
    video.convertUs += video.encoder.convertMicros();
    if (video.generation != video.encoder.generation()) {
        ++video.resets;
        video.generation = video.encoder.generation();
        video.reset = true;
    }
    video.bytes += bytes.size();
    ++video.frames;
    if (now - video.reportAt >= 5000) {
        fprintf(stderr, "h264.stats hardware=%d fps=%.1f mbps=%.3f encode_ms=%.1f rect=%d,%d %dx%d"
                        " convert_ms=%.2f resets=%u reinit_total_ms=%.2f\n",
                static_cast<int>(video.encoder.hardware()),
                video.frames * 1000.0 / (now - video.reportAt),
                video.bytes * 8.0 / (now - video.reportAt) / 1000,
                video.encodeUs / 1000.0 / video.frames, rect.left, rect.top, rect.width(), rect.height(),
                video.convertUs / 1000.0 / video.frames, video.resets, video.reinitUs / 1000.0);
        video.frames = video.bytes = video.encodeUs = video.convertUs = video.reinitUs = 0;
        video.resets = 0;
        video.reportAt = now;
    }
    // Flush any cursor/resize metadata before writing the video rectangle.
    if (!rfbSendUpdateBuf(cl)) return FALSE;
    uint8_t header[20]{};
    auto word = [&](int offset, unsigned value) {
        header[offset] = static_cast<uint8_t>(value >> 8);
        header[offset + 1] = static_cast<uint8_t>(value);
    };
    auto dword = [&](int offset, unsigned value) {
        word(offset, value >> 16); word(offset + 2, value);
    };
    word(0, rect.left); word(2, rect.top); word(4, rect.width()); word(6, rect.height());
    dword(8, 50); dword(12, static_cast<unsigned>(bytes.size()));
    unsigned flags = video.reset ? 2 : 0;
    if (video.reportEncoder) flags |= video.encoder.hardware() ? 0x200 : 0x100;
    if (video.requestedFps) {
        flags |= SVNC_VIDEO_LOW_BITRATE | (video.encoder.bitrate / 1000000) << 24 | video.encoder.fps << 16;
        if (video.writeOverBudget || encodeMs * video.encoder.fps > 1000) flags |= 0x800;
        if (svncMaxVideoFps() == 60) flags |= 0x400;
    }
    dword(16, flags);
    video.reset = false;
    const auto writeStarted = GetTickCount64();
    const auto writeClock = PerformanceClock::now();
    if (rfbWriteExact(cl, reinterpret_cast<char*>(header), sizeof(header)) < 0 ||
        (!bytes.empty() && rfbWriteExact(cl, reinterpret_cast<const char*>(bytes.data()),
                                        static_cast<int>(bytes.size())) < 0)) {
        rfbCloseClient(cl);
        return FALSE;
    }
    video.writeOverBudget = (GetTickCount64() - writeStarted) * video.encoder.fps > 1000;
    svncPerformanceVideo(cl, encodeMicros, performanceMicros(writeClock), bytes.size(),
                         video.encoder.hardware(), video.encoder.fps);
    rfbStatRecordEncodingSent(cl, 50, static_cast<int>(sizeof(header) + bytes.size()),
                              rect.area() * 4);
    return TRUE;
}
