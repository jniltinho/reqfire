# The Linux window check: Debian 13 with what the window loads at run time (GTK 4, WebKitGTK 6.0), a virtual
# display, a session bus and bubblewrap (WebKit's sandbox). The binary under test is mounted, not built here.
# the distribution to check on: debian:13-slim (default) or ubuntu:24.04, the oldest the window is checked on
ARG BASE=debian:13-slim
FROM ${BASE}
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates libgtk-4-1 libwebkitgtk-6.0-4 xvfb xauth dbus-x11 \
      bubblewrap xdg-dbus-proxy fonts-dejavu-core imagemagick \
 && rm -rf /var/lib/apt/lists/* \
 && (id qa >/dev/null 2>&1 || useradd --create-home qa)
USER qa
WORKDIR /home/qa
ENV GDK_BACKEND=x11
