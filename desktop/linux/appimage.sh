#!/bin/sh
# Packs the Linux binary as an AppImage: one file to download, make executable and start.
#
#   sh desktop/linux/appimage.sh <reqfire binary> <AppImage type 2 runtime> <output.AppImage>
#
# An AppImage is the runtime followed by a squashfs image of the application's folder, which is all this does
# (needs mksquashfs). GTK 4 and WebKitGTK 6.0 are not packed: the window uses the system's, as the plain binary
# does, so the file stays small and the web engine keeps getting the distribution's security updates.
set -eu

bin=$1 runtime=$2 out=$3
here=$(cd "$(dirname "$0")" && pwd)
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT

mkdir -p "$dir/AppDir/usr/bin"
install -m 755 "$bin" "$dir/AppDir/usr/bin/reqfire"
cp "$here/reqfire.desktop" "$here/reqfire.png" "$dir/AppDir/"
ln -s reqfire.png "$dir/AppDir/.DirIcon"
ln -s usr/bin/reqfire "$dir/AppDir/AppRun"
mksquashfs "$dir/AppDir" "$dir/image" -root-owned -noappend -comp zstd -quiet
cat "$runtime" "$dir/image" >"$out"
chmod 755 "$out"
