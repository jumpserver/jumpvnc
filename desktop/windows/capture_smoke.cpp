// SPDX-License-Identifier: GPL-2.0-or-later
// c++ -std=c++17 capture_smoke.cpp -o capture-smoke && ./capture-smoke
#ifdef NDEBUG
#undef NDEBUG
#endif
#include "capture_tiles.h"
#include "capture_layout.h"
#include "../video_region.h"
#include <cassert>
#include <type_traits>
#include <vector>

int main() {
    static_assert(std::is_trivially_copyable_v<CaptureLayout>);
    CaptureLayout layout{-1200, -240, 5040, 2400};
    assert(layout.add({12, -1200, -240, 1200, 1920}, false));
    assert(layout.add({35, 0, 0, 3840, 2160}, true));
    assert(layout.count == 2);
    assert((layout.screens[0] == svnc::Monitor{35, 1200, 240, 3840, 2160}));
    assert((layout.screens[1] == svnc::Monitor{12, 0, 0, 1200, 1920}));
    assert(!layout.add({12, 0, 0, 1, 1}, false));
    assert(!layout.add({2, -1201, 0, 1, 1}, false));
    assert(!layout.add({2, 0, 0, 3841, 2160}, false));
    auto changed = layout;
    changed.screens[1].id = 36;
    assert(!(changed == layout));
    changed = layout;
    changed.screens[1].y = 240;
    assert(!(changed == layout));
    CaptureLayout fullLayout{0, 0, 33, 1};
    for (int i = 0; i < 32; ++i)
        assert(fullLayout.add({unsigned(i + 1), i, 0, 1, 1}, i == 0));
    assert(!fullLayout.add({33, 32, 0, 1, 1}, false));
    // Windows normalizes the entire virtual desktop, including a negative origin.
    for (int x = 0; x < layout.width; ++x) {
        const int unit = absolutePointer(x, layout.left, layout.left, layout.width);
        assert(unit * layout.width / 65536 == x);
    }
    assert(absolutePointer(0, 0, -1200, 5040) == absolutePointer(1200, -1200, -1200, 5040));
    assert(absolutePointer(0, -1200, 0, 3840) == -1);
    assert(absolutePointer(0, 0, 0, 0) == -1);

    // A window moving back across the previous crop must not restart the stream on every turn.
    VideoRegion video;
    const VideoRect left{0, 0, 640, 640}, right{320, 0, 960, 640};
    video.select(1920, 1080, left, 0);
    assert(video.select(1920, 1080, left, 1000).area() == left.area());
    assert(video.select(1920, 1080, right, 1100).contains(right));
    const auto both = video.select(1920, 1080, right, 2000);
    assert(both.contains(left) && both.contains(right) && both.area() == 960 * 640);
    assert(video.select(1920, 1080, right, 3000).area() == both.area());
    assert(video.select(1920, 1080, left, 3100).area() == both.area());

    // A drag crossing a review boundary must not crop and immediately expand again.
    const VideoRect full{0, 0, 1920, 1080}, moving{640, 0, 1280, 640}, end{704, 0, 1344, 640};
    assert(video.select(1920, 1080, moving, 3950).contains(full));
    assert(video.select(1920, 1080, moving, 4000).contains(full));
    assert(video.select(1920, 1080, end, 4050).contains(full));
    const auto settled = video.select(1920, 1080, end, 4250);
    assert(settled.contains(left) && settled.contains(end) && settled.area() < full.area());

    static_assert(std::is_trivially_copyable_v<CaptureTiles>);
    constexpr int width = 259, height = 129, stride = width * 4, pitch = stride + 12;
    std::vector<char> src(pitch * height, 'a'), image(stride * height), host(stride * height);
    CaptureTiles pending;
    auto publish = [&](bool first, const CaptureTiles *area = nullptr) {
        return pending.update(image.data(), src.data(), pitch, width, height, area, first);
    };
    auto consume = [&] {
        pending.copy(host.data(), image.data(), stride, width, height);
        pending.bits.reset();
        assert(host == image);
    };
    assert(publish(true));
    consume();
    src[stride] = 'p';  // Row padding is not part of the screen.
    assert(!publish(false) && pending.bits.none());

    // Two captures before consumption, including a clipped tile at the lower right.
    src[0] = 'b';
    assert(publish(false));
    src[(height - 1) * pitch + stride - 1] = 'c';
    assert(publish(false));
    assert(!publish(false) && pending.bits.count() == 2);
    consume();
    assert(host.front() == 'b' && host.back() == 'c');

    // A move with overlapping tiles and a dirty rect must use the current texture.
    CaptureTiles area;
    assert(area.move(width, height, 0, 0, 64, 0, 130, 1));
    assert(area.add(width, height, 255, 128, width, height));
    assert(area.bits.count() == 5 && area.sparse(width, height));
    unsigned runs = 0;
    area.runs(width, height, [&](int l, int t, int r, int b) {
        if (runs++ == 0) assert(l == 0 && t == 0 && r == 192 && b == 64);
        else assert(l == 192 && t == 128 && r == width && b == height);
    });
    assert(runs == 2);
    src[0] = 'd';
    src[64 * 4] = 'b';
    src[127 * pitch] = 'x';  // Invalid data outside the GPU readback.
    assert(publish(false, &area));
    consume();
    assert(host[0] == 'd' && host[64 * 4] == 'b' && host[127 * stride] == 'a');

    // A fresh generation replaces every pixel, even a completely black desktop.
    std::fill(src.begin(), src.end(), 0);
    assert(publish(true));
    consume();
    assert(std::all_of(host.begin(), host.end(), [](char p) { return p == 0; }));
    assert(!area.add(width, height, 0, -1, width, height));
    assert(!area.move(width, height, width - 1, 0, 0, 0, 2, 1));
    assert(area.add(width, height, 0, 0, width, height) && !area.sparse(width, height));
    CaptureTiles fragmented;
    for (int i = 0; i < 65; ++i)
        assert(fragmented.add(16384, 64, i * 128, 0, i * 128 + 1, 1));
    assert(!fragmented.sparse(16384, 64));

    CapturePace pace;
    assert(pace.begin(100, true, 1));
    assert(!pace.begin(132, true, 1) && pace.begin(133, true, 1));
    assert(pace.begin(1100, true, 1));
    assert(!pace.begin(1199, true, 1) && pace.begin(1200, true, 1));
    assert(pace.begin(3100, true, 1));
    assert(!pace.begin(3299, true, 1) && pace.begin(3300, true, 1));
    assert(pace.begin(3350, true, 2));  // Input preempts the idle deadline.
    assert(pace.begin(7000, true, 2));
    pace.active = pace.started;         // A background change restores normal pacing.
    assert(pace.begin(7033, true, 2));
    assert(!pace.begin(7048, false, 2) && pace.begin(7049, false, 2));
}
