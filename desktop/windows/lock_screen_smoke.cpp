// SPDX-License-Identifier: GPL-2.0-or-later
// Portable regression checks. Synthetic observations only; no OS login attempts.
#include "lock_screen_probe.h"
#include <cstdio>

using namespace lock_probe;

static_assert(sessionState(true, true, 0) == "locked");
static_assert(sessionState(true, true, 1) == "unlocked");
static_assert(sessionState(true, false, 0) == "no-user");
static_assert(sessionState(true, false, 1) == "no-user");
static_assert(sessionState(false, true, 0) == "unknown");
static_assert(sessionState(true, true, 0xffffffff) == "unknown");

static_assert(Focus{true, true, true, true, true}.protectedEdit());
static_assert(!Focus{false, true, true, true, true}.protectedEdit());
static_assert(!Focus{true, false, true, true, true}.protectedEdit());
static_assert(!Focus{true, true, false, true, true}.protectedEdit());
static_assert(!Focus{true, true, true, false, true}.protectedEdit());
static_assert(!Focus{true, true, true, true, false}.protectedEdit());

// Two different sign-in methods can both be masked edit controls.
static_assert(protectedFieldLabel(L"PIN") == "pin-label");
static_assert(protectedFieldLabel(L"PIN \u7801") == "pin-label");
static_assert(protectedFieldLabel(L"Password") == "password-label");
static_assert(protectedFieldLabel(L"\u5bc6\u7801") == "password-label");
static_assert(protectedFieldLabel(L"\u5bc6\u78bc") == "password-label");
static_assert(protectedFieldLabel(L"") == "protected-unknown");
static_assert(protectedFieldLabel(L"Password or PIN") == "protected-unknown");
static_assert(protectedFieldLabel(L"New Password") == "protected-unknown");

int main() {
    for (Label initial : {"unknown", "no-user", "unlocked"}) {
        int calls = 0;
        const auto result = observe([&] { return initial; }, [&] { ++calls; return "password-label"; });
        if (calls || result.state != initial || result.field != "not-checked")
            return 1;
    }
    for (Label after : {"unknown", "no-user", "unlocked", "locked"}) {
        int reads = 0;
        const auto result = observe([&]() -> Label { return ++reads == 1 ? "locked" : after; },
                                    [] { return "password-label"; });
        if (reads != 2 || result.field != (after == "locked" ? "password-label" : "changed"))
            return 2;
    }
    constexpr Observation desktop{"unlocked", "not-checked"};
    constexpr Observation password{"locked", "password-label"};
    constexpr Observation pin{"locked", "pin-label"};
    LockCycles cycles;
    cycles.record(password);
    cycles.record(desktop);
    for (Label interrupt : {"unknown", "changed", "no-user"}) {
        cycles.record(pin);
        cycles.record({interrupt, "not-checked"});
        cycles.record(desktop);
    }
    cycles.record(password);
    if (cycles.completed || cycles.withPassword || cycles.withPin)
        return 3;
    cycles.record(password);
    cycles.record(desktop);
    cycles.record(desktop);
    if (cycles.completed != 1 || cycles.withPassword != 1 || cycles.withPin)
        return 4;
    cycles.record({"locked", "input-desktop-unavailable"});
    cycles.record(desktop);
    cycles.record(pin);
    cycles.record(password);
    cycles.record(desktop);
    if (cycles.completed != 3 || cycles.withPassword != 2 || cycles.withPin != 1)
        return 5;
    // The desktop can unlock while UI Automation is checking the previous
    // focus. Keep only labels from the earlier, stable observations.
    for (Label after : {"unlocked", "no-user", "unknown"}) {
        LockCycles transition;
        transition.record(desktop);
        transition.record({"locked", "no-focused-protected-edit"});
        transition.record(password);
        int reads = 0;
        const auto changed = observe([&]() -> Label { return ++reads == 1 ? "locked" : after; },
                                     [] { return "pin-label"; });
        transition.record(changed);
        transition.record(desktop);
        const unsigned expected = after == "unlocked" ? 1 : 0;
        if (transition.completed != expected || transition.withPassword != expected || transition.withPin ||
            changed.state != after || changed.field != "changed")
            return 6;
    }
    std::puts("PASS: session state, protected controls, focus checks and completed lock cycles");
}
