// SPDX-License-Identifier: GPL-2.0-or-later
// Read-only Windows 10/11 console smoke test. No input, field values, screen
// capture, process elevation or changes to the active desktop.
#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <windows.h>
#include <wtsapi32.h>
#include <uiautomation.h>
#include <wrl/client.h>
#include <atomic>
#include <cstdio>
#include <cwchar>
#include <string>
#include "lock_screen_probe.h"

using Microsoft::WRL::ComPtr;
using namespace lock_probe;

static Label readSession(DWORD session) {
    LPWSTR buffer = nullptr;
    DWORD size = 0;
    if (!WTSQuerySessionInformationW(WTS_CURRENT_SERVER_HANDLE, session, WTSSessionInfoEx, &buffer, &size))
        return "unknown";
    const auto* info = reinterpret_cast<const WTSINFOEXW*>(buffer);
    Label state = "unknown";
    if (info && size >= sizeof(*info) && info->Level == 1) {
        const auto& row = info->Data.WTSInfoExLevel1;
        state = sessionState(row.SessionId == session && row.SessionState == WTSActive &&
                             WTSGetActiveConsoleSessionId() == session,
                             row.UserName[0] != 0, row.SessionFlags);
    }
    WTSFreeMemory(buffer);
    return state;
}

static bool isLogonDesktop(HDESK desktop) {
    wchar_t name[64]{};
    DWORD bytes = 0;
    return desktop && GetUserObjectInformationW(desktop, UOI_NAME, name, sizeof(name), &bytes) &&
           !_wcsicmp(name, L"Winlogon");
}

static Label desktopState() {
    HDESK input = OpenInputDesktop(0, FALSE, DESKTOP_READOBJECTS);
    if (!input)
        return "input-desktop-unavailable";
    const bool logon = isLogonDesktop(input);
    CloseDesktop(input);
    if (!logon)
        return "input-not-winlogon";
    return isLogonDesktop(GetThreadDesktop(GetCurrentThreadId())) ? "winlogon" : "thread-not-winlogon";
}

static bool isLogonUI(int pid, DWORD session) {
    DWORD owner = 0;
    if (pid <= 0 || !ProcessIdToSessionId(pid, &owner) || owner != session)
        return false;
    wchar_t system[MAX_PATH]{}, image[MAX_PATH]{};
    UINT count = GetSystemDirectoryW(system, MAX_PATH);
    if (!count || count >= MAX_PATH)
        return false;
    HANDLE process = OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, FALSE, pid);
    if (!process)
        return false;
    DWORD length = MAX_PATH;
    const bool ok = QueryFullProcessImageNameW(process, 0, image, &length);
    CloseHandle(process);
    return ok && !_wcsicmp(image, (std::wstring(system) + L"\\LogonUI.exe").c_str());
}

static Label readFocus(DWORD session, IUIAutomation* ui) {
    const auto desktop = desktopState();
    if (desktop != "winlogon")
        return desktop;
    ComPtr<IUIAutomationElement> element;
    if (!ui || FAILED(ui->GetFocusedElement(&element)) || !element)
        return "focus-unavailable";
    int pid = 0;
    if (FAILED(element->get_CurrentProcessId(&pid)) || !isLogonUI(pid, session))
        return "not-confirmed-logon-ui";

    CONTROLTYPEID type = 0;
    BOOL hidden = TRUE, enabled = FALSE, focused = FALSE, masked = FALSE;
    if (FAILED(element->get_CurrentControlType(&type)) || FAILED(element->get_CurrentIsEnabled(&enabled)) ||
        FAILED(element->get_CurrentIsOffscreen(&hidden)) || FAILED(element->get_CurrentHasKeyboardFocus(&focused)) ||
        FAILED(element->get_CurrentIsPassword(&masked)))
        return "properties-unavailable";
    const Focus focus{type == UIA_EditControlTypeId, !hidden, !!enabled, !!focused, !!masked};
    if (!focus.protectedEdit())
        return "no-focused-protected-edit";

    // Compare only the accessible label. Never request the field's Value or Text.
    BSTR name = nullptr;
    const HRESULT hr = element->get_CurrentName(&name);
    const Label label = SUCCEEDED(hr) && name ? protectedFieldLabel({name, SysStringLen(name)}) : "protected-unknown";
    SysFreeString(name);
    ComPtr<IUIAutomationElement> again;
    BOOL same = FALSE;
    if (FAILED(ui->GetFocusedElement(&again)) || !again ||
        FAILED(ui->CompareElements(element.Get(), again.Get(), &same)) || !same || desktopState() != "winlogon")
        return "changed";
    return label;
}

int observeLockScreen(const std::atomic<bool>& running) {
    DWORD session = 0;
    const DWORD console = WTSGetActiveConsoleSessionId();
    if (!ProcessIdToSessionId(GetCurrentProcessId(), &session) || !console || console == MAXDWORD) {
        std::fprintf(stderr, "lock.probe INCONCLUSIVE no active console available\n");
        return 2;
    }
    // SSH (Session 0) and RDP can query WTS but must not infer input focus on another desktop.
    if (session != console) {
        std::fprintf(stderr, "lock.probe INCONCLUSIVE observer_id=%lu console_id=%lu console=%s field=not-checked\n",
                     session, console, readSession(console).data());
        return 2;
    }
    const HRESULT init = CoInitializeEx(nullptr, COINIT_MULTITHREADED);
    ComPtr<IUIAutomation> ui;
    if (SUCCEEDED(init))
        CoCreateInstance(__uuidof(CUIAutomation), nullptr, CLSCTX_INPROC_SERVER, IID_PPV_ARGS(&ui));

    Label lastState, lastField;
    LockCycles cycles;
    bool sawPassword = false, sawPin = false;
    const auto start = GetTickCount64();
    while (running && GetTickCount64() - start < 90000 && WTSGetActiveConsoleSessionId() == session) {
        const auto [state, field] = observe([&] { return readSession(session); },
                                            [&] { return readFocus(session, ui.Get()); });
        cycles.record({state, field});
        sawPassword |= field == "password-label";
        sawPin |= field == "pin-label";
        if (state != lastState || field != lastField) {
            std::fprintf(stderr, "lock.probe elapsed_ms=%llu session=%s field=%s\n",
                         GetTickCount64() - start, state.data(), field.data());
            lastState = state;
            lastField = field;
        }
        Sleep(250);
    }
    ui.Reset();
    if (SUCCEEDED(init))
        CoUninitialize();
    std::fprintf(stderr, "lock.probe password_seen=%d pin_seen=%d\n", sawPassword, sawPin);
    std::fprintf(stderr, "lock.probe cycles=%u with_password_label=%u with_pin_label=%u\n",
                 cycles.completed, cycles.withPassword, cycles.withPin);
    if (WTSGetActiveConsoleSessionId() != session || !cycles.withPassword || !cycles.withPin) {
        std::fprintf(stderr, "lock.probe INCONCLUSIVE incomplete coverage or console changed\n");
        return 3;
    }
    std::fprintf(stderr, "lock.probe OBSERVED both labels present. Confirm sign-in choices. Account unverified.\n");
    return 0;
}

#ifndef SVNC_LOCK_SCREEN_PROBE
int main() {
    const std::atomic<bool> running{true};
    return observeLockScreen(running);
}
#endif
