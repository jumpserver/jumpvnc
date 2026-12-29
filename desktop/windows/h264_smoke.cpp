// SPDX-License-Identifier: GPL-2.0-or-later
// Synthetic motion only: never captures a desktop or injects input.
#include "h264_encoder.h"
#include "h264_nv12.h"
#include <cstdio>
#include <chrono>
#include <algorithm>
#include <cstring>

static uint64_t processTime() {
    FILETIME created{}, exited{}, kernel{}, user{};
    if (!GetProcessTimes(GetCurrentProcess(), &created, &exited, &kernel, &user)) return 0;
    auto value = [](FILETIME t) { return (uint64_t(t.dwHighDateTime) << 32) | t.dwLowDateTime; };
    return value(kernel) + value(user);
}

static bool hasResetPicture(const std::vector<uint8_t>& data) {
    bool sps = false, pps = false, idr = false;
    for (size_t i = 0; i + 3 < data.size(); ++i) {
        if (data[i] || data[i + 1] || data[i + 2] != 1) continue;
        switch (data[i + 3] & 31) {
        case 7: sps = true; break;
        case 8: pps = true; break;
        case 5: idr = true; break;
        }
    }
    return sps && pps && idr;
}

static bool checkNV12() {
    constexpr int width = 18, height = 10, pitch = (width + 4) * 4;
    std::vector<uint8_t> image(pitch * height), full(width * height * 3 / 2), cached(full.size());
    updateNV12(cached.data(), image.data(), pitch, width, height, {});
    for (VideoRect dirty : {VideoRect{1, 3, 7, 7}, {17, 9, 18, 10}, {3, 0, 16, 9}}) {
        for (int y = dirty.top; y < dirty.bottom; ++y)
            for (int x = dirty.left; x < dirty.right; ++x)
                image[y * pitch + x * 4 + (x % 3)] ^= 255;
        updateNV12(cached.data(), image.data(), pitch, width, height, dirty);
        updateNV12(full.data(), image.data(), pitch, width, height, {});
        if (full != cached) return false;
    }
    std::fill(cached.begin(), cached.end(), 0);
    updateNV12(cached.data(), image.data(), pitch, width, height, {-1, 1, 3, 5});
    return cached == full;
}

static bool checkVideoRegion() {
    VideoRegion region;
    const VideoRect full{0, 0, 1680, 1050}, movie{300, 200, 1360, 800};
    auto select = [&](VideoRect dirty, uint64_t now) {
        return region.select(full.width(), full.height(), dirty, now);
    };
    if (!select(full, 0).contains(full)) return false;
    select(movie, 1000);
    VideoRect crop = select(movie, 2000);
    if (!crop.contains(movie) || crop.area() >= full.area()) return false;
    if (select({400, 300, 500, 400}, 2033).area() != crop.area()) return false;
    if (!select(full, 2066).contains(full)) return false;
    const VideoRect corner{1678, 1048, 1680, 1050};
    select(corner, 3000);
    crop = select(corner, 4000);
    if (!crop.contains(corner) || !full.contains(crop) ||
        crop.width() < 64 || crop.height() < 64 || (crop.width() | crop.height()) % 2) return false;
    return region.select(1280, 720, {0, 0, 64, 64}, 4010).contains({0, 0, 1280, 720});
}

int main(int argc, char** argv) {
    if (!checkNV12()) { fprintf(stderr, "incremental NV12 mismatch\n"); return 12; }
    if (!checkVideoRegion()) { fprintf(stderr, "video region check failed\n"); return 10; }
    H264Runtime runtime;
    H264Encoder encoder;
    const unsigned width = 2560, height = 1440, frames = 120;
    const char* mode = argc == 3 ? argv[2] : "auto";
    const bool software = !strcmp(mode, "software"), fallback = !strcmp(mode, "fallback");
    if (argc < 2 || argc > 3 ||
        (strcmp(mode, "auto") && strcmp(mode, "hardware") && !software && !fallback) ||
        !runtime.ready() || !encoder.init(width, height, !software)) {
        fprintf(stderr, "init failed 0x%08lx\n", static_cast<unsigned long>(encoder.error()));
        return 1;
    }
    if ((!strcmp(mode, "hardware") || fallback) && !encoder.hardware()) {
        fprintf(stderr, "hardware acceptance requires an active hardware MFT\n"); return 6;
    }
    printf("encoder=%s hardware=%d generation=%llu\n", encoder.name(), int(encoder.hardware()),
           static_cast<unsigned long long>(encoder.generation()));
#ifdef SVNC_X264
    if (software && strcmp(encoder.name(), "x264-ultrafast") != 0) return 11;
#endif
    FILE* file = fopen(argv[1], "wb");
    if (!file) return 2;
    std::vector<uint8_t> image(static_cast<size_t>(width) * height * 4);
    for (unsigned y = 0; y < height; ++y)
        for (unsigned x = 0; x < width; ++x) {
            auto p = image.data() + (static_cast<size_t>(y) * width + x) * 4;
            p[0] = x % 256; p[1] = y % 256; p[2] = (x ^ y) % 256; p[3] = 255;
        }
    uint64_t total = 0;
    unsigned outputFrames = 0;
    const auto started = std::chrono::steady_clock::now();
    const uint64_t cpuStarted = processTime();
    const uint64_t initialGeneration = encoder.generation();
    for (unsigned i = 0; i < frames; ++i) {
        // A 960x540 window changes every frame; background remains static.
        for (unsigned y = 200; y < 740; ++y)
            for (unsigned x = 400; x < 1360; ++x) {
                auto p = image.data() + (static_cast<size_t>(y) * width + x) * 4;
                p[0] = (x + i * 3) % 256;
                p[1] = (y + i * 5) % 256;
                p[2] = ((x + i * 7) ^ (y + i * 3)) % 256;
            }
        std::vector<uint8_t> bytes;
#ifdef SVNC_H264_TESTING
        if (fallback && i == 60) encoder.failHardwareForTest();
#endif
        if (!encoder.encode(image.data(), width * 4, static_cast<int64_t>(i) * 10000000 / 30,
                            bytes, {400, 200, 1360, 740})) {
            fprintf(stderr, "encode frame=%u failed 0x%08lx\n", i, static_cast<unsigned long>(encoder.error()));
            fclose(file); return 3;
        }
        if (!bytes.empty()) ++outputFrames;
        if ((i == 0 || (fallback && i == 60)) && !hasResetPicture(bytes)) {
            fprintf(stderr, "new encoder stream lacks SPS/PPS/IDR\n");
            fclose(file); return 9;
        }
        if (!strcmp(mode, "hardware") && !encoder.hardware()) { fclose(file); return 7; }
        if (fallback && i >= 60 && (encoder.hardware() || encoder.generation() != initialGeneration + 1)) {
            fclose(file); return 8;
        }
        total += bytes.size();
        if (fwrite(bytes.data(), 1, bytes.size(), file) != bytes.size()) {
            fclose(file); return 4;
        }
    }
    fclose(file);
    const double seconds = std::chrono::duration<double>(std::chrono::steady_clock::now() - started).count();
    const double cpuMs = (processTime() - cpuStarted) / 10000.0;
    printf("frames=%u outputs=%u bytes=%llu media_mbps=%.3f encode_fps=%.2f cpu_ms_per_frame=%.3f final_hardware=%d generation=%llu\n", frames,
           outputFrames, static_cast<unsigned long long>(total), total * 8.0 / (frames / 30.0) / 1e6,
           frames / seconds, cpuMs / frames, int(encoder.hardware()),
           static_cast<unsigned long long>(encoder.generation()));
    return outputFrames == frames ? 0 : 5;
}
