// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once
#include <rfb/rfb.h>
#include <stdint.h>

#define SVNC_QUALITY_V1 0x4a565131 /* JVQ1 */

#ifdef __cplusplus
extern "C" {
#endif
void svncPerformanceEnable(rfbClientPtr client, rfbBool enabled);
void svncPerformanceHeader(rfbClientPtr client);
void svncPerformanceBegin(rfbClientPtr client);
int svncPerformanceWrite(rfbClientPtr client);
void svncPerformanceEnd(rfbClientPtr client, rfbBool success);
#ifdef __cplusplus
}

#include <chrono>
using PerformanceClock = std::chrono::steady_clock;
inline uint64_t performanceMicros(PerformanceClock::time_point started) {
    return std::chrono::duration_cast<std::chrono::microseconds>(PerformanceClock::now() - started).count();
}
void svncPerformanceCapture(uint8_t method, uint64_t micros = UINT64_MAX);
void svncPerformanceVideo(rfbClientPtr client, uint64_t encode, uint64_t write, size_t bytes, bool hardware, unsigned fps);
#endif
