// SPDX-License-Identifier: GPL-2.0-or-later
#ifndef NOMINMAX
#define NOMINMAX
#endif
#include "performance_status.h"
#include <algorithm>
#include <cstring>
#include <map>

namespace {
using Clock = PerformanceClock;
constexpr uint32_t unknown = UINT32_MAX;
uint32_t bounded(uint64_t value) { return static_cast<uint32_t>(std::min(value, uint64_t(unknown - 1))); }

struct Window {
    Clock::time_point since = Clock::now();
    uint64_t capture = 0, encode = 0, write = 0, videoBytes = 0;
    unsigned captures = 0, updates = 0, encodeOver = 0, writeOver = 0;
    uint8_t encoder = 0, fps = 0;

    void add(uint64_t encodeUs, uint64_t writeUs) {
        ++updates;
        encode += encodeUs;
        write += writeUs;
        encodeOver += encodeUs * fps > 1000000;
        writeOver += writeUs * fps > 1000000;
    }
};

struct Timings {
    Window window;
    Clock::time_point started{};
    Clock::duration writing{};
};

// The backend event loop is the sole owner of the capture and RFB clients.
std::map<rfbClientPtr, Timings> enabled;
uint8_t captureMethod = 0;

void append(rfbClientPtr client, const Window &w, uint32_t millis) {
    uint8_t bytes[12 + 32]{};
    auto word = [&](int offset, uint32_t value) {
        bytes[offset] = static_cast<uint8_t>(value >> 8);
        bytes[offset + 1] = static_cast<uint8_t>(value);
    };
    auto dword = [&](int offset, uint32_t value) {
        word(offset, value >> 16);
        word(offset + 2, value);
    };
    dword(8, SVNC_QUALITY_V1);
    bytes[12] = 1;
    bytes[13] = captureMethod;
    bytes[14] = w.encoder;
    bytes[15] = w.fps;
    dword(16, millis);
    dword(20, w.captures ? bounded(w.capture / w.captures) : unknown);
    dword(24, bounded(w.encode / w.updates));
    dword(28, bounded(w.write / w.updates));
    dword(32, w.encoder ? bounded(w.videoBytes * 8000 / millis) : unknown);
    word(36, w.updates);
    word(38, w.encodeOver);
    word(40, w.writeOver);
    word(42, w.captures);
    std::memcpy(client->updateBuf + client->ublen, bytes, sizeof(bytes));
    client->ublen += sizeof(bytes);
}
}

extern "C" void svncPerformanceEnable(rfbClientPtr client, rfbBool offered) {
    if (offered) enabled[client] = {};
    else enabled.erase(client);
}

void svncPerformanceCapture(uint8_t method, uint64_t micros) {
    for (auto &entry : enabled) {
        auto &w = entry.second.window;
        if (!method || method != captureMethod) w = {};
        if (micros != UINT64_MAX) {
            w.capture += micros;
            ++w.captures;
        }
    }
    captureMethod = method;
}

// The header is still buffered. Include the previous window before any
// rectangles can flush it. LastRect streams keep their 0xffff sentinel.
extern "C" void svncPerformanceHeader(rfbClientPtr client) {
    auto found = enabled.find(client);
    if (found == enabled.end()) return;
    auto &w = found->second.window;
    const auto millis = performanceMicros(w.since) / 1000;
    if (millis < 1000) return;
    auto *header = reinterpret_cast<rfbFramebufferUpdateMsg *>(client->updateBuf);
    const auto count = ntohs(header->nRects);
    if (millis <= 2500 && w.updates && count != 0xfffe) {
        if (count != 0xffff) header->nRects = htons(count + 1);
        append(client, w, static_cast<uint32_t>(millis));
    }
    w = {};
}

extern "C" void svncPerformanceBegin(rfbClientPtr client) {
    auto found = enabled.find(client);
    if (found == enabled.end()) return;
    found->second.started = Clock::now();
    found->second.writing = {};
}

// Raw, Tight and ZRLE flush inside their encoders. Separate socket writes
// from the cost of producing the pixel rectangles without buffering a frame.
extern "C" int svncPerformanceWrite(rfbClientPtr client) {
    auto found = enabled.find(client);
    if (found == enabled.end() || found->second.started == Clock::time_point{})
        return rfbWriteExact(client, client->updateBuf, client->ublen);
    const auto before = Clock::now();
    const int result = rfbWriteExact(client, client->updateBuf, client->ublen);
    found->second.writing += Clock::now() - before;
    return result;
}

extern "C" void svncPerformanceEnd(rfbClientPtr client, rfbBool success) {
    auto found = enabled.find(client);
    if (found == enabled.end() || found->second.started == Clock::time_point{}) return;
    auto &state = found->second;
    if (success) {
        const auto encoding = Clock::now() - state.started - state.writing;
        if (state.window.encoder) state.window = {}; // H.264 fell back to standard RFB.
        state.window.add(std::chrono::duration_cast<std::chrono::microseconds>(encoding).count(),
                         std::chrono::duration_cast<std::chrono::microseconds>(state.writing).count());
    }
    state.started = {};
}

void svncPerformanceVideo(rfbClientPtr client, uint64_t encode, uint64_t write, size_t bytes, bool hardware, unsigned fps) {
    auto found = enabled.find(client);
    if (found == enabled.end()) return;
    auto &w = found->second.window;
    found->second.started = {}; // H.264 writes the payload directly.
    const uint8_t encoder = hardware ? 2 : 1;
    if (w.updates && (w.encoder != encoder || w.fps != fps)) w = {};
    w.encoder = encoder;
    w.fps = static_cast<uint8_t>(fps);
    w.videoBytes += bytes;
    w.add(encode, write);
}
