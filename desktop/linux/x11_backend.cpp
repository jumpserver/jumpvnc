// SPDX-License-Identifier: GPL-2.0-or-later
// X11 desktop adapter. SSH, authorization, audit and file transfer belong to the Go Agent.
#include "backend.h"
#include "../monitor_layout.h"
#include "../performance_status.h"
#include <X11/Xatom.h>
#include <X11/XKBlib.h>
#include <X11/Xlib.h>
#include <X11/Xutil.h>
#include <X11/extensions/XTest.h>
#include <X11/extensions/Xfixes.h>
#include <X11/extensions/Xrandr.h>
#include <X11/extensions/damagewire.h>
#include <X11/keysym.h>
#include <algorithm>
#include <cstdlib>
#include <cstring>
#include <dlfcn.h>
#include <map>
#include <string>
#include <vector>

namespace {

int gXError = 0;
int handleXError(Display *, XErrorEvent *e) {
    gXError = e->error_code;
    return 0; // A disappearing window/selection is recoverable; X connection loss remains fatal.
}

struct X11Clipboard {
    Display *display = nullptr;
    Window root = 0;
    Window window = 0;
    Atom selection = 0, utf8 = 0, targets = 0, property = 0;
    int fixesEvent = 0;
    bool toLocal = true;
    bool pending = false, dirty = false, triedLatin = false, invalidated = false;
    uint64_t deadline = 0;
    std::string text;

    bool init(Display *d, Window r, bool readClipboard) {
        toLocal = readClipboard;
        display = d;
        root = r;
        int error;
        if (!XFixesQueryExtension(display, &fixesEvent, &error)) return false;
        selection = XInternAtom(display, "CLIPBOARD", False);
        utf8 = XInternAtom(display, "UTF8_STRING", False);
        targets = XInternAtom(display, "TARGETS", False);
        property = XInternAtom(display, "SVNC_CLIPBOARD", False);
        window = XCreateSimpleWindow(display, root, -1, -1, 1, 1, 0, 0, 0);
        if (!toLocal) return window != 0;
        XFixesSelectSelectionInput(display, window, selection,
            XFixesSetSelectionOwnerNotifyMask | XFixesSelectionWindowDestroyNotifyMask |
            XFixesSelectionClientCloseNotifyMask);
        fetch();
        return window != 0;
    }

    void destroy() {
        if (display && window) {
            XDestroyWindow(display, window);
            window = 0;
        }
    }

    void fetch(bool latin = false) {
        invalidated = true;
        dirty = false;
        Window owner = XGetSelectionOwner(display, selection);
        if (owner == None || owner == window) {
            pending = false;
            return;
        }
        triedLatin = latin;
        pending = true;
        deadline = svncMonotonicMillis() + 2000;
        XDeleteProperty(display, window, property);
        XConvertSelection(display, selection, latin ? XA_STRING : utf8, property, window, CurrentTime);
        XFlush(display);
    }

    void setText(const std::string &utf8Text) {
        invalidated = true;
        text = utf8Text;
        pending = false;
        dirty = false; // Do not echo a viewer's own clipboard back to it.
        XSetSelectionOwner(display, selection, window, CurrentTime);
        XFlush(display);
    }

    void event(const XEvent &event) {
        if (toLocal && event.type == fixesEvent + XFixesSelectionNotify) {
            auto &selectionEvent = *reinterpret_cast<const XFixesSelectionNotifyEvent *>(&event);
            if (selectionEvent.owner != window) fetch();
        } else if (event.type == SelectionRequest) {
            const auto &request = event.xselectionrequest;
            XEvent reply{};
            reply.xselection = {SelectionNotify, 0, True, display, request.requestor,
                                request.selection, request.target, None, request.time};
            Atom destination = request.property == None ? request.target : request.property;
            if (request.selection == selection && XGetSelectionOwner(display, selection) == window) {
                if (request.target == targets) {
                    Atom supported[] = {targets, utf8, XA_STRING};
                    XChangeProperty(display, request.requestor, destination, XA_ATOM, 32,
                                    PropModeReplace, reinterpret_cast<unsigned char *>(supported), 3);
                    reply.xselection.property = destination;
                } else if (request.target == utf8 || request.target == XA_STRING) {
                    std::string content = request.target == utf8 ? text : svncUTF8ToLatin1(text);
                    XChangeProperty(display, request.requestor, destination, request.target, 8,
                        PropModeReplace, reinterpret_cast<const unsigned char *>(content.data()), content.size());
                    reply.xselection.property = destination;
                }
            }
            XSendEvent(display, request.requestor, False, 0, &reply);
            XFlush(display);
        } else if (event.type == SelectionNotify && pending &&
                   event.xselection.requestor == window && event.xselection.selection == selection) {
            if (event.xselection.property == None) {
                pending = false;
                if (!triedLatin) fetch(true);
                return;
            }
            Atom type;
            int format;
            unsigned long count, remaining;
            unsigned char *data = nullptr;
            int status = XGetWindowProperty(display, window, property, 0, kClipboardLimit / 4,
                                            True, AnyPropertyType, &type, &format, &count, &remaining, &data);
            pending = false;
            if (status == Success && format == 8 && !remaining && (type == utf8 || type == XA_STRING)) {
                std::string received = type == utf8
                    ? std::string(reinterpret_cast<char *>(data), count)
                    : svncLatin1ToUTF8(reinterpret_cast<char *>(data), count);
                if (received.size() <= kClipboardLimit && svncValidUTF8(received)) {
                    text = std::move(received);
                    dirty = true;
                }
            }
            if (data) XFree(data);
            XDeleteProperty(display, window, property);
        }
    }

    void poll(rfbScreenInfoPtr screen) {
        if (pending && svncMonotonicMillis() > deadline) pending = false;
        svncSyncClipboard(screen, toLocal, text, dirty, invalidated);
    }
};

class X11Backend final : public DesktopBackend {
public:
    const char *desktopName() const override {
        return "JumpVNC Server / LibVNCServer / Linux X11";
    }

    const char *unavailableMessage() const override {
        return "capture.unavailable: waiting for X11 display recovery";
    }

    bool init(DesktopAccess access, int &width, int &height, std::string &error) override {
        access_ = access;
        display_ = XOpenDisplay(nullptr);
        if (!display_) {
            error = "Cannot open X11 DISPLAY; run as the logged-in desktop user with XAUTHORITY.";
            return false;
        }
        XSetErrorHandler(handleXError);
        root_ = DefaultRootWindow(display_);
        int event, err, major, minor;
        if (!XTestQueryExtension(display_, &event, &err, &major, &minor) ||
            !dimensions(width, height) || !clipboard_.init(display_, root_, access_.clipboardToLocal)) {
            error = "A TrueColor X11 desktop with XTEST and XFIXES is required.";
            shutdown();
            return false;
        }
        if (XRRQueryExtension(display_, &event, &err) && XRRQueryVersion(display_, &major, &minor) &&
            (major > 1 || (major == 1 && minor >= 5))) {
            randrEvent_ = event;
            XRRSelectInput(display_, root_, RRScreenChangeNotifyMask | RRCrtcChangeNotifyMask |
                                             RROutputChangeNotifyMask | RRResourceChangeNotifyMask);
        }
        initDamage();
        return true;
    }

    void shutdown() override {
        clipboard_.destroy();
        if (display_) {
            XCloseDisplay(display_);
            display_ = nullptr;
        }
        // Xlib calls the extension's close hook while closing the display.
        if (damageLib_) dlclose(damageLib_);
        damageLib_ = nullptr;
        damage_ = None;
    }

    bool processEvents(rfbScreenInfoPtr screen, std::vector<char> &) override {
        while (XPending(display_)) {
            XEvent e;
            XNextEvent(display_, &e);
            if (damage_ && e.type == damageEvent_ + XDamageNotify) damaged_ = true;
            if (randrEvent_ && (e.type == randrEvent_ + RRScreenChangeNotify || e.type == randrEvent_ + RRNotify))
                nextLayout_ = 0;
            clipboard_.event(e);
        }
        clipboard_.poll(screen);
        return true;
    }

    void onAuthenticatedClientsChanged(unsigned, bool joined) override {
        if (joined) nextFull_ = nextLayout_ = 0;
    }

    bool capture(rfbScreenInfoPtr screen, std::vector<char> &pixels) override {
        int width, height;
        if (!dimensions(width, height)) {
            nextFull_ = 0;
            return false;
        }
        const auto now = svncMonotonicMillis();
        const bool resized = width != screen->width || height != screen->height;
        svncResizeFramebuffer(screen, pixels, width, height);
        if (randrEvent_ && (resized || now >= nextLayout_)) {
            updateLayout(screen);
            // Logical monitor edits do not always generate a CRTC or output notification.
            nextLayout_ = now + 1000;
        }
        const bool full = !damage_ || now >= nextFull_ || resized;
        if (!full && !damaged_) return true;
        XSync(display_, False);
        gXError = 0;
        if (damage_) {
            // Drain atomically before reading. Writes during XGetImage trigger the next notification.
            damaged_ = false;
            subtract_(display_, damage_, None, damageRegion_);
            int count = 0;
            XRectangle bounds{};
            XRectangle *rects = XFixesFetchRegionAndBounds(display_, damageRegion_, &count, &bounds);
            if (rects) XFree(rects);
            if (gXError) {
                damage_ = None;
                gXError = 0;
            } else if (!full) {
                if (!count) return true;
                // A single read also bounds the number of X round trips during scrolling.
                if (bounds.x >= 0 && bounds.y >= 0 && bounds.width && bounds.height &&
                    bounds.x + bounds.width <= width && bounds.y + bounds.height <= height &&
                    readPixels(screen, pixels, bounds.x, bounds.y, bounds.width, bounds.height)) return true;
                gXError = 0;
            }
        }
        // Reconcile missing damage events, and rebuild immediately after capture failure.
        const bool ok = readPixels(screen, pixels, 0, 0, width, height);
        nextFull_ = ok ? now + 2000 : 0;
        return ok;
    }

private:
    void updateLayout(rfbScreenInfoPtr screen) {
        // RandR monitor coordinates already use the root pixels captured and addressed by XTest.
        int count = 0;
        auto *info = XRRGetMonitors(display_, root_, True, &count);
        std::vector<svnc::Monitor> monitors;
        for (int i = 0; info && i < count; ++i) {
            const auto &m = info[i];
            monitors.push_back({uint32_t(m.name), m.x, m.y, m.width, m.height});
            if (m.primary) std::swap(monitors.front(), monitors.back());
        }
        if (info) XRRFreeMonitors(info);
        svnc::setMonitorLayout(screen, monitors);
    }

    void initDamage() {
        // The original X11-only installation also works without libXdamage.
        damageLib_ = dlopen("libXdamage.so.1", RTLD_NOW | RTLD_LOCAL);
        if (!damageLib_) return;
        auto query = reinterpret_cast<Bool (*)(Display *, int *, int *)>(dlsym(damageLib_, "XDamageQueryExtension"));
        auto create = reinterpret_cast<XID (*)(Display *, Drawable, int)>(dlsym(damageLib_, "XDamageCreate"));
        subtract_ = reinterpret_cast<decltype(subtract_)>(dlsym(damageLib_, "XDamageSubtract"));
        int error, major, minor;
        if (!query || !create || !subtract_ || !query(display_, &damageEvent_, &error) ||
            !XFixesQueryVersion(display_, &major, &minor) || major < 2) return;
        gXError = 0;
        damageRegion_ = XFixesCreateRegion(display_, nullptr, 0);
        damage_ = create(display_, root_, XDamageReportNonEmpty);
        XSync(display_, False);
        if (gXError || !damageRegion_) damage_ = None;
    }

    bool readPixels(rfbScreenInfoPtr screen, std::vector<char> &pixels, int left, int top, int width, int height) {
        const auto started = PerformanceClock::now();
        XImage *image = XGetImage(display_, root_, left, top, width, height, AllPlanes, ZPixmap);
        if (!image || gXError) {
            if (image) XDestroyImage(image);
            return false;
        }
        bool direct = image->bits_per_pixel == 32 && image->byte_order == LSBFirst &&
                      image->red_mask == 0xff0000 && image->green_mask == 0xff00 && image->blue_mask == 0xff;
        auto component = [](unsigned long pixel, unsigned long mask) {
            if (!mask) return 0ul;
            while (!(mask & 1)) {
                mask >>= 1;
                pixel >>= 1;
            }
            return ((pixel & mask) * 255 / mask);
        };
        std::vector<char> converted;
        if (!direct) {
            converted.resize(static_cast<size_t>(width) * height * 4);
            for (int y = 0; y < height; ++y) {
                for (int x = 0; x < width; ++x) {
                    unsigned long pixel = XGetPixel(image, x, y);
                    char *out = converted.data() + (static_cast<size_t>(y) * width + x) * 4;
                    out[0] = static_cast<char>(component(pixel, image->blue_mask));
                    out[1] = static_cast<char>(component(pixel, image->green_mask));
                    out[2] = static_cast<char>(component(pixel, image->red_mask));
                    out[3] = 0;
                }
            }
        }
        svncPerformanceCapture(3, performanceMicros(started));
        const char *data = direct ? image->data : converted.data();
        size_t stride = direct ? static_cast<size_t>(image->bytes_per_line) : static_cast<size_t>(width) * 4;
        char *dest = pixels.data() + (static_cast<size_t>(top) * screen->width + left) * 4;
        for (int y = 0; y < height; y += 64) {
            int bottom = std::min(y + 64, height), run = -1;
            for (int x = 0; x < width; x += 64) {
                int right = std::min(x + 64, width);
                bool changed = false;
                for (int row = y; row < bottom && !changed; ++row) {
                    changed = memcmp(dest + (static_cast<size_t>(row) * screen->width + x) * 4,
                                     data + row * stride + x * 4, (right - x) * 4) != 0;
                }
                if (changed) {
                    for (int row = y; row < bottom; ++row) {
                        memcpy(dest + (static_cast<size_t>(row) * screen->width + x) * 4,
                               data + row * stride + x * 4, (right - x) * 4);
                    }
                    if (run < 0) run = x;
                } else if (run >= 0) {
                    rfbMarkRectAsModified(screen, left + run, top + y, left + x, top + bottom);
                    run = -1;
                }
            }
            if (run >= 0) rfbMarkRectAsModified(screen, left + run, top + y, left + width, top + bottom);
        }
        XDestroyImage(image);
        return true;
    }

    void pollCursor(rfbScreenInfoPtr screen) override {
        XFixesCursorImage *image = XFixesGetCursorImage(display_);
        if (!image) return;
        svncUpdateCursorPosition(screen, static_cast<int>(image->x), static_cast<int>(image->y));
        if (cursorSerial_ != image->cursor_serial && image->width && image->height &&
            image->width <= 256 && image->height <= 256) {
            const size_t count = static_cast<size_t>(image->width) * image->height;
            std::vector<uint8_t> bytes(count * 4);
            for (size_t i = 0; i < count; ++i) {
                unsigned long p = image->pixels[i];
                bytes[i * 4 + 0] = static_cast<uint8_t>(p & 255);
                bytes[i * 4 + 1] = static_cast<uint8_t>((p >> 8) & 255);
                bytes[i * 4 + 2] = static_cast<uint8_t>((p >> 16) & 255);
                bytes[i * 4 + 3] = static_cast<uint8_t>((p >> 24) & 255);
            }
            if (svncSetCursorFromBytes(screen, bytes.data(), image->width, image->height,
                                       image->xhot, image->yhot, false, true)) {
                cursorSerial_ = image->cursor_serial;
            }
        }
        XFree(image);
    }

    void releaseKeys(rfbClientPtr cl) override {
        if (!cl->clientData) return;
        auto &state = *static_cast<ClientInput *>(cl->clientData);
        for (auto entry : state.keys) {
            auto code = static_cast<KeyCode>(entry.second);
            if (--keyOwners_[code] == 0) {
                XTestFakeKeyEvent(display_, code, False, CurrentTime);
                keyOwners_.erase(code);
            }
        }
        state.keys.clear();
        for (unsigned b = 0; b < 7; ++b) {
            if ((state.buttons & (1u << b)) && buttonOwners_[b] && --buttonOwners_[b] == 0) {
                XTestFakeButtonEvent(display_, b + 1, False, CurrentTime);
            }
        }
        state.buttons = 0;
        XFlush(display_);
    }

    void sendKey(rfbBool down, rfbKeySym sym, rfbClientPtr cl, bool available) override {
        if (!available || access_.viewOnly || cl->viewOnly || !cl->clientData) return;
        auto &state = *static_cast<ClientInput *>(cl->clientData);
        auto held = state.keys.find(sym);
        if (!down) {
            if (held != state.keys.end()) {
                auto code = static_cast<KeyCode>(held->second);
                state.keys.erase(held);
                if (--keyOwners_[code] == 0) {
                    XTestFakeKeyEvent(display_, code, False, CurrentTime);
                    keyOwners_.erase(code);
                }
            }
        } else {
            KeyCode code = held == state.keys.end() ? XKeysymToKeycode(display_, sym)
                                                    : static_cast<KeyCode>(held->second);
            if (!code) return; // Unmapped Unicode characters can be pasted through UTF-8 clipboard.
            if (held == state.keys.end()) {
                state.keys[sym] = code;
                ++keyOwners_[code];
            }
            XkbStateRec kb{};
            XkbGetState(display_, XkbUseCoreKbd, &kb);
            bool shifted = XkbKeycodeToKeysym(display_, code, kb.group, 0) != sym &&
                           XkbKeycodeToKeysym(display_, code, kb.group, 1) == sym && !(kb.mods & ShiftMask);
            KeyCode shift = XKeysymToKeycode(display_, XK_Shift_L);
            if (shifted && shift) XTestFakeKeyEvent(display_, shift, True, CurrentTime);
            XTestFakeKeyEvent(display_, code, True, CurrentTime);
            if (shifted && shift) XTestFakeKeyEvent(display_, shift, False, CurrentTime);
        }
        XFlush(display_);
    }

    void sendPointer(int mask, int x, int y, rfbClientPtr cl, bool available) override {
        if (!available || access_.viewOnly || cl->viewOnly || !cl->clientData) return;
        auto &state = *static_cast<ClientInput *>(cl->clientData);
        const auto update = state.updatePointer(mask, x, y, cl->screen, buttonOwners_);
        if (!update.move && !update.released) return;
        if (update.move) XTestFakeMotionEvent(display_, DefaultScreen(display_), x, y, CurrentTime);
        for (unsigned b = 0; b < 7; ++b) {
            if ((update.pressed | update.released) & (1u << b)) {
                XTestFakeButtonEvent(display_, b + 1, (update.pressed & (1u << b)) != 0, CurrentTime);
            }
        }
        XFlush(display_);
        if (update.move) rfbDefaultPtrAddEvent(mask, x, y, cl);
    }

    void setClipboardText(const std::string &utf8Text) override {
        if (canWriteClipboard()) clipboard_.setText(utf8Text);
    }

    bool dimensions(int &width, int &height) {
        XWindowAttributes attributes{};
        if (!XGetWindowAttributes(display_, root_, &attributes) || attributes.visual->c_class != TrueColor)
            return false;
        width = attributes.width;
        height = attributes.height;
        return width > 0 && height > 0 && width <= 16384 && height <= 16384 &&
               static_cast<size_t>(width) * height <= 64 * 1024 * 1024;
    }

    Display *display_ = nullptr;
    Window root_ = 0;
    int randrEvent_ = 0;
    uint64_t nextLayout_ = 0;
    void *damageLib_ = nullptr;
    void (*subtract_)(Display *, XID, XserverRegion, XserverRegion) = nullptr;
    XID damage_ = None;
    XserverRegion damageRegion_ = None;
    int damageEvent_ = 0;
    bool damaged_ = false;
    uint64_t nextFull_ = 0;
    X11Clipboard clipboard_;
    std::map<KeyCode, unsigned> keyOwners_;
    unsigned buttonOwners_[7]{};
    unsigned long cursorSerial_ = ~0ul;
};

} // namespace

std::unique_ptr<DesktopBackend> createX11Backend() {
    return std::make_unique<X11Backend>();
}
