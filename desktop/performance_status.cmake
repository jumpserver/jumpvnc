# Keep diagnostics independent of the selected image codec.
svnc_replace("#include \"h264_bridge.h\"" "#include \"h264_bridge.h\"\n#include \"performance_status.h\"")
svnc_replace("        svncH264Reset(cl);" "        svncH264Reset(cl);\n        svncPerformanceEnable(cl, FALSE);")
svnc_replace("            case 50: /* noVNC H.264" "            case SVNC_QUALITY_V1: svncPerformanceEnable(cl, TRUE); break;\n            case 50: /* noVNC H.264")
svnc_replace("   if (sendCursorShape) {" "   if (!sraRgnEmpty(updateRegion)) svncPerformanceHeader(cl);\n   if (sendCursorShape) {")
svnc_replace("    if (!sraRgnEmpty(updateCopyRegion)) {" "    if (!sraRgnEmpty(updateRegion)) svncPerformanceBegin(cl);\n    if (!sraRgnEmpty(updateCopyRegion)) {")
svnc_replace("rfbWriteExact(cl, cl->updateBuf, cl->ublen)" "svncPerformanceWrite(cl)")
svnc_replace("updateFailed:\n\tresult = FALSE;\n    }" "updateFailed:\n\tresult = FALSE;\n    }\n    svncPerformanceEnd(cl, result);")
target_include_directories(vncserver PRIVATE "${CMAKE_CURRENT_LIST_DIR}")
