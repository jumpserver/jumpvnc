// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once
#include <functional>
#include "handoff_media.h"
#include "system_audio.h"

// Each call checks that this process still owns the current desktop generation.
static bool withMedia(const std::function<void(HandoffMedia &)> &fn);

static void queueClipboard(char *data, int size, rfbClientPtr cl, bool utf8) {
    if (disableClipboardToRemote || viewOnly || cl->viewOnly || size < 0 || (size_t)size > clipboardLimit)
        return;
    const auto deadline = GetTickCount64() + 2000;
    withMedia([&](HandoffMedia &m) {
        if (!m.clipboardActive)
            return;
        if (size) memcpy(m.toDesktop, data, size);
        m.writeSize = size;
        m.utf8 = utf8;
        m.writeDeadline = deadline;
        m.clipboardReady = false;
    });
}
static void hostCutText(char *data, int size, rfbClientPtr cl) { queueClipboard(data, size, cl, false); }
static void hostCutTextUTF8(char *data, int size, rfbClientPtr cl) { queueClipboard(data, size, cl, true); }

static void workerMedia(bool cursorInFrame, bool hasClients, int width, int height) {
    static DesktopCursor cursor{};
    static ULONGLONG next = 0, nextClipboard = 0;
    const auto now = GetTickCount64();
    const bool visible = hasClients && width > 0 && height > 0;
    if (visible && now < next) return;
    const bool active = visible && onActiveDesktop();
    if (active) {
        next = now + 10;
        captureCursor(cursor, width, height, cursorInFrame);
    } else {
        if (!next) return;
        next = nextClipboard = 0;
        cursor.presentation = CursorPresentation::Unknown;
        cursor.changed = false;
    }
    const bool clipboard = active && clipboardWindow;
    bool wanted = false, utf8 = false;
    std::string incoming;
    uint64_t deadline = 0;
    bool current = withMedia([&](HandoffMedia &m) {
        cursor.transferTo(m.cursor);
        wanted = active && m.audioWanted;
        m.clipboardActive = clipboard && !disableClipboardToRemote && !viewOnly;
        if (!clipboard) m.clipboardReady = false;
        if (!active) {
            m.audioReady = false;
            m.audioSize = 0;
        }
        if (m.clipboardActive && m.writeDeadline && m.writeDeadline >= now && m.writeSize <= clipboardLimit) {
            incoming.assign(m.toDesktop, m.writeSize);
            utf8 = m.utf8;
            deadline = m.writeDeadline;
        }
        m.writeDeadline = 0;
    });
    std::wstring outgoing;
    bool copied = false;
    if (!current || !clipboard) {
        clipboardWriteDeadline = 0;
        pendingClipboard.clear();
    } else {
        if (deadline) {
            receiveClipboard(incoming.data(), (int)incoming.size(), nullptr, utf8);
            if (clipboardWriteDeadline) clipboardWriteDeadline = deadline;
        }
        applyClipboard();
        if (!clipboardWriteDeadline && now >= nextClipboard) {
            nextClipboard = now + 100;
            copied = readClipboard(outgoing);
        }
    }
    std::vector<char> samples;
    HRESULT status = captureAudio(wanted, samples);
    if (!copied && status == S_FALSE) return;
    withMedia([&](HandoffMedia &m) {
        if (copied && !m.writeDeadline) {
            memcpy(m.fromDesktop, outgoing.data(), outgoing.size() * sizeof(wchar_t));
            m.readSize = (uint32_t)outgoing.size();
            m.clipboardReady = true;
        }
        if (!m.audioWanted || status == S_FALSE) return;
        m.audioStatus = status;
        m.audioReady = true;
        if (FAILED(status) || m.audioSize + samples.size() > sizeof(m.audio))
            m.audioSize = 0;
        if (SUCCEEDED(status) && !samples.empty() && samples.size() <= sizeof(m.audio)) {
            memcpy(m.audio + m.audioSize, samples.data(), samples.size());
            m.audioSize += (uint32_t)samples.size();
        }
    });
}

static CursorPresentation hostMedia(rfbScreenInfoPtr screen, bool available, bool changed) {
    static DesktopCursor cursor{};
    static ULONGLONG next = 0;
    if (changed) clearClipboardCache(screen);
    if (changed || !available) {
        if (cursor.presentation != CursorPresentation::Hidden) {
            cursor.presentation = CursorPresentation::Hidden;
            cursor.x = cursor.y = 0;
            cursor.shape.width = 0;
            cursor.changed = true;
            applyCursor(screen, cursor);
        }
        if (changed && audioWanted()) sendAudio(screen, E_ACCESSDENIED, {});
        if (!available) return CursorPresentation::Hidden;
    }
    const auto now = GetTickCount64();
    if (now < next) return cursor.presentation;
    next = now + 10;
    const bool wanted = audioWanted();
    const bool clipboard = clipboardClientsReady(screen);
    bool copied = false;
    std::wstring text;
    std::vector<char> samples;
    HRESULT status = S_FALSE;
    if (!withMedia([&](HandoffMedia &m) {
        m.cursor.transferTo(cursor);
        if (clipboard && m.clipboardReady && m.readSize <= clipboardLimit) {
            text.assign(m.fromDesktop, m.readSize);
            copied = true;
            m.clipboardReady = false;
        }
        if (wanted && m.audioReady && m.audioSize <= sizeof(m.audio)) {
            samples.assign(m.audio, m.audio + m.audioSize);
            status = m.audioStatus;
        }
        m.audioWanted = wanted && SUCCEEDED(status);
        m.audioReady = false;
        m.audioSize = 0;
    })) return cursor.presentation;
    applyCursor(screen, cursor);
    if (copied) sendClipboard(screen, text);
    sendAudio(screen, status, samples);
    return cursor.presentation;
}
