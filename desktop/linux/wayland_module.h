// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once

#include "backend.h"

extern "C" DesktopBackend *svncInitWaylandV2(DesktopAccess access, const std::string &stateDir,
                                            int &width, int &height, const char *&displayKind,
                                            std::string &error);
