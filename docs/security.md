# Security

LiteCode is designed for SSH-forwarded localhost use. It rejects non-loopback listen addresses and should not be exposed directly to the public internet.

All client paths are workspace-relative. The resolver cleans `.`, `..` and duplicate separators, rejects absolute paths, verifies the final path stays below the workspace root and blocks root deletion or movement.

Symlinks are not followed by default. This prevents a link inside the workspace from reading or modifying files outside it.

Modifying requests must be `application/json` and pass same-origin checks using `Origin` or `Sec-Fetch-Site`. CORS is not enabled.

SVG is opened as text rather than executed as same-origin HTML. Image preview supports raster formats only.
