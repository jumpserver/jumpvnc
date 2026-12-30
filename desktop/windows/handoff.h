// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once
#include <sddl.h>
#include <cstdint>
#include <type_traits>
#include "handoff_media.h"
#include "capture_tiles.h"
#include "capture_layout.h"

// One service-owned mapping for the RFB host and the single selected worker.
// No socket, authentication state or pointers cross the session boundary.
enum class InputKind : unsigned { Key, Pointer, Release };
struct DesktopInput {
    unsigned client;
    InputKind kind;
    unsigned value;
    int x, y;
};
struct SharedDesktop {
    DWORD host, worker;
    ULONGLONG generation, frame;
    bool clients, displayed;
    int width, height;
    CaptureLayout layout;
    CaptureMethod method;
    uint64_t captureMicros;
    CaptureTiles pending;
    unsigned count;
    bool releaseAll;
    DesktopInput inputs[512];
    HandoffMedia media;
};
static_assert(std::is_trivially_copyable_v<SharedDesktop>);

class DesktopLink {
    HANDLE mutex = nullptr, mapping = nullptr;
    SharedDesktop *data = nullptr;
    HANDLE peer = nullptr, stop = nullptr, ready = nullptr;
    DWORD observed = 0;
    ULONGLONG generation = 0, frame = 0;
    bool host = false;
    // Reserve the existing 64 MP limit but only commit pages for actual frames.
    static constexpr DWORD capacity = sizeof(SharedDesktop) + 64000000 * 4;
    char *pixels() { return reinterpret_cast<char *>(data + 1); }

    void reset(DWORD worker) {
        ++data->generation;
        data->worker = worker;
        data->frame = 0;
        data->pending.bits.reset();
        data->displayed = false;
        data->count = 0;
        data->releaseAll = false;
        memset(&data->media, 0, sizeof(data->media));
    }
    class Lock {
        HANDLE handle;
    public:
        explicit Lock(DesktopLink &link) : handle(link.mutex) {
            DWORD result = WaitForSingleObject(handle, 1000);
            if (result == WAIT_ABANDONED) {
                // A killed worker can leave a partially written frame or input queue.
                link.reset(0);
            } else if (result != WAIT_OBJECT_0) {
                handle = nullptr;
            }
        }
        explicit operator bool() const { return handle != nullptr; }
        ~Lock() { if (handle) ReleaseMutex(handle); }
    };
public:
    ~DesktopLink() {
        if (data) UnmapViewOfFile(data);
        for (HANDLE h : {mutex, mapping, peer, stop, ready})
            if (h) CloseHandle(h);
    }
    bool open(const Options &o) {
        host = o.rfbHost;
        auto name = L"Global\\JumpVNC-Desktop-" + o.handoff;
        auto guard = name + L"-Lock";
        if (host) {
            PSECURITY_DESCRIPTOR sd = nullptr;
            if (!ConvertStringSecurityDescriptorToSecurityDescriptorW(L"D:P(A;;GA;;;SY)", SDDL_REVISION_1, &sd, nullptr))
                return false;
            SECURITY_ATTRIBUTES sa{sizeof(sa), sd, FALSE};
            mutex = CreateMutexW(&sa, FALSE, guard.c_str());
            if (mutex && GetLastError() != ERROR_ALREADY_EXISTS)
                mapping = CreateFileMappingW(INVALID_HANDLE_VALUE, &sa, PAGE_READWRITE | SEC_RESERVE, 0, capacity, name.c_str());
            bool created = mapping && GetLastError() != ERROR_ALREADY_EXISTS;
            LocalFree(sd);
            if (!created) return false;
        } else {
            mutex = OpenMutexW(SYNCHRONIZE | MUTEX_MODIFY_STATE, FALSE, guard.c_str());
            mapping = OpenFileMappingW(FILE_MAP_WRITE, FALSE, name.c_str());
            stop = OpenEventW(SYNCHRONIZE, FALSE, (o.sasEvent + L"-Stop").c_str());
            ready = OpenEventW(EVENT_MODIFY_STATE, FALSE, (o.sasEvent + L"-Ready").c_str());
            if (!mutex || !mapping || !stop || !ready) return false;
        }
        data = static_cast<SharedDesktop *>(MapViewOfFile(mapping, FILE_MAP_WRITE, 0, 0, capacity));
        if (!data || !VirtualAlloc(data, sizeof(*data), MEM_COMMIT, PAGE_READWRITE)) return false;
        Lock lock(*this);
        if (!lock) return false;
        if (host) {
            data->host = GetCurrentProcessId();
        } else {
            peer = OpenProcess(SYNCHRONIZE, FALSE, data->host);
            if (!peer) return false;
            reset(GetCurrentProcessId());
            generation = data->generation;
        }
        return true;
    }
    bool media(const std::function<void(HandoffMedia &)> &fn) {
        Lock lock(*this);
        if (!lock || generation != data->generation || !data->displayed) return false;
        fn(data->media);
        return true;
    }
    // The service stops the old worker before starting one in the next session.
    bool stopped() const {
        return WaitForSingleObject(stop, 0) != WAIT_TIMEOUT || WaitForSingleObject(peer, 0) != WAIT_TIMEOUT;
    }
    void invalidate(bool leaving) {
        Lock lock(*this);
        if (lock && generation == data->generation) {
            reset(leaving ? 0 : GetCurrentProcessId());
            generation = data->generation;
        }
    }
    bool publish(const char *src, size_t pitch, int w, int h, const CaptureLayout &layout, CaptureMethod method, uint64_t micros,
                 const CaptureTiles *selected, bool &changed) {
        if (w <= 0 || h <= 0 || w > CaptureTiles::limit || h > CaptureTiles::limit ||
            uint64_t(w) * h > 64000000 || pitch < size_t(w) * 4) return false;
        Lock lock(*this);
        if (!lock || data->generation != generation) return false;
        const bool first = !data->frame || data->width != w || data->height != h ||
                           data->method != method || !(data->layout == layout);
        if (first && (selected || !VirtualAlloc(data, sizeof(*data) + size_t(w) * h * 4, MEM_COMMIT, PAGE_READWRITE)))
            return false;
        changed = data->pending.update(pixels(), src, pitch, w, h, selected, first);
        if (!changed) return true;
        if (first) data->layout = layout;
        data->width = w;
        data->height = h;
        data->method = method;
        data->captureMicros = micros;
        ++data->frame;
        return true;
    }
    bool receive(std::vector<DesktopInput> &events, bool &clients, bool &releaseAll) {
        Lock lock(*this);
        if (!lock || generation != data->generation) return false;
        clients = data->clients;
        events.assign(data->inputs, data->inputs + data->count);
        data->count = 0;
        releaseAll = data->releaseAll;
        data->releaseAll = false;
        if (ready && data->displayed) {
            SetEvent(ready);
            CloseHandle(ready);
            ready = nullptr;
        }
        return true;
    }
    void send(DesktopInput event) {
        Lock lock(*this);
        if (!lock || generation != data->generation || !data->displayed) return;
        if (data->count == std::size(data->inputs)) {
            // Do not strand modifiers/buttons if a client floods the input queue.
            data->count = 0;
            data->releaseAll = true;
        }
        data->inputs[data->count++] = event;
    }
    // The callback only updates local framebuffer memory. Never write to the network under this lock.
    template<class Apply>
    bool poll(bool clients, bool &changed, Apply apply) {
        Lock lock(*this);
        if (!lock) return false;
        data->clients = clients;
        if (data->worker != observed || generation != data->generation) {
            if (peer) CloseHandle(peer);
            observed = data->worker;
            peer = observed ? OpenProcess(SYNCHRONIZE, FALSE, observed) : nullptr;
        }
        if (data->worker && (!peer || WaitForSingleObject(peer, 0) != WAIT_TIMEOUT))
            reset(0);
        changed = generation != data->generation;
        if (changed) {
            generation = data->generation;
            frame = 0;
        }
        if (!data->frame) return true;
        if (frame != data->frame && apply(pixels(), data->width, data->height, data->layout, data->method,
                                          data->captureMicros, data->pending)) {
            // A resize can reject this callback. Keep all pending tiles until the retry succeeds.
            data->pending.bits.reset();
            frame = data->frame;
            data->displayed = true;
        }
        return true;
    }
};
static DesktopLink desktopLink;
static bool withMedia(const std::function<void(HandoffMedia &)> &fn) { return desktopLink.media(fn); }
