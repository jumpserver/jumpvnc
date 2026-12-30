# Both backends dispatch RFB pixels on one thread. Overlay only during an
# encoder call, after cursor composition, and restore even on a failed write.
svnc_replace("#include \"h264_bridge.h\"" "#include \"h264_bridge.h\"\n#include \"watermark.h\"")
# CopyRect would move an old stamp along with the pixels on the viewer.
# Decide at send time so a hot change preserves the viewer's negotiated encodings.
svnc_replace("    updateCopyRegion = sraRgnCreateRgn(cl->copyRegion);"
"    updateCopyRegion = watermark ? sraRgnCreate() : sraRgnCreateRgn(cl->copyRegion);")
svnc_replace("    rfbBool sendServerIdentity = FALSE;" "    const rfbBool watermark = svncWatermarkEnabled(cl);\n    rfbBool sendServerIdentity = FALSE;")
svnc_replace("        switch (cl->preferredEncoding) {"
"        if (watermark && !svncWatermarkPaint(cl, x, y, w, h)) {
            rfbCloseClient(cl);
            goto updateFailed;
        }
        switch (cl->preferredEncoding) {")
svnc_replace("        }\n    }\n    if (i) {\n        sraRgnReleaseIterator(i);"
"        }
        if (watermark) svncWatermarkRestore();
    }
    if (i) {
        sraRgnReleaseIterator(i);")
svnc_replace("updateFailed:\n\tresult = FALSE;" "updateFailed:\n        if (watermark) svncWatermarkRestore();\n\tresult = FALSE;")
