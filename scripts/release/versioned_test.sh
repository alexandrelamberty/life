#!/bin/sh
# Tests for versioned.sh (run by CI, .github/workflows/ci.yml).
set -eu
s=$(cd "$(dirname "$0")" && pwd)/versioned.sh
d=$(mktemp -d)
trap 'rm -rf "$d"' EXIT
for f in life_linux_amd64.tar.gz lifed_windows_arm64.zip lifed_linux_amd64.deb \
	life-desktop_windows_amd64_setup.exe life-android.apk install.sh install.ps1 SHA256SUMS; do
	echo "$f" >"$d/$f"
done
"$s" "$d" 0.1.0-rc.1
got=$(for f in "$d"/*; do echo "${f##*/}"; done | LC_ALL=C sort)
want=$(LC_ALL=C sort <<'LIST'
SHA256SUMS
install.ps1
install.sh
life-android.apk
life-android_0.1.0-rc.1.apk
life-desktop_0.1.0-rc.1_windows_amd64_setup.exe
life-desktop_windows_amd64_setup.exe
life_0.1.0-rc.1_linux_amd64.tar.gz
life_linux_amd64.tar.gz
lifed_0.1.0-rc.1_linux_amd64.deb
lifed_0.1.0-rc.1_windows_arm64.zip
lifed_linux_amd64.deb
lifed_windows_arm64.zip
LIST
)
if [ "$got" != "$want" ]; then
	printf 'versioned.sh\n  got:\n%s\n  want:\n%s\n' "$got" "$want" >&2
	exit 1
fi
# A copy has the same bytes as its original.
cmp -s "$d/life-android.apk" "$d/life-android_0.1.0-rc.1.apk"
echo "versioned.sh: ok"
