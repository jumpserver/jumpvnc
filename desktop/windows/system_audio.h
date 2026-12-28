// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once
#include <rfb/rfb.h>

#ifdef __cplusplus
extern "C" {
#endif
rfbBool svncScreenOnly(rfbClientPtr client);
void svncAudioOffer(rfbClientPtr client, rfbBool offered);
void svncAudioControl(rfbClientPtr client);
void svncAudioForget(rfbClientPtr client);
void svncAudioPoll(rfbScreenInfoPtr screen);
#ifdef __cplusplus
}
#include <vector>
bool audioWanted();
HRESULT captureAudio(bool wanted, std::vector<char> &samples);
void sendAudio(rfbScreenInfoPtr screen, HRESULT status, const std::vector<char> &samples);
#endif
