// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once
#include <rfb/rfb.h>
#ifdef __cplusplus
extern "C" {
#endif
/* Negotiated JVCP pseudo-rectangle: zero geometry, one byte of capture state. */
#define SVNC_CAPTURE_STATUS 0x4a564350
/* JVCS adds cursor presentation in the high nibble of the JVCP capture byte. */
#define SVNC_CURSOR_STATUS 0x4a564353
void svncCaptureEnable(rfbClientPtr client, int encoding);
rfbBool svncDrawCursor(void);
int svncPendingCapture(rfbClientPtr client);
void svncAppendCapture(rfbClientPtr client, int status);
#ifdef __cplusplus
}
#endif
